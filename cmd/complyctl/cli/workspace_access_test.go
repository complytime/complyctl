// SPDX-License-Identifier: Apache-2.0

//go:build linux || darwin

package cli

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gemaraproj/go-gemara/bundle"
	"github.com/hashicorp/go-hclog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/unix"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/complytime/complyctl/internal/cache"
	"github.com/complytime/complyctl/internal/cache/cachetest"
	"github.com/complytime/complyctl/internal/complytime"
	"github.com/complytime/complyctl/internal/output"
	"github.com/complytime/complyctl/internal/policy"
	"github.com/complytime/complyctl/internal/workspacecoord"
	"github.com/complytime/complyctl/pkg/provider"
)

func TestCheckGenerationFreshness_RejectsFIFOWithoutBlocking(t *testing.T) {
	workspace, dataDir := t.TempDir(), t.TempDir()
	dir := filepath.Join(workspace, complytime.WorkspaceDir, "generation")
	require.NoError(t, os.MkdirAll(dir, 0o750))
	path := filepath.Join(dir, "policy.json")
	require.NoError(t, unix.Mkfifo(path, 0o600))
	done := make(chan error, 1)
	go func() {
		_, _, _, err := checkGenerationFreshness(dataDir, workspace, "policy", "policy", "", "", nil)
		done <- err
	}()
	select {
	case err := <-done:
		require.Error(t, err)
	case <-time.After(time.Second):
		writer, err := os.OpenFile(path, os.O_WRONLY|unix.O_NONBLOCK, 0)
		require.NoError(t, err)
		require.NoError(t, writer.Close())
		t.Logf("unblocked freshness check: %v", <-done)
		t.Fatal("freshness check blocked on FIFO")
	}
}

const (
	coordHelperEnv         = "COMPLYCTL_COORD_TEST_HELPER"
	coordRootEnv           = "COMPLYCTL_COORD_TEST_ROOT"
	coordModeEnv           = "COMPLYCTL_COORD_TEST_MODE"
	coordBarrierEnv        = "COMPLYCTL_COORD_TEST_BARRIER"
	coordCommandEnv        = "COMPLYCTL_COORD_TEST_COMMAND"
	coordTestTimeout       = 30 * time.Second
	coordLargeReportMode   = "scan-large-report"
	coordLargeMessageBytes = 3 << 20
	coordTestPolicy        = `metadata:
  id: coordination
  type: Policy
title: Coordination policy
adherence:
  evaluation-methods:
    - executor:
        id: fixture
  assessment-plans:
    - id: coordination-plan
      requirement-id: coordination-req
`
)

