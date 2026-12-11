# Quickstart: Cleanup and Coordination Hardening

Verification commands for implementers and reviewers. Run from the repository
root after a story is implemented.

## Prerequisites

```bash
make build          # compile ./bin/complyctl
make build-test-provider
```

## Story 1 — Provider recovery

```bash
# Focused unit tests for the recovery / fail-closed matrix
go test ./pkg/provider/... -run 'TestManager_CleanupNormal|TestProviderCommands_' -race -v
go test ./cmd/complyctl/cli/... -run 'TestWithProviderOperation|TestProviderCommands_' -race -v
```

Expected: `describe-error` with graceful exit produces no retained record and a
subsequent no-op `withWorkspaceMutation` succeeds; force-killed, self-exit, and
startup-failure fixtures still retain.

## Story 2 — Publication and inventory robustness

```bash
go test ./internal/workspacecoord/... -run 'Publication' -race -v
go test ./internal/evidencecleanup/... -run 'Reports|Inventory|Markdown' -race -v
go test ./internal/output/... -run 'Markdown' -race -v
```

Expected: a >8 MiB report binds and scans exit 0; one over-bound report
localizes to its group; a Markdown report whose findings embed the full
delimiter literal validates and round-trips the log bytes.

## Story 3 — Complypack invalidation

```bash
go test ./cmd/complyctl/cli/... -run 'TestGet.*Invalidat|TestBusy' -race -v
go test ./internal/cache/... -run 'Complypack' -race -v
```

Expected: busy-then-retry re-invalidates; no stale `generation/` or
`.complytime/<evalID>/` remains.

## Story 4 — Cleanup correctness

```bash
go test ./internal/evidencecleanup/... -race -v
go test ./cmd/complyctl/cli/... -run 'TestClean' -race -v
go build ./... && make lint && make vet
```

Expected: shared directory/allowlist constants; preview cutoff under lock; no
`maxAgeDays`; no `✅ ... completed` output; tasks bookkeeping reconciled with a
final-head verdict citation.

## Full gate before any PR

```bash
make test-unit
make lint
make vet
openspec validate evidence-cleanup --strict   # only if that change file is edited
```

## Epic-level artifact check

```bash
git diff --stat main...HEAD -- specs/006-cleanup-coordination-hardening
# Files: spec.md plan.md research.md data-model.md quickstart.md tasks.md checklists/requirements.md
```
