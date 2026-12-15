# Design

## Context

See `proposal.md` for the failure and intended scope.
`MockPolicySource.CopyPolicy` hashes manifests with SHA-256 but
accepts arbitrary reference strings. The SHA-384 regression test
therefore asks ORAS to bind an unrelated digest to its manifest.

`LocalPolicySource` already implements `PolicySource`, accepts
digest-pinned lookups, validates content, and copies through
`oras.Copy`. Existing local-source tests build isolated OCI layouts.
The constitution requires focused changes, meaningful assertions,
and unchanged quality gates.

## Goals / Non-Goals

**Goals:**

- Exercise digest classification with actual SHA-384 content.
- Observe copy results and state without network access.
- Keep the shared mock's existing callers unchanged.

**Non-Goals:**

- Change runtime sync logic or dependency versions.
- Relax digest matching, skip tests, or alter RPM/CI settings.
- Certify the remote RPM matrix from local test results.

## Decisions

### Use a real local policy source

Replace the mock in `TestSync_SHA384Digest` with
`cache.NewLocalPolicySource` backed by a temporary OCI layout.
Create a valid manifest and its child content, compute the
manifest descriptor using `digest.SHA384.FromBytes`, and push it.
ORAS indexes pushed manifests under their actual digest; the
fixture also explicitly registers the same digest reference.

This source rejects a tag-shaped lookup, preserving the original
classification regression protection without a lookup recorder.
Avoid teaching the shared mock to reinterpret a requested digest
or to suppress ORAS's rejection.

### Assert observable success and failure

On success, assert a fresh fetch, the persisted digest/version,
and resolution and availability of copied content by its SHA-384
digest. On a well-formed SHA-384 digest absent from the layout,
assert a version-not-found error, no fresh fetch, and no installed
policy store or state entry.
Use `t.TempDir()` and project-standard require/assert assertions.

### Keep dependency validation separate

The fix PR targets `main` without adopting Dependabot's changes.
Run the focused regression and cache suite against the pinned
ORAS version. Repeat against ORAS 2.7.1 in an isolated temporary
checkout; do not leave dependency or vendor changes in this branch.
Run CI-derived checks before requesting council review.

## Risks / Trade-offs

- A re-addressed descriptor can diverge from its content → Reuse the
  existing `oras.PackManifest` fixture, hash its unchanged bytes, and
  verify the SHA-384 algorithm, copied bytes, and child availability.
- A passing current-version test alone misses the trigger → Run the
  corrected regression against ORAS 2.7.1 as well.
- Local checks cannot produce RPM-smoke evidence → Report local
  validation separately and inspect remote builds after submission.

## Migration Plan

Merge the fixture fix before updating or rebasing PR #1019.
There is no runtime migration. Reverting the test-only commit
restores the previous fixture if necessary.