// TestMain also supplies an unchanged-protocol provider executable. The test
// binary is launched without arguments, exactly as a discovered provider is.
func TestMain(m *testing.M) {
	switch os.Getenv(coordHelperEnv) {
	case "provider":
		coordProviderMain()
		os.Exit(0)
	case "host":
		if err := coordHostMain(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	default:
		os.Exit(m.Run())
	}
}

func coordHostMain() error {
	if command := os.Getenv(coordCommandEnv); command == "clean" || command == "clean-preview" {
		return coordCleanMain(command == "clean-preview")
	}
	if os.Getenv(coordModeEnv) == "late-publication" {
		write := writePrettyReport
		writePrettyReport = func(eval *output.Evaluator, logPath, outDir, repository string) (string, error) {
			coordBarrier("publication")
			return write(eval, logPath, outDir, repository)
		}
	}
	if err := os.Setenv(coordHelperEnv, "provider"); err != nil {
		return err
	}
	root := os.Getenv(coordRootEnv)
	common := &Common{Workspace: filepath.Join(root, "workspace")}
	logger = hclog.NewNullLogger()
	if os.Getenv(coordModeEnv) == "lock-order" {
		coordBarrier("command-ready")
	}
	switch os.Getenv(coordCommandEnv) {
	case workspacecoord.OperationGenerate:
		o := &generateOptions{Common: common, policyID: "coordination", timeout: coordTestTimeout,
			cacheDir: filepath.Join(root, "cache"), dataDir: filepath.Join(root, "data"),
			providerDir: filepath.Join(root, "providers")}
		return o.run(context.Background())
	default:
		o := &scanOptions{Common: common, policyID: "coordination", timeout: coordTestTimeout,
			cacheDir: filepath.Join(root, "cache"), dataDir: filepath.Join(root, "data"),
			providerDir: filepath.Join(root, "providers"), logFormat: complytime.EvalLogFormatJSON,
			formats: []string{complytime.OutputFormatPretty}}
		if os.Getenv(coordModeEnv) == "timeout" {
			o.timeout = time.Second
		}
		return o.run(context.Background())
	}
}

func coordProviderMain() {
	// This runs before go-plugin starts serving, not merely before Describe.
	root := os.Getenv(coordRootEnv)
	records, err := os.ReadDir(coordRecords(filepath.Join(root, "workspace")))
	if err != nil || len(records) != 1 {
		os.Exit(27)
	}
	// #nosec G703 -- root is the parent test's private t.TempDir, not provider/user input.
	if err := os.WriteFile(filepath.Join(root, "controlled-provider.pid"),
		[]byte(strconv.Itoa(os.Getpid())), 0o600); err != nil {
		os.Exit(27)
	}
	if os.Getenv(coordModeEnv) == "startup-fail" {
		os.Exit(1)
	}
	coordBarrier("startup")
	provider.Serve(coordTestProvider{})
	// Serve has returned but the process has not exited. The host must still
	// hold access and retain the marker while go-plugin waits for teardown.
	coordBarrier("shutdown")
	if os.Getenv(coordModeEnv) == "abnormal-shutdown" {
		os.Exit(43)
	}
}

type coordTestProvider struct{}

func (coordTestProvider) Describe(ctx context.Context, _ *provider.DescribeRequest) (*provider.DescribeResponse, error) {
	if os.Getenv(coordModeEnv) == "describe-exit" {
		os.Exit(44)
	}
	if os.Getenv(coordModeEnv) == "describe-error" {
		return nil, status.Error(codes.Unavailable, "describe interrupted")
	}
	if os.Getenv(coordModeEnv) == "describe-hang" {
		coordBarrier("describe-enter")
		select {}
	}
	if os.Getenv(coordModeEnv) == "describe-interrupted" {
		coordBarrier("describe-enter")
		stream, ok := grpc.ServerTransportStreamFromContext(ctx).(interface {
			WriteStatus(*status.Status) error
		})
		if !ok {
			os.Exit(30)
		}
		if err := stream.WriteStatus(status.New(codes.Internal, "Describe stream interrupted")); err != nil {
			os.Exit(31)
		}
		select {} // The SDK adapter must never observe implementation completion.
	}
	return &provider.DescribeResponse{Healthy: true, Version: "test"}, nil
}

func (coordTestProvider) Generate(_ context.Context, req *provider.GenerateRequest) (*provider.GenerateResponse, error) {
	coordBarrier("generate")
	if os.Getenv(coordModeEnv) == "generate-handled" {
		return &provider.GenerateResponse{ErrorMessage: "handled generation failure"}, nil
	}
	if os.Getenv(coordModeEnv) == "generate-rpc" {
		return nil, status.Error(codes.Unavailable, "generation interrupted")
	}
	path := filepath.Join(req.GlobalVariables[complytime.WorkspaceVarKey], complytime.WorkspaceDir,
		"fixture", "generated.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	if err := os.WriteFile(path, []byte("{}"), 0o600); err != nil {
		return nil, err
	}
	return &provider.GenerateResponse{Success: true}, nil
}

func (coordTestProvider) Scan(ctx context.Context, _ *provider.ScanRequest) (*provider.ScanResponse, error) {
	coordBarrier("scan")
	switch os.Getenv(coordModeEnv) {
	case "crash":
		os.Exit(42)
	case "timeout":
		<-ctx.Done()
		return nil, ctx.Err()
	case "scan-rpc":
		return nil, status.Error(codes.Unavailable, "scan interrupted")
	case "scan-zero-handled":
		return &provider.ScanResponse{Errors: []string{"handled zero-evaluation scan failure"}}, nil
	}
	resp := &provider.ScanResponse{Assessments: []provider.AssessmentLog{{
		PlanID: "coordination-plan", Steps: []provider.Step{{Result: provider.ResultPassed}},
	}}}
	if os.Getenv(coordModeEnv) == "scan-handled" {
		resp.Errors = []string{"handled scan failure"}
	}
	if os.Getenv(coordModeEnv) == coordLargeReportMode {
		// A sub-4 MiB RPC message expands into description, message, and
		// control summary fields in the host's >8 MiB EvaluationLog.
		resp.Assessments[0].Message = strings.Repeat("x", coordLargeMessageBytes)
	}
	return resp, nil
}

func coordBarrier(stage string) {
	address := os.Getenv(coordBarrierEnv)
	if address == "" {
		return
	}
	host, portText, err := net.SplitHostPort(address)
	if err != nil || host != "127.0.0.1" {
		os.Exit(28)
	}
	port, err := strconv.Atoi(portText)
	if err != nil || port < 1 || port > 65535 {
		os.Exit(28)
	}
	// #nosec G704 -- host is fixed loopback; only the validated test listener port varies.
	conn, err := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)), coordTestTimeout)
	if err != nil {
		os.Exit(28)
	}
	defer func() { _ = conn.Close() }() // Test helper exits on any barrier failure.
	if err := conn.SetDeadline(time.Now().Add(coordTestTimeout)); err != nil {
		os.Exit(28)
	}
	if _, err := fmt.Fprintln(conn, stage); err != nil {
		os.Exit(28)
	}
	var token [1]byte
	if _, err := io.ReadFull(conn, token[:]); err != nil {
		os.Exit(28)
	}
}

func coordRecords(baseDir string) string {
	return filepath.Join(baseDir, complytime.WorkspaceDir, "coordination", "operations")
}

func setupCoordHost(t *testing.T) (string, string) {
	t.Helper()
	root := t.TempDir()
	workspace := filepath.Join(root, "workspace")
	providers := filepath.Join(root, "providers")
	require.NoError(t, os.MkdirAll(workspace, 0o700))
	require.NoError(t, os.MkdirAll(providers, 0o700))
	executable, err := os.Executable()
	require.NoError(t, err)
	require.NoError(t, os.Symlink(executable, filepath.Join(providers, "complyctl-provider-fixture")))
	store, err := cache.NewCache(filepath.Join(root, "cache")).NewPolicyStore("coordination")
	require.NoError(t, err)
	source := cachetest.NewMockBundlePolicySource()
	source.SeedBundlePolicy("coordination", "v1", cachetest.DigestA, []bundle.File{{
		Name: "policy.yaml", Type: "Policy", Data: []byte(coordTestPolicy),
	}, {
		Name: "catalog.yaml", Type: "ControlCatalog", Data: []byte(`metadata:
  id: coordination-catalog
  type: ControlCatalog
title: Coordination catalog
controls:
  - id: coordination-control
    assessment-requirements:
      - id: coordination-req
`),
	}})
	_, err = source.CopyPolicy(context.Background(), "coordination", "v1", store)
	require.NoError(t, err)
	require.NoError(t, cache.SaveState(&cache.State{
		Policies: map[string]cache.PolicyState{"coordination": {Digest: cachetest.DigestA}},
	}, filepath.Join(root, "data")))
	ws := complytime.NewWorkspace(workspace)
	ws.SetConfig(&complytime.WorkspaceConfig{
		Policies: []complytime.PolicyEntry{{ID: "coordination", URL: "registry.example.com/coordination:v1"}},
		Targets:  []complytime.TargetConfig{{ID: "local", Policies: []string{"coordination"}}},
	})
	require.NoError(t, ws.EnsureDir())
	require.NoError(t, ws.Save())
	t.Setenv(complytime.SystemProviderDirEnvVar, t.TempDir())
	return root, workspace
}

