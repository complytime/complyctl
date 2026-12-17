# Research: Cleanup and Coordination Hardening

**Baseline**: `origin/main` = `404f1057` (includes #1009 at `de96afdd`). All
citations verified with `git show origin/main:<path>`. This file records the
evidence that justifies each requirement; it is not a code change.

## R1. Provider recovery (FR-001..FR-005)

Causal chain confirmed:

1. `pkg/provider/client.go:240` — any `Describe` RPC error calls
   `c.uncertain.Store(true)`.
2. `pkg/provider/manager.go:74` — the client is retained even when it is
   skipped; `:79-84` calls `client.Close()` and `continue`s.
3. `pkg/provider/client.go:215-233` — `closeNormal` requires
   `exited || uncertain || cmd==nil || ProcessState==nil || !Success()` to be
   false (`:227-228`); the `uncertain` flag forces an error.
4. `pkg/provider/manager.go:143-152` — `CleanupNormal` joins retained clients'
   errors.
5. `cmd/complyctl/cli/workspace_access.go:99-102` — a non-nil shutdown error
   retains the activity record instead of `CompleteNormal`.
6. `internal/workspacecoord/activity*.go` `CheckNoActivity` blocks any entry,
   so `get`, `init`, clean preview, and clean run fail until manual deletion.
7. `pkg/provider/manager.go:19,76-83` runs `Describe` under a 30-second
   deadline context and closes the client immediately on error. With the
   store removed, a handler still blocked past the deadline lets the provider
   exit 0 under go-plugin's kill, releasing the record (PR #1024 review
   reproduction: activity record count zero after the deadline); base
   retained this case via the removed `uncertain.Store(true)`.

**Decision (revised 2026-12-16)**: non-cancellation status
alone cannot establish completion. Recovery now requires the exact
single versioned completion trailer from the SDK adapter, emitted
only after the provider implementation returns. Missing or invalid
evidence retains uncertainty; older providers need rebuilding to
enable completed-error recovery. Keep `Generate`/`Scan` unchanged.
Conservatively retain uncertainty when `Describe` fails by cancellation or
deadline — local `ctx.Err()` or gRPC `Canceled`/`DeadlineExceeded`, even when
the server reports a completed error — because cancellation cannot confirm
handler completion; the check must stay inside `Client.Describe`, since the
manager cancels its context immediately after the call. Keep `startupUncertain`
(`manager.go:70,145`) untouched. Recovery applies only when shutdown is
confirmed by the exit-0 predicate and the `Describe` RPC was not cancelled.
Force-kill (`!Success`), non-zero prior self-exit, and handshake failures
remain fail-closed. A status-0 self-exit that races the pre-kill `Exited()`
sample is treated as normal shutdown; this pre-existing bounded limitation
keeps follow-up T044 open.

Transport evidence: gRPC maps RST_STREAM to several statuses,
including `Internal`; its default `Stop` does not wait for handlers.
Even receipt of final response trailers does not independently prove
that provider code returned. An explicit adapter-owned completion
trailer avoids status/message heuristics and provider-side shutdown
changes. This is a completion convention for trusted provider peers,
not authentication of a hostile executable or proof of descendant exit.

## R2. Cleanup correctness (FR-006..FR-011)

- `internal/evidencecleanup/discovery.go:17` hardcodes `.complytime`, while
  `internal/complytime/consts.go:19` defines `WorkspaceDir` and
  `internal/reportpublication/publication.go:27` defines
  `ReportDirectory = ".complytime/scan"`. Drift makes discovery find nothing and
  print `Nothing to clean` while exiting 0.
- `discovery.go:100` and `removal_unix.go:100` each hardcode
  `ampel/opa/openscap`; one-sided edits inventory evidence that removal then
  refuses, retaining whole groups.
- `internal/evidencecleanup/preview.go:108` calls `NewAgeWindow` before
  `workspacecoord.Acquire:114`; `run.go:105-106` documents the invariant that
  the cutoff is captured inside the protected interval.
- `internal/evidencecleanup/consts.go:12` defines `maxAgeDays` with no reader;
  `age.go:29` already supplies the per-unit overflow bound.
- `cmd/complyctl/cli/clean_human.go:43` produces
  `StatusPassed + " " + mode + " completed."` (composed). The literal
  `Cleanup completed` appears only in tests/docs
  (`clean_human_test.go:67,149,176`, `docs/EVIDENCE.md:611`,
  `design.md:1049`), so a literal grep cannot find the producer.
- `openspec/changes/evidence-cleanup/tasks.md:678,685` leaves 11.12/11.13
  unchecked. The file itself records (a) a fresh-council requirement
  (`:693-698`), (b) that `c8d999e9`'s APPROVE WITH ADVISORIES does not extend to
  a later head (`:782-787`), and (c) an open Gaze/tooling limitation
  (`:826-828`). Therefore the reviewer's "mark [x]" remedy is unsound; the
  correct action is reconcile against a final-head verdict + archival.

