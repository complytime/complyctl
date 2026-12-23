# Tests using Testing Farm

[Testing Farm](https://packit.dev/docs/configuration/upstream/tests) runs the
Packit checks in [.packit.yaml](../.packit.yaml). TMT selects one plan per job:

- `rpm-smoke` waits for the existing Copr builds and selects only
  `^/plans/test-RPM-provide-content$`. It checks the installed RPM's version
  and help on Fedora 44, 45, rawhide, and CentOS Stream 9/10 x86_64.
- `filesystem` runs automatically for pull requests, independently of Copr
  (`skip_build: true`). It selects only `^/plans/test-filesystem$` on Fedora
  44, 45, and rawhide x86_64. It tests the PR source checkout, not an RPM.
  It does not run on CentOS or duplicate the RPM smoke check.

## Run the Linux filesystem check

From the checkout root, run:

```bash
make test-filesystem
make test-filesystem-runner
```

The first command requires Linux, make, Python 3.10+, Git, Go compatible with
`go.mod`, GCC, glibc development headers, coreutils, util-linux, and SELinux
diagnostic utilities. The TMT plan installs these prerequisites. The runner
forces `GOTOOLCHAIN=local`: it uses the Go binary on `PATH`, without downloading
a replacement toolchain. `go.mod` requires Go 1.26.12. The user-provided distro
versions are Fedora 44 Go 1.26.12 and Fedora 45 Go 1.27.5. Every run records
the actual version, including rawhide; an incompatible version fails the check.

The check needs private user and mount namespaces, bind mounts, tmpfs,
`openat2`, mount IDs, and a writable fixture directory on a cleanup-supported
local filesystem (ext4, XFS, Btrfs, or tmpfs). It does not infer facilities
from root identity. The children use private mount propagation and create
their own synthetic workspaces. No deletion path crosses the child boundary.
Missing facilities fail rather than skip; do not change host SELinux,
namespace settings, privilege policy, or global logging to obtain a pass.

The runner attempts race/CGO=1 first, then CGO=0 even if the first mode fails.
Both use vendored dependencies, the `filesystem` tag, exact test selection,
and `-count=1`. Success requires unique run/pass events for the parent and all
12 combinations of bind/tmpfs, prepare/held, and root/unit/nested in each mode,
plus the expected test execution in each private child. Package success,
cached output, skipped tests, duplicate cases, and zero-work children cannot
substitute for execution. The second command exercises these checks offline
with synthetic runner transcripts; it is not native mount evidence.

### Retain and diagnose results

The runner prints a unique evidence directory and leaves it in place on
success or failure. `FILESYSTEM_ARTIFACTS` selects its parent (the default is
the build temporary directory). Each run retains a JSON manifest and, for
each mode, Go JSON test/child output and stderr. The manifest records commands,
both exit statuses, per-scenario verification, source revision/dirty state,
distro and Go environment, kernel/architecture, SELinux, and namespace probes.
Unreadable probes appear as unavailable, not as evidence of support. TMT puts
this evidence under `TMT_PLAN_DATA/filesystem` for artifact collection.

Inspect the failing mode's stderr for build/toolchain errors and its JSON
log for namespace, mount, assertion, or cleanup failures. The manifest's
verification errors distinguish missing execution from a failed command.
Keep both modes' logs, including failures, with the manifest.

Build scratch and fixtures can use different filesystems. `FILESYSTEM_TMPDIR`
selects the fixture temporary directory; `FILESYSTEM_BUILD_TMPDIR` selects Go
build scratch, including executable test binaries. Both default to Python's
temporary directory. For a noexec or small `/dev/shm`, keep builds elsewhere
and place only runtime fixtures there:

```bash
FILESYSTEM_BUILD_TMPDIR=/tmp FILESYSTEM_TMPDIR=/dev/shm make test-filesystem
```

Ordinary `make test-unit` remains unchanged. It includes the deterministic
unavailable-facility tests; only the real nested-mount test is opt-in.

The blocked-service scaling regression runs its real 64/10,000-report
assertions even when the ordinary temporary directory is overlay-backed.
It first probes its per-test directory with production cleanup checks.
On Linux, an unsupported result selects one private runtime directory
under `/dev/shm` and checks it again. Access and directories have registered
cleanup; no mounts, global environment changes, or skips are introduced.
If neither location is usable, fixture setup fails explicitly rather than
reporting a scaling pass. This affects only that fixture, not production
filesystem support or the separate unavailable-facility refusal tests.
Executable build scratch stays outside the runtime fallback directory.

## Historical native evidence and remaining requirements

Configuration validation and local passes do not certify Testing Farm runs.
Task 10.8 is historically verified at
`b8d6c80f34f9ce585f31b00a0769b0ed91a5b427`: retained Fedora 43, 44, 45,
and rawhide x86_64 results cover all 12 cases in both modes, including
96 child transcripts. The recorded artifact links and verification details
remain in [openspec/changes/archive/2026-12-15-evidence-cleanup/tasks.md](../openspec/changes/archive/2026-12-15-evidence-cleanup/tasks.md).
Those results certify that historical revision, not subsequent source changes
or the current head. Task 10.9's maintainer verification was subsequently
recorded at `73d3b659`. Task 5.4's broader matrix was not fully verified:
native Intel macOS coverage remains unavailable. The user accepted that
coverage gap for archival; the historical four-target results do not
complete it or certify the missing platform.

See [contributor guidance](CONTRIBUTING.md) and
[cleanup scope and recovery](EVIDENCE.md#cleanup-grouping-and-preview).