func startCoordHostWithTimeout(t *testing.T, root, command, mode, address string, timeout time.Duration) (*exec.Cmd, *bytes.Buffer) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	t.Cleanup(cancel)
	executable, err := os.Executable()
	require.NoError(t, err)
	cmd := exec.CommandContext(ctx, executable)
	// An interrupted host may leave a provider holding inherited output pipes.
	// Bound Wait independently of the host deadline so failures remain diagnosable.
	cmd.WaitDelay = time.Second
	cmd.Env = append(os.Environ(), coordHelperEnv+"=host", coordRootEnv+"="+root,
		coordCommandEnv+"="+command, coordModeEnv+"="+mode, coordBarrierEnv+"="+address)
	var logs bytes.Buffer
	cmd.Stdout, cmd.Stderr = &logs, &logs
	require.NoError(t, cmd.Start())
	t.Cleanup(func() {
		if cmd.ProcessState != nil {
			return // Explicit waits have already completed this test's teardown.
		}
		// On assertion failure the host/provider can still be at a barrier.
		// Resolve the controlled provider before terminating its owning host.
		if pidBytes, err := os.ReadFile(filepath.Join(root, "controlled-provider.pid")); err == nil {
			if pid, err := strconv.Atoi(string(pidBytes)); err == nil {
				if process, err := os.FindProcess(pid); err == nil {
					_ = process.Kill() // Only the provider allocated by this test host.
					_ = process.Release()
				}
			}
		}
		_ = cmd.Process.Kill()
		_ = cmd.Wait() // Reap on assertion failures, too.
	})
	return cmd, &logs
}

func startCoordHost(t *testing.T, root, command, mode, address string) (*exec.Cmd, *bytes.Buffer) {
	return startCoordHostWithTimeout(t, root, command, mode, address, coordTestTimeout)
}

func coordListener(t *testing.T) *net.TCPListener {
	t.Helper()
	listener, err := net.ListenTCP("tcp", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, listener.Close()) })
	return listener
}

func awaitCoordStageWithTimeout(t *testing.T, listener *net.TCPListener, stage string, timeout time.Duration) net.Conn {
	t.Helper()
	require.NoError(t, listener.SetDeadline(time.Now().Add(timeout)))
	conn, err := listener.Accept()
	require.NoError(t, err, "waiting for %s", stage)
	t.Cleanup(func() { _ = conn.Close() })
	require.NoError(t, conn.SetDeadline(time.Now().Add(timeout)))
	got, err := bufio.NewReader(conn).ReadString('\n')
	require.NoError(t, err)
	require.Equal(t, stage, strings.TrimSpace(got))
	return conn
}

func awaitCoordStage(t *testing.T, listener *net.TCPListener, stage string) net.Conn {
	return awaitCoordStageWithTimeout(t, listener, stage, coordTestTimeout)
}

func releaseCoordStage(t *testing.T, conn net.Conn) {
	t.Helper()
	_, err := conn.Write([]byte{1})
	require.NoError(t, err)
	require.NoError(t, conn.Close())
}

func assertCoordActive(t *testing.T, workspace, operation string) {
	t.Helper()
	entries, err := os.ReadDir(coordRecords(workspace))
	require.NoError(t, err)
	require.Len(t, entries, 1, "nested generation must reuse the invocation marker")
	contents, err := os.ReadFile(filepath.Join(coordRecords(workspace), entries[0].Name()))
	require.NoError(t, err)
	assert.Contains(t, string(contents), `"operation":"`+operation+`"`)
	access, err := workspacecoord.Acquire(workspacecoord.Options{
		Workspace: workspace, Mode: workspacecoord.Exclusive,
	})
	if access != nil {
		require.NoError(t, access.Close())
	}
	require.ErrorIs(t, err, workspacecoord.ErrBusy)
}

func TestProviderCommands_CoordinationThroughShutdown(t *testing.T) {
	for _, command := range []string{workspacecoord.OperationScan, workspacecoord.OperationGenerate} {
		t.Run(command, func(t *testing.T) {
			root, workspace := setupCoordHost(t)
			listener := coordListener(t)
			cmd, logs := startCoordHost(t, root, command, "", listener.Addr().String())
			stages := []string{"startup", "generate"}
			if command == workspacecoord.OperationScan {
				stages = append(stages, "scan")
			}
			for _, stage := range stages {
				conn := awaitCoordStage(t, listener, stage)
				assertCoordActive(t, workspace, command)
				if stage == "startup" {
					otherRoot, otherWorkspace := setupCoordHost(t)
					otherHost, otherLogs := startCoordHost(t, otherRoot,
						workspacecoord.OperationGenerate, "", "")
					require.NoError(t, otherHost.Wait(), otherLogs.String())
					assertCoordResolved(t, otherWorkspace, false)
				}
				other, err := workspacecoord.Acquire(workspacecoord.Options{
					Workspace: t.TempDir(), Mode: workspacecoord.Exclusive,
				})
				require.NoError(t, err)
				require.NoError(t, other.Close())
				releaseCoordStage(t, conn)
			}
			conn := awaitCoordStage(t, listener, "shutdown")
			assertCoordActive(t, workspace, command)
			lockCtx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
			defer cancel()
			unlock, err := lockWorkspaceGeneration(lockCtx, workspace)
			if err == nil {
				unlock()
			}
			require.ErrorIs(t, err, context.DeadlineExceeded,
				"generation lock must remain held until provider shutdown")
			if command == workspacecoord.OperationScan {
				reports, err := os.ReadDir(filepath.Join(workspace, complytime.WorkspaceDir, complytime.ScanOutputDir))
				require.NoError(t, err)
				assert.Len(t, reports, 2, "EvaluationLog and Markdown must precede teardown")
			}
			releaseCoordStage(t, conn)
			require.NoError(t, cmd.Wait(), logs.String())
			assertCoordResolved(t, workspace, false)
		})
	}
}