## R3. Complypack invalidation (FR-012..FR-014, FR-021)

- `internal/cache/complypack_sync.go:206` stores the unpacked cache, `:216`
  updates state, `:219` saves `state.json`, then returns `fetched=true`.
- Only then does `cmd/complyctl/cli/get.go:765` call
  `invalidateGenerationForComplypack`; `withWorkspaceMutation`
  (`workspace_access.go:37-49`) takes an exclusive non-blocking lock
  (`internal/workspacecoord/directory_unix.go:34`) and fails `ErrBusy` when a
  scan holds the shared lock for its full duration.
- Retry: `complypack_sync.go:127-130` returns `(false, nil)` on matching digest,
  and invalidation is gated by `if fetched` (`get.go:750`), so retry silently
  skips invalidation.
- Self-heal: `cmd/complyctl/cli/scan.go:699-714` `needsRegeneration` +
  `internal/policy/generation_state.go:75-79` `IsFresh` force regeneration on
  digest mismatch. Residue is stale `{workspace}/.complytime/<evalID>/` and
  stale generation state, plus a spurious `get` failure — hence MEDIUM.
- Interaction: a lingering Describe-only activity record fails `CheckNoActivity`
  inside `withWorkspaceMutation` (`workspace_access.go:44`) and reaches the same
  skip path without concurrency.

## R4. Report publication robustness (FR-015..FR-020)

- `internal/reportpublication/publication.go:29` `MaxBytes = 8 << 20`
  (aggregates `:31` 256 MiB, `:33` 10,000 entries).
- `internal/workspacecoord/publication_unix.go:56-61` rejects reports over the
  bound; scan writes the report first (`scan.go:868,900`), then publication
  fails and the error is joined into the operation result
  (`workspace_access.go:96`) — success becomes a non-zero exit.
- Cleanup reuses the bound: `internal/evidencecleanup/reports.go:21`,
  `readManagedReport:226-244`; failures are tagged `CodeDiscovery`
  (`:149-154`), `InventoryReports` returns nil, and preview/run refuse the
  entire workspace (`preview.go:134-136`, `run.go:121-123`).
- `git log -S "MaxBytes = 8 << 20"` shows the bound and the package originate in
  #1009's `de96afdd`; pre-#1009 reports were written unbounded, so legacy
  oversized reports are a real global-wedge risk.
- `internal/evidencecleanup/publications.go:102-108` already refuses inventory
  globally for a manifest binding a missing report so an evaluation referenced
  only by that report is never an independent orphan; the same boundary must
  hold when a report's read, size, parse, or evidence resolution fails (PR
  #1024 review threads 4920286135, 4925841710). Specification risk only:
  current inventory already refuses globally — no runtime deletion exists at
  this PR (`TestInventoryReports_UnsafeAndOversizedReportRefuseWorkspace`
  passes at HEAD).
- Markdown: writer embeds raw log bytes between the `markdownLogStart` literal
  (`report_adapters.go:26`, 53 bytes) and `markdownLogEnd`, with no fence
  transform (`internal/output/markdown.go:292-307`). Parser
  `parseInventoryMarkdown` (`report_adapters.go:158-169`) returns
  "markdown lacks one unambiguous embedded EvaluationLog" when
  `bytes.Count(data, markdownLogStart) != 1` **before** `bytes.Cut`, so provider
  findings text containing the full literal is a validation error, not a silent
  hijack. The `\n\`\`\`` fence check (`:167-169`) is defense-in-depth.

## Decisions

| ID | Decision | Rationale |
|----|----------|-----------|
| D1 | SDK completion trailer + served-operation flag + conservative cancellation guard | Positive handler-completion evidence preserves fail-closed boundaries without protobuf or public-signature changes. |
| D2 | Localize per-report failures to group reasons, only with complete trustworthy membership | Matches `reports.go:60-64` stated intent; one bad report must not block unrelated cleanup; failures hiding references keep the global refusal, and shared references do not prove no other links. |
| D3 | Raise/stream report reads; keep aggregate caps | Bounded memory preserved; 8 MiB is not a product requirement. |
| D4 | Collision-free fence + last-start anchor | Preserves YAML bytes and readability; avoids escaping. |
| D5 | Coordinate before mutation or persist pending invalidation | Removes non-atomic sync/invalidate; retry must re-invalidate. |
| D6 | One epic, four sequenced PRs | Keeps ownership in one spec, avoids a multi-domain mega-diff, satisfies spec-before-code. |

## Open Questions (to resolve during implementation planning)

- Exact new per-report bound vs streaming-only (design choice; both satisfy
  bounded reads).
- Replacement text for `clean` output after removing the `✅` line (product
  decision; not blocking the spec).
