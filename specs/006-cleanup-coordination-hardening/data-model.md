# Data Model: Cleanup and Coordination Hardening

This feature changes control-flow and validation, not the on-disk schemas of
reports or manifests. The entities below describe the state that governs the new
behavior.

## Workspace Activity Record

- **Location**: `{workspace}/.complytime/coordination/operations/`
- **Purpose**: Gate `clean`/`get`/`init` while a provider operation is in flight
  or ends in an uncertain state.
- **Lifecycle**:
  - Created before a provider operation, with an activity ID and start time.
  - `CompleteNormal()` removes it when shutdown is confirmed.
  - Retained (fail-closed) on uncertain shutdown, forced termination, operation
    failure, or startup/handshake failure.
- **Change**: A completion-attested, non-cancelled discovery error
  with confirmed normal shutdown completes instead of retaining.
- **Invariant**: The record is removed only when shutdown is confirmed; all
  other uncertain paths retain it.

## Provider Client Lifecycle State

- **Fields (existing)**: `uncertain` (`Client`) and process state (`Client`);
  `startupUncertain` is a `Manager` field, enforced in `Manager.CleanupNormal`.
  `uncertain` is set by a served `Generate`/`Scan` RPC failure and,
  conservatively, by a `Describe` failure observed as a local context
  cancellation/deadline (`ctx.Err()`) or gRPC `Canceled`/`DeadlineExceeded` —
  even when the server reports a completed error. An error without
  the exact single SDK completion trailer also sets uncertainty;
  only a non-cancellation, completion-attested error may recover.
- **New/clarified field**: `servedOperation`
  — true once `Generate`/`Scan` is invoked; distinguishes operation failures
  from discovery-only noise.
- **Transition rules**:

| Event | uncertain | startupUncertain | Record outcome |
|-------|-----------|------------------|----------------|
| Completed `Describe` error with valid SDK trailer, non-cancelled, normal exit 0, no op served | not set | not set | removed |
| Interrupted or unattested `Describe` error, including older providers, even with exit 0 | set | not set | retained |
| `Describe` cancelled/deadline-expired (local `ctx.Err()` or gRPC `Canceled`/`DeadlineExceeded`), provider exits 0 | set | not set | retained (cancellation cannot confirm handler completion) |
| `Describe` fails, provider force-killed | depends on completion evidence | not set | retained (`!Success`) |
| `Describe` fails, provider self-exits/crashes non-zero | depends on completion evidence | not set | retained (`exited` or `!Success`) |
| Attested non-cancelled error, provider self-exits 0 in the pre-shutdown sample window | not set | not set | removed (pre-existing bounded limitation; T044) |
| Handshake/start fails before `Describe` | not set | set | retained |
| `Generate`/`Scan` RPC fails | set | — | retained |
| `Generate`/`Scan` force-killed with no RPC error | (not set) | — | retained (`!Success`) |
| Handled application error in a successful `Generate`/`Scan` RPC | (not set) | — | removed (if shutdown normal) |

## Generation State

- **Location**: `{workspace}/.complytime/generation/<policyID>.json`
- **Purpose**: Record resolved-tree and complypack digests; decide whether
  evaluator artifacts are fresh.
- **Change**: Invalidation must be atomic with cache/state mutation or reliably
  retried; a busy retry must remove generation state and evaluator artifacts.
- **Backstop**: `IsFresh` digest comparison forces regeneration on mismatch even
  if invalidation was skipped.

### Persisted Complypack Invalidation State

- **Location**: User-scoped `state.json`, inside each complypack entry
  keyed by repository.
- **Fields**: `invalidation_generation` is an opaque mutation identity;
  `invalidation_completed` maps absolute, symlink-resolved workspace
  paths to the generation each workspace acknowledged.
- **Mutation**: A fresh fetch or cached-version switch assigns a new
  generation and resets completions. Paths accumulate within a generation
  until the next mutation replaces that map.
- **Completion**: Only the exact generation invalidated in that workspace
  is acknowledged. A newer generation refuses the older completion.
  Missing completion requests invalidation even on a matching digest.
- **Legacy input**: `invalidation_pending` is read-only compatibility
  state. Its stable token is acknowledged independently per workspace.
  Entries without either generation or legacy marker remain unchanged.
- **Persistence**: Linux/macOS writers apply targeted latest-state
  mutations under a nonblocking exclusive data-directory lock. Busy
  writers fail promptly with retry guidance; unavailable locking fails
  closed. Other platforms retain existing uncoordinated behavior.
  Network fetching and workspace invalidation do not hold this lock.
- **Limits**: Filesystem-removal retry and cache/state crash-window
  durability remain separate follow-ups in #1030.

## Report Publication Manifest

- **Location**: `{workspace}/.complytime/coordination/report-publications/`
- **Purpose**: Bind successful report paths and hashes to an activity
  ID/start.
- **Bounds**: per-report body `MaxReportBytes` (64 MiB),
  per-manifest `MaxBytes` (8 MiB), aggregate `MaxInventoryBytes`
  (256 MiB), `MaxEntries` (10,000).
- **Change**: Per-report size failure must not become a global inventory
  refusal when the report's complete own membership is trustworthy;
  membership-breaking failures keep the global refusal. Aggregate caps
  remain global.

## Managed Report and Evaluation Group

- **Managed report**: file under `{workspace}/.complytime/scan/`.
- **Evaluation group**: the connected report + evaluation log + metadata unit
  removed or retained together.
- **Change**: A single oversized, legacy, or delimiter-affected report whose
  complete own membership is trustworthy (references established reliably,
  e.g. fully read and parsed above the former 8 MiB limit under a supported
  raised bound or streaming) yields a localized group reason while
  independent groups remain plannable/removable; a read, size, parse, or
  evidence-resolution failure that prevents establishing references keeps
  the global refusal so a hidden link — even a sole reference — can never
  orphan an evaluation, and a shared reference from another report does not
  prove the failing report has no other links.
  Exceeding the former 8 MiB bound alone MUST NOT retain a fully parsed
  report within the supported bound; a separate blocker is required.

## Markdown Report Framing

- **Writer**: picks the smallest backtick fence length (>= 3) not present in the
  embedded log after a read bounded by `MaxReportBytes`. Embedding
  read/size errors propagate through the secondary formatter warning path.
- **Parser**: anchors on the last writer-shaped `markdownLogPrefix`
  opener and requires the exact matching closing suffix. Earlier complete
  embedded logs make membership ambiguous and MUST cause refusal;
  incomplete delimiter lookalikes do not.
- **Invariant**: Embedded YAML bytes are never escaped or rewritten.
