# Design

## Context

See `proposal.md` for motivation. The current SPDX helper trusts CLI
paths, returns an empty list after read errors, and reports repairs
even after write errors. Pre-commit supplies repository-relative
filenames. Existing real-hook tests copy the script and configuration
into isolated normal repositories under `scripts/`.

The retired script has no discovered active documentation or caller.
Its original PR is #321; the retirement recommendation appears in
PR #375. The maintainer removed its protected gitleaks allowlist entry
and requested inclusion in the retirement commit. Agents MUST
preserve that human-authored cleanup without further gate edits.

## Goals / Non-Goals

**Goals:**

- Bind access to the script's checkout, not an arbitrary caller CWD.
- Keep normal pre-commit behavior and direct in-root usage intact.
- Make invalid paths and operational errors visible and nonzero.
- Keep retirement and hardening separately reviewable.

**Non-Goals:**

- Rebuild org-infra bootstrapping or change scanner configuration.
- Change license policy, hook exclusions, stages, or dependencies.
- Guarantee transactional recovery after a storage write failure.
- Support filesystems concurrently relocated by a privileged attacker.

## Decisions

### Retire rather than rehabilitate workflow setup

Delete the script and remove any active usage guidance discovered
during implementation. Preserve historical changelog and spec
records. Record retirement in the unreleased changelog. Do not move
the unsafe implementation to org-infra or leave an executable stub.

Alternative: rewrite the script's HTTP, Git, credential, and path
handling. Rejected because the user approved retirement and the
repository already adopted org-infra.

### Anchor SPDX scope to the script checkout

Derive the trusted root from the script location, whose existing
layout is `<checkout>/scripts/check-and-fix-spdx.py`. Interpret
relative arguments from the invocation directory, then obtain a
lexically confined root-relative path. Reject escape attempts and
`.git` components. Skip unsupported extensions before content I/O.
Do not add a caller-supplied root override.

Do not enforce the pre-commit vendor exclusion inside the script.
Direct invocation currently does not apply that exclusion, as
documented in `docs/STYLE_GUIDE.md`; preserve that behavior and all
first-party vendor-like path checks.

Alternative: trust CWD as the root. Rejected because invoking the
script elsewhere would silently widen its authorized file scope.

### Bind validation and I/O to confined descriptors

Use standard-library POSIX directory-descriptor operations with
no-follow flags while traversing root-relative components. Open
the leaf without following symlinks and without FIFO blocking,
then validate its type and link count with descriptor metadata.
Reject non-regular and multiply linked files before content access.
Read without requesting write access so compliant read-only files
can pass. Acquire any repair descriptor through the same confined
path and verify file identity and content before mutation.

This is preferable to `resolve()` followed by unrestricted
`Path.open()`, which leaves a symlink substitution window. Refuse
access with a diagnostic on platforms lacking required primitives;
do not silently fall back to unconstrained opens. Linux and macOS
are the intended developer environments.

### Fail closed and report actual outcomes

Distinguish read/decode failures from valid empty content. Only a
successful read can initiate a repair. Preserve existing compliant
bytes, original body, shebang position, and mode. Report a successful
repair only after writing and closing succeeds. Continue independent
batch inputs and aggregate repair/error status into exit 1; exit 0
means no repairs and no errors. Do not promise rollback after partial
write failures; report such failures accurately.

### Keep validation local and isolated

Add pytest regression tests using disposable copies of the script
and source fixtures. Reuse the existing developer-test prerequisite
required by the paired hook-scope suite; add no runtime dependency.
The Python convention pack requires pytest for new tests, so council
review replaced the initial unittest implementation rather than
waiving that rule. Test hostile paths, symlinks and their
substitution, hard links, directories, FIFOs, missing files,
unsupported extensions, invalid UTF-8, mocked read/write failures,
normal repairs, modes, batch outcomes, and repeat runs. Assert outside
sentinel bytes are unchanged and read failure never reaches a write.

Provide `make test-spdx` and document it in `docs/STYLE_GUIDE.md`.
Keep `make test-pre-commit-scope` as real-hook compatibility evidence;
use external pytest temp/cache directories. Run Ruff checks/format
checks for changed Python and applicable Markdown checks. Derive
additional CI parity commands from the checked-in workflows and the
pinned reusable workflows; do not add or alter CI flags or gates.

## Risks / Trade-offs

- POSIX-specific safe-open primitives limit other platforms.
  Mitigation: documented fail-closed behavior rather than unsafe I/O.
- Hard-link refusal is stricter than normal header tools.
  Mitigation: document the independent-regular-file contract and
  test that rejected targets remain unchanged.
- Sonar may not recognize descriptor-based confinement.
  Mitigation: retain regression evidence and inspect reanalysis;
  do not claim alert closure before the remote scan.
- Scanner configuration is protected from agent changes.
  Mitigation: include only the maintainer's existing allowlist cleanup.
- Real-hook setup may need network/toolchain prerequisites.
  Mitigation: record unavailable gates as blockers, never skips.

## Migration Plan

1. Commit retirement, its changelog entry, and planning artifacts as
   `chore: retire legacy workflow setup script`.
2. Commit SPDX implementation, tests, Makefile target, documentation,
   changelog entry, and final task bookkeeping as
   `fix: confine SPDX hook file access`.
3. Run `/uf.review-council`, resolve REQUEST CHANGES, and retain the
   final approval without subsequent code changes before submission.
4. Submit both commits in one PR after user-authorized remote actions.
   Confirm Sonar reanalysis closes alerts #213–218 and #220–221
   (there is no matching #219 alert in the inspected set).

Rollback, if necessary, MUST use a reviewed follow-up. Restoring the
unsafe retired script or removing confinement is not an acceptable
unreviewed workaround for a failed check.
