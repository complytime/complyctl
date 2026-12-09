# Design

## Context

See `proposal.md` - Why, and the `devcontainer-bundle-registration`
delta for FR-001 through FR-005. The affected logic is Step 4b of
`.devcontainer/scripts/post-create.sh` (currently around lines
200-214), which registers mounted Gemara bundles by inserting an
entry before the first `^targets:` line.

Constraints that shape the approach:

- The config is user-facing YAML with column-0 top-level keys and
  two-space-indented list items (`tests/cross-repo/testdata/`
  `complytime.yaml`).
- The script runs in a devcontainer under `set -euo pipefail`. The
  helper and its offline suite assume only awk, grep, sed, and
  coreutils; no YAML parser or new tool may be required. (Cue is
  installed later in the devcontainer, but the helper must stay
  dependency-free.)
- `bundle_name` is already validated as `^[a-zA-Z0-9_-]+$`, so the
  awk/regex injection surface is minimal.
- `make test-devcontainer` only builds the Containerfile; there is
  no existing offline test for the registration logic.

## Goals / Non-Goals

**Goals:**

- Make insertion independent of which section follows `policies:`.
- Provide an offline, deterministic test seam that runs without
  Docker, a registry, or network.
- Keep the rewrite safe under failure (atomic, mode-preserving,
  no stray temp files).

**Non-Goals:**

- Replace the hand-rolled YAML editing with a YAML tool or library.
- Change the raw Gemara bundle format, the mock registry, or any
  complyctl Go source.
- Generalize to arbitrary YAML indentation styles, CRLF line endings,
  or nested inline documents; the shipped LF/two-space/column-0
  convention is assumed and documented.
- Modify other devcontainer steps or provider setup.

## Decisions

### 1. Anchor on `^policies:` with an in-block state machine

Replace the `^targets:` print-before anchor with an awk state
machine that enters the `policies:` block at its column-0 header,
inserts the two-line item, and stays in-block until the next
column-0 key or end of file. An `END` clause flushes the entry when
`policies:` is the final block. A bidirectional
`(complypacks|targets)` anchor was rejected: it is unsafe when
`complypacks:` precedes `policies:` and when `policies:` is last.

The awk program stays POSIX-only (no gensub, no gawk extensions) so
it runs under mawk or gawk.

### 2. Explicit shape handling for empty and missing policies

- `policies: []` is replaced in place with a `policies:` header
  followed by the entry, preserving the surrounding sections.
- A missing `policies:` key causes the helper to emit a new
  `policies:` block (inserted before the first column-0 `targets:`
  when present, otherwise appended at EOF). It never emits a bare
  top-level sequence.

If neither a safe insertion point nor a syntactically valid result
can be produced, the helper exits non-zero with a message rather
than writing a broken config. A missing `policies:` key with a safe
insertion point is not an error shape; it always produces the block.

### 3. Exact-identity idempotency and misfiled detection

Presence is detected on the exact rendered line
`  - url: http://localhost:8765/policies/<name>`, matched with
`grep -qxF` rather than an unanchored substring. This prevents a
bundle such as `foo` from being suppressed by an existing
`.../policies/foo-bar` entry.

The helper also classifies where an exact matching line already
lives. If it is inside the `policies:` block, the run is a no-op. If
it is inside another block (for example `complypacks:` from a prior
buggy run), the helper prints a warning naming the misfiled line and
does not duplicate it as a policy without surfacing the condition.
Self-healing a misfiled entry is optional; the warning is the
required behavior per FR-003. If self-heal is implemented, it MUST
verify and remove the two-line item (the exact `url` line plus the
immediately following `    id: <name>` line); removing a lone `url`
line would orphan the `id` and is forbidden.

Invocation contract: `register-bundle-policy.sh <config-file>
<bundle-name>`. On success the helper writes exactly one of
`inserted`, `present`, or `misfiled` to stdout — that token is its
only stdout output, so the caller can capture it. Warnings and
errors go to stderr. It exits 0 on success or no-op and non-zero
only for an unproducible shape or an I/O failure. The caller sets
`NEW_BUNDLES_ADDED` only on `inserted` and preserves the documented
registry-restart behavior.

### 4. Extract a tested helper for offline coverage

Move the insertion into a small POSIX-shell helper
(`.devcontainer/scripts/register-bundle-policy.sh`) exposing a
single entry point that post-create.sh calls. Rationale: the full
post-create script performs network, build, and registry steps and
cannot be exercised offline; the helper is a narrow seam the FR-005
suite can run directly against fixtures.

Alternatives considered:

- Sourcing post-create.sh from the test: rejected because the
  script runs top-level side effects.
- Copying the awk program into the test: rejected because the test
  could pass while the shipped logic drifts.

### 5. Safe atomic rewrite

The helper writes to a temp file created with `mktemp` in the same
directory as the config (ensuring the final `mv` is atomic on the
same filesystem), records the original mode with GNU
`stat -c '%a'` (the offline suite declares GNU coreutils as a
prerequisite), installs a `trap` to remove the temp file on exit,
`chmod`s the temp to the original mode, then `mv`s it into place.
This replaces the fixed `${CONFIG_FILE}.tmp` path that could
collide or leak on abort.

## Risks / Trade-offs

- **awk dialect drift** -> Keep to POSIX awk constructs and run the
  FR-005 suite under the container's awk.
- **Unusual YAML layout (flow-style sections, tabs, comments on key
  lines)** -> Document the supported convention; the key-absent
  path fails clearly rather than corrupting the file.
- **Mode preservation on exotic filesystems** -> Verify `chmod`
  success; if it fails, report and leave the original in place.
- **Helper indirection diverges from inline logic** -> post-create
  MUST call the shipped helper (no duplicated awk) and the suite
  MUST invoke that helper.
- **Self-heal complexity** -> Warning-only is the baseline;
  self-heal is optional and must not remove a legitimate
  complypack entry without a clear log line.
- **Line endings** -> LF is assumed; CRLF or inline-comment
  normalization is out of scope.

## Migration Plan

No automatic data migration. Existing devcontainers re-run
`post-create.sh`; a bundle misfiled by the old logic is surfaced by
the new warning, and the Troubleshooting section of
`docs/TESTING_ENVIRONMENT.md` documents deleting the two-line
misfiled item and re-running. Rollback is restoring the prior
script.

## Open Questions

None. The downstream loud-vs-silent failure of a misfiled entry is
pinned by regression assertions rather than left assumed.