func TestProviderCommands_GenerationLockPrecedesWorkspaceAccess(t *testing.T) {
	root, workspace := setupCoordHost(t)
	unlock, err := lockWorkspaceGeneration(context.Background(), workspace)
	require.NoError(t, err)
	t.Cleanup(func() {
		if unlock != nil {
			unlock()
		}
	})
	listener := coordListener(t)
	cmd, logs := startCoordHost(t, root, workspacecoord.OperationScan, "lock-order", listener.Addr().String())
	releaseCoordStage(t, awaitCoordStage(t, listener, "command-ready"))

	require.NoError(t, listener.SetDeadline(time.Now().Add(time.Second)))
	conn, err := listener.Accept()
	if err == nil {
		_ = conn.Close()
		t.Fatal("provider started while generation lock was held")
	}
	var netErr net.Error
	require.ErrorAs(t, err, &netErr)
	require.True(t, netErr.Timeout())

	access, err := workspacecoord.Acquire(workspacecoord.Options{
		Workspace: workspace, Mode: workspacecoord.Exclusive,
	})
	require.NoError(t, err, "waiting scan must not block workspace mutation")
	require.NoError(t, access.Close())
	unlock()
	unlock = nil

	for _, stage := range []string{"startup", "generate", "scan", "shutdown"} {
		releaseCoordStage(t, awaitCoordStage(t, listener, stage))
	}
	require.NoError(t, cmd.Wait(), logs.String())
	assertCoordResolved(t, workspace, false)
}

func assertCoordResolved(t *testing.T, workspace string, unresolved bool) {
	t.Helper()
	access, err := workspacecoord.Acquire(workspacecoord.Options{
		Workspace: workspace, Mode: workspacecoord.Exclusive,
	})
	require.NoError(t, err)
	defer func() { require.NoError(t, access.Close()) }()
	err = access.CheckNoActivity()
	if unresolved {
		require.ErrorIs(t, err, workspacecoord.ErrUnresolvedActivity)
	} else {
		require.NoError(t, err)
	}
}

func TestProviderCommands_HandledVersusUncertain(t *testing.T) {
	for _, tc := range []struct {
		mode, command string
		unresolved    bool
	}{
		{"scan-handled", workspacecoord.OperationScan, false},
		{"generate-handled", workspacecoord.OperationGenerate, false},
		{"scan-rpc", workspacecoord.OperationScan, true},
		{"generate-rpc", workspacecoord.OperationGenerate, true},
		{"describe-error", workspacecoord.OperationScan, false},
		{"describe-exit", workspacecoord.OperationScan, true},
		{"startup-fail", workspacecoord.OperationScan, true},
		{"crash", workspacecoord.OperationScan, true},
		{"timeout", workspacecoord.OperationScan, true},
		{"abnormal-shutdown", workspacecoord.OperationScan, true},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			root, workspace := setupCoordHost(t)
			cmd, logs := startCoordHost(t, root, tc.command, tc.mode, "")
			require.Error(t, cmd.Wait(), logs.String())
			assertCoordResolved(t, workspace, tc.unresolved)
			if tc.unresolved {
				assert.Contains(t, logs.String(), "retaining uncertain activity record")
			} else {
				assert.NotContains(t, logs.String(), "retaining uncertain activity record")
			}
			if tc.mode == "describe-error" {
				// T011: a discovery-only failure must not fail CheckNoActivity
				// inside withWorkspaceMutation.
				require.NoError(t, withWorkspaceMutation(workspace, func() error { return nil }),
					"discovery-only failure must not block later mutations")
			}
		})
	}
}

func TestProviderCommands_UncertainPriorOperationBlocksNewWriter(t *testing.T) {
	root, workspace := setupCoordHost(t)
	first, firstLogs := startCoordHost(t, root, workspacecoord.OperationScan, "scan-rpc", "")
	require.Error(t, first.Wait(), firstLogs.String())
	assertCoordResolved(t, workspace, true)

	second, secondLogs := startCoordHost(t, root, workspacecoord.OperationGenerate, "", "")
	require.Error(t, second.Wait())
	assert.Contains(t, secondLogs.String(), "unresolved workspace activity")
	assert.NotContains(t, secondLogs.String(), "cleanup blocked")
	assertCoordResolved(t, workspace, true)
}

func TestWorkspaceMutation_BusyBeforeWrites(t *testing.T) {
	root, workspace := setupCoordHost(t)
	state := &cache.State{Complypacks: map[string]cache.PolicyState{
		"pack": {EvaluatorID: "fixture"},
	}}
	artifact := filepath.Join(workspace, complytime.WorkspaceDir, "fixture", "keep")
	require.NoError(t, os.MkdirAll(filepath.Dir(artifact), 0o700))
	require.NoError(t, os.WriteFile(artifact, []byte("keep"), 0o600))
	require.NoError(t, policy.SaveGenerationState(workspace, "coordination",
		&policy.GenerationState{PolicyID: "coordination", EvaluatorIDs: []string{"fixture"}}))
	access, err := workspacecoord.Acquire(workspacecoord.Options{Workspace: workspace, Mode: workspacecoord.Shared})
	require.NoError(t, err)
	defer func() { require.NoError(t, access.Close()) }()
	err = invalidateGenerationForComplypack(state, "pack", workspace)
	require.ErrorIs(t, err, workspacecoord.ErrBusy)
	contents, err := os.ReadFile(artifact)
	require.NoError(t, err)
	assert.Equal(t, "keep", string(contents))
	gen, err := policy.LoadGenerationState(workspace, "coordination")
	require.NoError(t, err)
	require.NotNil(t, gen)
	assert.Equal(t, []string{"fixture"}, gen.EvaluatorIDs)
	init := &initOptions{Common: &Common{Workspace: workspace}}
	require.ErrorIs(t, init.run(), workspacecoord.ErrBusy)
	// Existing config bytes must survive even when init refuses before Exists.
	assert.FileExists(t, filepath.Join(workspace, complytime.WorkspaceDir, complytime.WorkspaceConfigFile))
	assert.DirExists(t, filepath.Join(root, "providers"))
}

func TestSyncComplypacks_BusyWorkspaceDoesNotCommitCache(t *testing.T) {
	workspace := t.TempDir()
	layout, digest := createLocalComplypackLayoutForCLI(t)
	opts := &getOptions{cacheDir: t.TempDir(), dataDir: t.TempDir(), fromOCILayout: layout}
	config := &complytime.WorkspaceConfig{Complypacks: []complytime.PolicyEntry{{
		ID: "pack", URL: "registry.invalid/packs/pack@" + digest,
	}}}
	assertCacheUnchanged := seedCoordinationComplypack(t, opts)
	access, err := workspacecoord.Acquire(workspacecoord.Options{
		Workspace: workspace, Mode: workspacecoord.Shared,
	})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, access.Close()) })

	err = opts.syncComplypacks(context.Background(), config, workspace, nil, nil)
	require.ErrorIs(t, err, workspacecoord.ErrBusy)
	assertCacheUnchanged()
}

