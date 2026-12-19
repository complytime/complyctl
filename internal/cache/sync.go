// SPDX-License-Identifier: Apache-2.0

package cache

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/opencontainers/go-digest"

	"github.com/complytime/complyctl/internal/registry"
)

// BuildLookupRef constructs an OCI lookup reference from a repository with
// separate tag and digest fields. When registryHost is non-empty it is
// prepended as "registryHost/repository"; when empty the repository is used
// as-is for backward compatibility. When digest is non-empty it uses "@" as
// the separator; when tag is non-empty (and not "latest") it uses ":".
// If both are empty or tag is "latest", the bare repository is returned so
// oras resolves the default tag.
func BuildLookupRef(registryHost, repository, tag, digest string) string {
	ref := repository
	if registryHost != "" {
		ref = strings.TrimRight(registryHost, "/") + "/" + repository
	}
	if digest != "" {
		return ref + "@" + digest
	}
	if tag == "" || tag == "latest" {
		return ref
	}
	return ref + ":" + tag
}

// classifyVersion splits a version string into tag and digest components.
// It delegates to go-digest's Parse to determine whether the string is a
// valid OCI digest (sha256, sha384, sha512). This is a convenience for
// callers that receive an untyped version string and need to call
// BuildLookupRef.
func classifyVersion(version string) (tag string, dgst string) {
	if _, err := digest.Parse(version); err == nil {
		return "", version
	}
	return version, ""
}

// validateRemoteDigest checks that a digest reported by DefinitionVersion is a
// well-formed OCI digest before sync compares it with state or copies any
// content. Unlike ValidateDigest, an empty digest is rejected here: a source
// must always report one, and an empty value would otherwise pass the state
// write check and be persisted.
func validateRemoteDigest(dgst string) error {
	if _, err := digest.Parse(dgst); err != nil {
		return fmt.Errorf("invalid digest %q from source: %w", dgst, err)
	}
	return nil
}

// SyncOption configures optional behavior for sync operations.
type SyncOption func(*syncConfig)

type syncConfig struct {
	verifier VerifyFunc
}

// WithVerifier sets a signature verification function that is called before
// copying content from the registry. If verification fails, the sync is
// aborted and the local cache remains unchanged.
func WithVerifier(vf VerifyFunc) SyncOption {
	return func(c *syncConfig) {
		c.verifier = vf
	}
}

// Sync provides incremental sync using oras.Copy() for remote-to-local transfer.
type Sync struct {
	cache        *Cache
	state        *State
	source       PolicySource
	verifier     VerifyFunc
	registryHost string
	insecure     bool
	dataDir      string
}

// NewSync creates a Sync that orchestrates remote-to-local policy transfer.
// registryHost is the OCI registry hostname (e.g. "ghcr.io") used to qualify
// lookup references for signature verification; it may be empty when
// verification is not configured.
// dataDir is the XDG data directory where state.json is persisted.
// SyncOption args configure optional behavior such as signature verification.
func NewSync(cache *Cache, state *State, source PolicySource, dataDir, registryHost string, opts ...SyncOption) *Sync {
	cfg := &syncConfig{}
	for _, opt := range opts {
		opt(cfg)
	}
	// Detect plain-HTTP registries from the raw scheme while normalizing the
	// host, so signature verification (go-containerregistry) can be told to
	// speak HTTP instead of defaulting to HTTPS, mirroring the oras-go pull path.
	host, insecure := registry.SplitHostScheme(registryHost)
	return &Sync{
		cache:        cache,
		state:        state,
		source:       source,
		verifier:     cfg.verifier,
		registryHost: host,
		insecure:     insecure,
		dataDir:      dataDir,
	}
}

// SyncPolicy performs incremental synchronization of a policy. Compares local
// digest against remote manifest digest; if they match, sync is skipped. If
// the state lock is refused, the active OCI Layout is unchanged. Publication
// does not roll back the installed store if persisting state later fails.
//
// Returns (true, nil) when a fetch occurred, (false, nil) when the local cache
// was already up-to-date (incremental skip), or (false, err) on failure.
func (s *Sync) SyncPolicy(ctx context.Context, policyID, version string) (bool, error) {
	if policyID == "" {
		return false, fmt.Errorf("policy ID cannot be empty")
	}

	// Fail-closed: refuse to verify against an unqualified reference that
	// would silently resolve to Docker Hub instead of the intended registry.
	// This check is placed before any network call to avoid wasted round-trips
	// on misconfigured setups, matching the ComplypackSync pattern.
	if s.verifier != nil && s.registryHost == "" {
		return false, fmt.Errorf("policy %s: registry host is required for signature verification; include the registry host in the policy URL or use --skip-verify", policyID)
	}

	tag, digest := classifyVersion(version)
	// DefinitionVersion resolves its own host internally via buildRef(),
	// so pass empty registryHost here to avoid double-host references.
	lookupRef := BuildLookupRef("", policyID, tag, digest)

	remoteDigest, remoteVersion, err := s.source.DefinitionVersion(ctx, lookupRef)
	if err != nil {
		if errors.Is(err, registry.ErrVersionNotFound) {
			return false, fmt.Errorf("policy %s: %w", policyID, err)
		}
		return false, fmt.Errorf("policy %s: registry unreachable: %w", policyID, err)
	}
	if err := validateRemoteDigest(remoteDigest); err != nil {
		return false, fmt.Errorf("policy %s: %w", policyID, err)
	}

	if version == "" || version == "latest" {
		version = remoteVersion
	}

	localState, exists := s.state.GetPolicyState(policyID)
	if exists && localState.Digest == remoteDigest && s.cache.PolicyStoreExists(policyID) {
		return false, nil
	}

	// Pre-copy verification: verify signature via registry API before copying
	// content to disk. If verification fails, the local cache is unchanged.
	var verifyResult *VerificationResult
	if s.verifier != nil {
		registryRef := BuildLookupRef(s.registryHost, policyID, tag, digest)
		vr, verifyErr := s.verifier(ctx, registryRef, s.insecure)
		if verifyErr != nil {
			return false, fmt.Errorf("policy %s: verification failed: %w", policyID, verifyErr)
		}
		verifyResult = vr
	}

	localStore, stagedStore, err := s.cache.newStagedPolicyStore(policyID)
	if err != nil {
		return false, fmt.Errorf("create staged local store for policy %s: %w", policyID, err)
	}
	defer stagedStore.discard()

	_, err = s.source.CopyPolicy(ctx, policyID, version, localStore)
	if err != nil {
		return false, fmt.Errorf("policy %s@%s: copy failed: %w", policyID, version, err)
	}
	// A refused state lock must not replace the active policy store.
	if err := UpdateState(s.state, s.dataDir, func(latest *State) error {
		if err := latest.UpdatePolicyStateWithVerification(
			policyID, version, remoteDigest, verifyResult); err != nil {
			return err
		}
		if err := stagedStore.install(ctx); err != nil {
			return fmt.Errorf("install staged policy store: %w", err)
		}
		return nil
	}); err != nil {
		return false, fmt.Errorf("publish policy %s@%s: %w", policyID, version, err)
	}

	return true, nil
}
