# Proposal

## Why

The devcontainer's mounted-bundle registration in
`.devcontainer/scripts/post-create.sh` anchors its awk insertion on
`^targets:` and prints the new policy entry immediately before it.
The shipped config orders `policies:` -> `complypacks:` ->
`targets:`, so every mounted bundle is written under `complypacks:`
instead of `policies:`. The bundle is then never registered as a
policy, and `complyctl get`/`generate` for it fails. This silently
breaks the private-bundle devcontainer workflow documented in
`docs/TESTING_ENVIRONMENT.md` (#749).

## What Changes

- Replace the section-blind `^targets:` insertion with a
  `^policies:`-anchored insert that stays inside the `policies:`
  block until the next column-0 key or end of file.
- Make insertion ordering-independent: correct for
  `policies -> complypacks -> targets`, `complypacks` before
  `policies`, and `policies` as the final block with no `targets:`.
- Handle `policies: []` by converting it to a list block, and handle
  a missing `policies:` key by creating the block without ever
  emitting a bare top-level sequence.
- Anchor idempotency detection to the exact line under `policies:`;
  warn when an entry is already misfiled under `complypacks:` and do
  not duplicate a policy-shaped entry. Optional self-heal removes
  only the verified two-line `url` + `id` item.
- Replace the fixed `${CONFIG_FILE}.tmp` write with a same-directory
  temp file that has `trap` cleanup and preserves the original file
  mode across the atomic `mv`.
- Add an offline, fixture-driven regression suite covering the
  reorder, policies-last, key-absent, empty-list, idempotent re-run,
  pre-misfiled, and grep substring-collision cases.
- Keep the script awk/grep/coreutils-only; introduce no new runtime
  tool dependency.

## Capabilities

### New Capabilities

- `devcontainer-bundle-registration`: How the devcontainer
  post-create step registers mounted Gemara policy bundles into the
  workspace `complytime.yaml` `policies:` list, including
  ordering-independent placement, idempotency, and safe atomic
  writes.

### Modified Capabilities

None. No existing capability under `openspec/specs/` covers
devcontainer bundle registration; the archived
`bundle-cache-prepopulation` change was never promoted to a main
spec.

## Impact

- **Shell**: `.devcontainer/scripts/post-create.sh`, Step 4b bundle
  registration only; no other devcontainer step changes.
- **Tests**: a new offline bash regression suite under `tests/` with
  fixtures derived from `tests/cross-repo/testdata/complytime.yaml`;
  a `Makefile` target to run it without Docker or a registry.
- **CI**: a step in `.github/workflows/ci_local.yml` runs the offline
  regression target; if it must gate releases, the hard-coded
  `ci_checks` list in `.github/workflows/release.yml` includes it.
- **Docs**: `docs/TESTING_ENVIRONMENT.md` Private Bundles section and
  Troubleshooting remediation, `AGENTS.md` Recent Changes plus Build
  & Test Commands and Project Structure, and `CHANGELOG.md` entry.
- **Config/tooling**: no new dependency; no change to complyctl core
  Go source, the provider API, or the mock registry.
- **Downstream behavior**: the precise failure mode of a misfiled
  complypack entry (loud vs silent) is asserted by the regression
  suite rather than assumed.