func TestSyncComplypacks_UnresolvedActivityDoesNotCommitCache(t *testing.T) {
	workspace := t.TempDir()
	layout, digest := createLocalComplypackLayoutForCLI(t)
	opts := &getOptions{cacheDir: t.TempDir(), dataDir: t.TempDir(), fromOCILayout: layout}
	config := &complytime.WorkspaceConfig{Complypacks: []complytime.PolicyEntry{{
		ID: "pack", URL: "registry.invalid/packs/pack@" + digest,
	}}}
	assertCacheUnchanged := seedCoordinationComplypack(t, opts)
	access, err := workspacecoord.Acquire(workspacecoord.Options{
		Workspace: workspace, Mode: workspacecoord.Shared,
	})
	require.NoError(t, err)
	_, err = access.BeginActivity(workspacecoord.ActivityOptions{
		Operation: workspacecoord.OperationScan, StartedAt: time.Now(),
	})
	require.NoError(t, err)
	require.NoError(t, access.Close())

	err = opts.syncComplypacks(context.Background(), config, workspace, nil, nil)
	require.ErrorIs(t, err, workspacecoord.ErrUnresolvedActivity)
	assertCacheUnchanged()
}

func seedCoordinationComplypack(t *testing.T, opts *getOptions) func() {
	t.Helper()
	dir := filepath.Join(opts.cacheDir, complytime.ComplypacksSubdir, "io.complytime.test", "1.0.0")
	require.NoError(t, os.MkdirAll(dir, 0o700))
	content := []byte("existing complypack content")
	config := []byte("existing complypack configuration")
	require.NoError(t, os.WriteFile(filepath.Join(dir, "content.tar.gz"), content, 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "config.json"), config, 0o600))
	require.NoError(t, cache.SaveState(&cache.State{Complypacks: map[string]cache.PolicyState{
		"packs/pack": {Digest: cachetest.DigestA, Version: "1.0.0", EvaluatorID: "io.complytime.test"},
	}}, opts.dataDir))
	statePath := filepath.Join(opts.dataDir, complytime.StateFileName)
	before, err := os.ReadFile(statePath)
	require.NoError(t, err)
	return func() {
		t.Helper()
		actual, err := os.ReadFile(filepath.Join(dir, "content.tar.gz"))
		require.NoError(t, err)
		assert.Equal(t, content, actual)
		actual, err = os.ReadFile(filepath.Join(dir, "config.json"))
		require.NoError(t, err)
		assert.Equal(t, config, actual)
		actual, err = os.ReadFile(statePath)
		require.NoError(t, err)
		assert.Equal(t, before, actual)
		versions, err := os.ReadDir(filepath.Dir(dir))
		require.NoError(t, err)
		require.Len(t, versions, 1)
		assert.Equal(t, "1.0.0", versions[0].Name())
	}
}

func TestSyncComplypacks_WaitsForGenerationLock(t *testing.T) {
	workspace := t.TempDir()
	layout, digest := createLocalComplypackLayoutForCLI(t)
	opts := &getOptions{cacheDir: t.TempDir(), dataDir: t.TempDir(), fromOCILayout: layout}
	config := &complytime.WorkspaceConfig{Complypacks: []complytime.PolicyEntry{{
		ID: "pack", URL: "registry.invalid/packs/pack@" + digest,
	}}}
	unlock, err := lockWorkspaceGeneration(context.Background(), workspace)
	require.NoError(t, err)
	t.Cleanup(func() {
		if unlock != nil {
			unlock()
		}
	})

	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	err = opts.syncComplypacks(ctx, config, workspace, nil, nil)
	require.ErrorIs(t, err, context.DeadlineExceeded)
	state, err := cache.LoadState(opts.dataDir)
	require.NoError(t, err)
	_, exists := state.GetComplypackState("packs/pack")
	assert.False(t, exists, "waiting for the generation lock must not update the cache state")

	started := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		close(started)
		done <- opts.syncComplypacks(context.Background(), config, workspace, nil, nil)
	}()
	<-started
	select {
	case err := <-done:
		t.Fatalf("synchronization returned before the generation lock was released: %v", err)
	case <-time.After(100 * time.Millisecond):
	}
	unlock()
	unlock = nil
	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(coordTestTimeout):
		t.Fatal("synchronization did not resume after the generation lock was released")
	}
	state, err = cache.LoadState(opts.dataDir)
	require.NoError(t, err)
	pack, exists := state.GetComplypackState("packs/pack")
	require.True(t, exists)
	assert.Equal(t, digest, pack.Digest)
}

func TestLockWorkspaceGeneration_BusyWorkspaceDoesNotCreateLockFile(t *testing.T) {
	workspace := t.TempDir()
	access, err := workspacecoord.Acquire(workspacecoord.Options{
		Workspace: workspace, Mode: workspacecoord.Exclusive,
	})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, access.Close()) })

	unlock, err := lockWorkspaceGeneration(context.Background(), workspace)
	if err == nil {
		unlock()
	}
	require.ErrorIs(t, err, workspacecoord.ErrBusy)
	assert.NoFileExists(t, filepath.Join(workspace, complytime.WorkspaceDir, "generation.lock"))
}

func TestLockWorkspaceGeneration_WaitsWhileExistingLockAndWorkspaceAreBusy(t *testing.T) {
	workspace := t.TempDir()
	unlock, err := lockWorkspaceGeneration(context.Background(), workspace)
	require.NoError(t, err)
	t.Cleanup(unlock)
	access, err := workspacecoord.Acquire(workspacecoord.Options{
		Workspace: workspace, Mode: workspacecoord.Exclusive,
	})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, access.Close()) })

	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	_, err = lockWorkspaceGeneration(ctx, workspace)
	require.ErrorIs(t, err, context.DeadlineExceeded)
}

func TestLockWorkspaceGeneration_RejectsEscapingSymlinks(t *testing.T) {
	t.Run("workspace directory", func(t *testing.T) {
		workspace, outside := t.TempDir(), t.TempDir()
		require.NoError(t, os.Symlink(outside, filepath.Join(workspace, complytime.WorkspaceDir)))
		unlock, err := lockWorkspaceGeneration(context.Background(), workspace)
		if err == nil {
			unlock()
		}
		require.Error(t, err)
		assert.NoFileExists(t, filepath.Join(outside, "generation.lock"))
	})

	t.Run("lock file", func(t *testing.T) {
		workspace, outside := t.TempDir(), t.TempDir()
		target := filepath.Join(outside, "other-file")
		require.NoError(t, os.WriteFile(target, []byte("keep"), 0o600))
		require.NoError(t, os.MkdirAll(filepath.Join(workspace, complytime.WorkspaceDir), 0o700))
		require.NoError(t, os.Symlink(target,
			filepath.Join(workspace, complytime.WorkspaceDir, "generation.lock")))
		unlock, err := lockWorkspaceGeneration(context.Background(), workspace)
		if err == nil {
			unlock()
		}
		require.Error(t, err)
		content, err := os.ReadFile(target)
		require.NoError(t, err)
		assert.Equal(t, "keep", string(content))
	})

	t.Run("directory symlink within workspace", func(t *testing.T) {
		workspace := t.TempDir()
		inner := filepath.Join(workspace, "inner")
		require.NoError(t, os.Mkdir(inner, 0o700))
		require.NoError(t, os.Symlink(inner, filepath.Join(workspace, complytime.WorkspaceDir)))
		unlock, err := lockWorkspaceGeneration(context.Background(), workspace)
		if err == nil {
			unlock()
		}
		require.Error(t, err)
		assert.NoFileExists(t, filepath.Join(inner, "generation.lock"))
	})

	t.Run("hard-linked lock file", func(t *testing.T) {
		workspace, outside := t.TempDir(), t.TempDir()
		target := filepath.Join(outside, "other-file")
		require.NoError(t, os.WriteFile(target, []byte("keep"), 0o600))
		require.NoError(t, os.MkdirAll(filepath.Join(workspace, complytime.WorkspaceDir), 0o700))
		require.NoError(t, os.Link(target, filepath.Join(workspace, complytime.WorkspaceDir, "generation.lock")))
		unlock, err := lockWorkspaceGeneration(context.Background(), workspace)
		if err == nil {
			unlock()
		}
		require.Error(t, err)
		content, err := os.ReadFile(target)
		require.NoError(t, err)
		assert.Equal(t, "keep", string(content))
	})
}

func TestGenerateForAllTargets_RejectsSymlinkedGenerationState(t *testing.T) {
	workspace, outside := t.TempDir(), t.TempDir()
	appDir := filepath.Join(workspace, complytime.WorkspaceDir)
	require.NoError(t, os.MkdirAll(appDir, 0o750))
	require.NoError(t, os.Symlink(outside, filepath.Join(appDir, "generation")))
	for _, name := range []string{"first.json", "second.json"} {
		require.NoError(t, os.WriteFile(filepath.Join(outside, name),
			[]byte(`{"evaluator_ids":["opa"]}`), 0o600))
	}
	calls := 0
	router := &failingGenerationRouter{generate: func(map[string]string) error {
		calls++
		return nil
	}}
	_, err := generateForAllTargets(context.Background(), t.TempDir(), t.TempDir(), router,
		map[string]policy.EvaluatorGroup{"opa": {EvaluatorID: "opa"}},
		[]complytime.TargetConfig{{ID: "target"}}, complytime.WithWorkspaceVar(nil, workspace))
	require.Error(t, err)
	assert.Zero(t, calls)
	assert.FileExists(t, filepath.Join(outside, "first.json"))
	assert.FileExists(t, filepath.Join(outside, "second.json"))
}

func TestProviderCommands_ExclusiveRefusesBeforeStartup(t *testing.T) {
	for _, command := range []string{workspacecoord.OperationScan, workspacecoord.OperationGenerate} {
		t.Run(command, func(t *testing.T) {
			root, workspace := setupCoordHost(t)
			access, err := workspacecoord.Acquire(workspacecoord.Options{Workspace: workspace, Mode: workspacecoord.Exclusive})
			require.NoError(t, err)
			defer func() { require.NoError(t, access.Close()) }()
			cmd, logs := startCoordHost(t, root, command, "", "")
			require.Error(t, cmd.Wait())
			assert.Contains(t, logs.String(), "workspace busy")
			assert.NoDirExists(t, coordRecords(workspace))
			assert.NoDirExists(t, filepath.Join(workspace, complytime.WorkspaceDir, "fixture"))
			assert.NoDirExists(t, filepath.Join(workspace, complytime.WorkspaceDir, complytime.ScanOutputDir))
		})
	}
}

func TestProviderOperation_LateReportPublication(t *testing.T) {
	_, workspace := setupCoordHost(t)
	published := filepath.Join(workspace, complytime.WorkspaceDir, complytime.ScanOutputDir)
	reached := make(chan struct{})
	release := make(chan struct{})
	var releaseOnce sync.Once
	releasePublisher := func() { releaseOnce.Do(func() { close(release) }) }
	t.Cleanup(releasePublisher)
	done := make(chan error, 1)
	go func() {
		done <- withProviderOperation(workspace, workspacecoord.OperationScan, func(*providerOperation) error {
			// Provider results have returned, but the report publisher has not
			// finished. Exercise the real writer inside the operation interval.
			close(reached)
			<-release
			eval := output.NewEvaluator("coordination", "local", "", nil, nil, nil, nil)
			return writeScanReports([]string{complytime.OutputFormatPretty}, complytime.EvalLogFormatJSON,
				eval, published, "coordination")
		})
	}()
	select {
	case <-reached:
	case err := <-done:
		t.Fatalf("operation ended before publication barrier: %v", err)
	case <-time.After(coordTestTimeout):
		t.Fatal("operation did not reach publication barrier")
	}
	assertCoordActive(t, workspace, workspacecoord.OperationScan)
	assert.NoDirExists(t, published)
	releasePublisher()
	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(coordTestTimeout):
		t.Fatal("operation did not finish publication")
	}
	reports, err := os.ReadDir(published)
	require.NoError(t, err)
	assert.Len(t, reports, 2)
	assertCoordResolved(t, workspace, false)
}

func TestProviderOperation_PanicRetainsRecordAndReleasesAccess(t *testing.T) {
	_, workspace := setupCoordHost(t)
	require.PanicsWithValue(t, "interrupted publication", func() {
		_ = withProviderOperation(workspace, workspacecoord.OperationScan,
			func(*providerOperation) error { panic("interrupted publication") })
	})
	assertCoordResolved(t, workspace, true)
}

func TestProviderOperation_ReportFailureClearsAfterNormalShutdown(t *testing.T) {
	root, workspace := setupCoordHost(t)
	t.Setenv(coordHelperEnv, "provider")
	t.Setenv(coordRootEnv, root)
	t.Setenv(coordBarrierEnv, "")
	t.Setenv(coordModeEnv, "")
	previousLogger := logger
	logger = hclog.NewNullLogger()
	t.Cleanup(func() { logger = previousLogger })
	blocked := filepath.Join(workspace, complytime.WorkspaceDir, complytime.ScanOutputDir)
	require.NoError(t, os.WriteFile(blocked, []byte("keep"), 0o600))
	err := withProviderOperation(workspace, workspacecoord.OperationScan, func(op *providerOperation) error {
		if _, err := op.loadProviders(filepath.Join(root, "providers")); err != nil {
			return err
		}
		eval := output.NewEvaluator("coordination", "local", "", nil, nil, nil, nil)
		return writeScanReports([]string{complytime.OutputFormatPretty}, complytime.EvalLogFormatJSON,
			eval, blocked, "coordination")
	})
	require.ErrorContains(t, err, "not a directory")
	assert.NotContains(t, err.Error(), "retaining uncertain activity record")
	contents, err := os.ReadFile(blocked)
	require.NoError(t, err)
	assert.Equal(t, "keep", string(contents))
	assertCoordResolved(t, workspace, false)
}

func TestProviderCommands_ForcedShutdownRetainsRecord(t *testing.T) {
	root, workspace := setupCoordHost(t)
	listener := coordListener(t)
	cmd, logs := startCoordHost(t, root, workspacecoord.OperationScan, "", listener.Addr().String())
	for _, stage := range []string{"startup", "generate", "scan"} {
		releaseCoordStage(t, awaitCoordStage(t, listener, stage))
	}
	conn := awaitCoordStage(t, listener, "shutdown")
	assertCoordActive(t, workspace, workspacecoord.OperationScan)
	// Do not release the provider's exit barrier. go-plugin's own bounded
	// shutdown must force-kill it; PID termination must not clear the record.
	require.Error(t, cmd.Wait())
	assert.Contains(t, logs.String(), "retaining uncertain activity record")
	_, err := io.ReadAll(conn)
	require.NoError(t, err)
	assertCoordResolved(t, workspace, true)
}

// TestProviderCommands_DiscoveryOnlyForcedShutdownRetainsRecord covers spec
// US1 scenario 2, FR-005, and SC-002 for the discovery-only case. Describe
// fails, so no Generate or Scan is served, but the provider then refuses a
// normal shutdown: it blocks at its exit barrier until go-plugin's bounded
// graceful-shutdown wait expires and force-kills it. The activity record must
// stay retained (fail-closed), and the retained risk must be named
// discovery-only rather than operation. The operation-bearing forced-shutdown
// test above cannot prove this because it runs Generate and Scan first.
func TestProviderCommands_DiscoveryOnlyForcedShutdownRetainsRecord(t *testing.T) {
	root, workspace := setupCoordHost(t)
	listener := coordListener(t)
	cmd, logs := startCoordHost(t, root, workspacecoord.OperationScan, "describe-error", listener.Addr().String())
	releaseCoordStage(t, awaitCoordStage(t, listener, "startup"))
	conn := awaitCoordStage(t, listener, "shutdown")
	// Do not release the exit barrier: leaving it closed forces go-plugin's
	// bounded graceful-shutdown wait to expire and force-kill the provider.
	require.Error(t, cmd.Wait(), logs.String())
	assert.Contains(t, logs.String(), "retaining uncertain activity record")
	assert.Contains(t, logs.String(), "discovery-only completion or shutdown is uncertain")
	_, err := io.ReadAll(conn)
	require.NoError(t, err)
	assertCoordResolved(t, workspace, true)
}

// TestProviderCommands_DiscoveryOnlyDeadlineRetainsRecord covers the literal
// handler-blocked past production 30s Describe deadline. Provider signals
// describe-enter then blocks forever; go-plugin Serve returns after Stop
// despite handler still blocked. Stage sequence startup→describe-enter→shutdown
// proves no Generate/Scan; entry barrier + forever handler is proof.
func TestProviderCommands_DiscoveryOnlyDeadlineRetainsRecord(t *testing.T) {
	const extended = 3 * coordTestTimeout
	root, workspace := setupCoordHost(t)
	listener := coordListener(t)
	cmd, logs := startCoordHostWithTimeout(t, root, workspacecoord.OperationScan, "describe-hang", listener.Addr().String(), extended)

	releaseCoordStage(t, awaitCoordStage(t, listener, "startup"))

	connEnter := awaitCoordStage(t, listener, "describe-enter")
	releaseCoordStage(t, connEnter)

	connShutdown := awaitCoordStageWithTimeout(t, listener, "shutdown", extended)
	assertCoordActive(t, workspace, workspacecoord.OperationScan)

	releaseCoordStage(t, connShutdown)
	require.Error(t, cmd.Wait(), logs.String())
	assert.Contains(t, logs.String(), "DeadlineExceeded")
	assert.Contains(t, logs.String(), "retaining uncertain activity record")
	assert.Contains(t, logs.String(), "discovery-only completion or shutdown is uncertain")
	assertCoordResolved(t, workspace, true)

	ran := false
	err := withWorkspaceMutation(workspace, func() error { ran = true; return nil })
	require.ErrorIs(t, err, workspacecoord.ErrUnresolvedActivity)
	assert.False(t, ran, "callback must not run when activity remains")
}

func TestProviderCommands_DiscoveryOnlyInterruptedTransportRetainsRecord(t *testing.T) {
	root, workspace := setupCoordHost(t)
	listener := coordListener(t)
	cmd, logs := startCoordHost(t, root, workspacecoord.OperationScan,
		"describe-interrupted", listener.Addr().String())
	releaseCoordStage(t, awaitCoordStage(t, listener, "startup"))
	releaseCoordStage(t, awaitCoordStage(t, listener, "describe-enter"))

	shutdown := awaitCoordStage(t, listener, "shutdown")
	assertCoordActive(t, workspace, workspacecoord.OperationScan)
	releaseCoordStage(t, shutdown)
	require.Error(t, cmd.Wait(), logs.String())
	assert.Contains(t, logs.String(), "code = Internal")
	assert.Contains(t, logs.String(), "completion or shutdown is uncertain")
	assertCoordResolved(t, workspace, true)

	ran := false
	err := withWorkspaceMutation(workspace, func() error { ran = true; return nil })
	require.ErrorIs(t, err, workspacecoord.ErrUnresolvedActivity)
	assert.False(t, ran, "unconfirmed Describe completion must block later mutation")
}

func TestProviderCommands_KilledHostRetainsRecord(t *testing.T) {
	root, workspace := setupCoordHost(t)
	listener := coordListener(t)
	cmd, _ := startCoordHost(t, root, workspacecoord.OperationScan, "", listener.Addr().String())
	conn := awaitCoordStage(t, listener, "startup")
	assertCoordActive(t, workspace, workspacecoord.OperationScan)
	pidBytes, err := os.ReadFile(filepath.Join(root, "controlled-provider.pid"))
	require.NoError(t, err)
	pid, err := strconv.Atoi(string(pidBytes))
	require.NoError(t, err)
	process, err := os.FindProcess(pid)
	require.NoError(t, err)
	defer func() { _ = process.Release() }()
	t.Cleanup(func() { _ = process.Kill() }) // This PID belongs to our barrier-controlled provider.
	require.NoError(t, cmd.Process.Kill())
	// The controlled provider has inherited stdout/stderr pipes. Stop it
	// before Wait so those pipes cannot keep the test host's Wait blocked.
	require.NoError(t, process.Kill())
	_, err = io.ReadAll(conn)
	require.NoError(t, err)
	require.Error(t, cmd.Wait())
	assertCoordResolved(t, workspace, true)
}

func TestProviderCommands_ActivityFailurePreventsStartup(t *testing.T) {
	root, workspace := setupCoordHost(t)
	coordination := filepath.Join(workspace, complytime.WorkspaceDir, "coordination")
	require.NoError(t, os.WriteFile(coordination, []byte("not a directory"), 0o600))
	cmd, logs := startCoordHost(t, root, workspacecoord.OperationGenerate, "", "")
	require.Error(t, cmd.Wait())
	assert.Contains(t, logs.String(), "protect provider startup")
	assert.NoFileExists(t, filepath.Join(root, "controlled-provider.pid"))
	contents, err := os.ReadFile(coordination)
	require.NoError(t, err)
	assert.Equal(t, "not a directory", string(contents))
}

func TestWorkspaceMutation_UnresolvedActivityPreventsRemoval(t *testing.T) {
	_, workspace := setupCoordHost(t)
	access, err := workspacecoord.Acquire(workspacecoord.Options{Workspace: workspace, Mode: workspacecoord.Shared})
	require.NoError(t, err)
	activity, err := access.BeginActivity(workspacecoord.ActivityOptions{
		Operation: workspacecoord.OperationScan, StartedAt: time.Now(),
	})
	require.NoError(t, err)
	require.NoError(t, access.Close())
	state := &cache.State{Complypacks: map[string]cache.PolicyState{"pack": {EvaluatorID: "fixture"}}}
	artifact := filepath.Join(workspace, complytime.WorkspaceDir, "fixture", "keep")
	require.NoError(t, os.MkdirAll(filepath.Dir(artifact), 0o700))
	require.NoError(t, os.WriteFile(artifact, []byte("keep"), 0o600))
	err = invalidateGenerationForComplypack(state, "pack", workspace)
	require.ErrorIs(t, err, workspacecoord.ErrUnresolvedActivity)
	contents, err := os.ReadFile(artifact)
	require.NoError(t, err)
	assert.Equal(t, "keep", string(contents))
	assert.FileExists(t, activity.Path())
}

func TestProviderOperation_CleanupIsManagerScoped(t *testing.T) {
	firstRoot, firstWorkspace := setupCoordHost(t)
	secondRoot, secondWorkspace := setupCoordHost(t)
	t.Setenv(coordHelperEnv, "provider")
	t.Setenv(coordBarrierEnv, "")
	t.Setenv(coordModeEnv, "")
	t.Setenv(coordRootEnv, firstRoot)
	previousLogger := logger
	logger = hclog.NewNullLogger()
	t.Cleanup(func() { logger = previousLogger })
	err := withProviderOperation(firstWorkspace, workspacecoord.OperationScan, func(first *providerOperation) error {
		mgr, err := first.loadProviders(filepath.Join(firstRoot, "providers"))
		if err != nil {
			return err
		}
		t.Setenv(coordRootEnv, secondRoot)
		if err := withProviderOperation(secondWorkspace, workspacecoord.OperationGenerate,
			func(second *providerOperation) error {
				_, err := second.loadProviders(filepath.Join(secondRoot, "providers"))
				return err
			}); err != nil {
			return err
		}
		// A process-global CleanupClients would have killed the first provider.
		result, err := mgr.RouteScanResult(context.Background(), "fixture", nil)
		if err != nil {
			return err
		}
		require.Empty(t, result.Errors)
		require.Len(t, result.Assessments, 1)
		assert.Equal(t, "coordination-plan", result.Assessments[0].PlanID)
		return nil
	})
	require.NoError(t, err)
	assertCoordResolved(t, firstWorkspace, false)
	assertCoordResolved(t, secondWorkspace, false)
}
