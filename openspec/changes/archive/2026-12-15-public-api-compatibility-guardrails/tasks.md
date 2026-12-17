# Tasks

## 1. Compatibility baseline and analyzers

- [x] 1.1 Implement a strict shared baseline helper that selects the highest stable same-major tag, resolves its commit, materializes an isolated worktree, and reports the tag and commit; verify tag filtering, stable selection, missing-baseline failure, and worktree cleanup with automated tests.
- [x] 1.2 Add pinned Buf breaking and Go API analyzer commands that consume the shared baseline and fail closed on incompatible contracts, tool setup, package loading, and analyzer errors; verify compatible and incompatible protobuf and `pkg/provider` fixtures.
- [x] 1.3 Add strict Makefile targets for local protobuf, Go API, and combined compatibility analysis; verify each target returns non-zero when its tool or baseline is unavailable.
- [x] 1.4 Document the local commands and static-analysis limits, including unkeyed literals, struct comparability, and the complytime-providers#187 downstream validation handoff; verify documented commands and links are accurate.

## 2. Pull-request and release integration

- [x] 2.1 Add a read-only, SHA-pinned `api-compatibility` CI job that runs the combined strict target and publishes its baseline and diagnostics; verify it runs for pull requests and supported release-line pushes.
- [x] 2.2 Register the `api-compatibility` job ID in release preflight's explicit checks and verify the workflow configuration references it once.
- [x] 2.3 Update CI and contributor guidance for the compatibility job, pinned tooling, and merge/release evidence; verify the affected workflow documentation reflects the delivered job name.

## 3. Future major-version policy guidance

- [x] 3.1 Document that the current major has no breaking-change override and that incompatible APIs remain blocked on `main`.
- [x] 3.2 Retain future authorization requirements as policy guidance without creating a next-major branch, GitHub Environment, or exception job.
- [x] 3.3 Record that a future authorization workflow must preserve diagnostics, bind approval to the reviewed commit, collect consumer impact and migration steps, and coordinate complytime-providers#187.
- [x] 3.4 Verify baseline-resolution, tool-installation, package-loading, analyzer, and incompatible API failures all fail the current `api-compatibility` job.

## 4. Integration verification

- [x] 4.1 Run the compatibility targets against unchanged APIs and controlled incompatible Go and protobuf changes; verify pass and fail behavior matches `public-api-compatibility` scenarios.
- [x] 4.2 Run CI-parity checks required by the changed workflows and record locally verified configuration. Remote validation remains a workflow follow-up authorized by the maintainer.
- [ ] 4.3 Configure `api-compatibility` as a required status check in branch protection and verify a failing check blocks merging and release preflight.

Local CI-parity verification completed on 2026-10-28: Buf 1.50.0 and
`apidiff` v0.0.0-20251023183803-a4bb9ffd2546 passed through
`make api-compatibility`; `yamllint`, lint, vet, unit, build, E2E, and
integration checks also passed. GitHub check and preflight behavior remain
post-push verification.

## 5. Review feedback: local Buf minimum version

- [x] 5.1 Commit and push the revised proposal, design, requirements, and
  tasks before changing analyzer source or tests.
- [x] 5.2 Replace local Buf equality validation with validated semantic
  version comparison accepting stable versions at or above `1.50.0`.
  Report older versions as `buf >= 1.50.0 required, found <version>`;
  retain fail-closed tool-setup and analyzer errors.
- [x] 5.3 Add regression coverage for the minimum, newer patch/minor/major
  versions, numeric ordering, valid build metadata, older versions,
  malformed versions, prereleases, missing tools, and version-command
  failures. Verify accepted versions still run analysis and propagate
  incompatibility and operational failures.
- [x] 5.4 Update contributor and release guidance plus the changelog to
  distinguish local Buf minimum-version support from pinned CI execution;
  preserve the existing exact `apidiff` revision.
- [x] 5.5 Run the compatibility regression suites and applicable CI-parity
  checks. Confirm CI still installs Buf `1.50.0`, apidiff remains pinned,
  and required compatibility checks remain enforced.

## 6. Review feedback: diagnostics and test helpers

- [x] 6.1 Add quiet Git fetch and worktree creation to baseline resolution;
  verify routine progress is absent while baseline and failure diagnostics
  remain visible.
- [x] 6.2 Extract shared test-only assertions and Git-fixture helpers;
  reuse them in the baseline and analyzer suites without changing fixture
  semantics. Retain explicit per-suite temporary directories and cleanup.
- [x] 6.3 Run all compatibility regression suites and shell lint; verify
  production scripts do not depend on test helpers.

Review-feedback verification on 2026-10-29: `make api-compatibility`,
`make lint`, `buf lint`, compatibility-script ShellCheck, OpenSpec strict
validation, and changed contributor/release Markdown lint passed. The
unchanged CI workflow still installs Buf `1.50.0`; the Go analyzer and CI
retain the same exact `apidiff` revision. Repository-wide YAML lint and
pre-commit hooks encounter existing vendored/style issues; their automatic
unrelated edits were restored. Changelog duplicate-heading lint failures
also exist at the PR base. Gaze quality/classification cannot complete
because its analyzer was built with an older Go version.

## Workflow follow-up

- Run `/uf.review-council` and resolve any request-for-changes verdict before PR submission.
- After push, confirm GitHub emits the expected `api-compatibility` check and a failed run blocks release preflight.
- When a future major migration is approved, propose and review a separate protected authorization workflow before enabling any compatibility exception.
- Archive the change after implementation, review, and repository acceptance requirements are satisfied.

<!--
Unleash execution checklist
- [x] Step 0: Startup Cleanup
- [x] Step 1: Branch Safety Gate
- [x] Step 2: Resumability Detection
- [x] Step 3: Clarify (Step 1)
- [x] Step 4: Plan (Step 2)
- [x] Step 5: Tasks (Step 3)
- [x] Step 6: Spec Review (Step 4) -- iteration: 1/3
- [x] Step 7: Implement (Step 5) -- phase: 4/4, batch: 0/0, workers: 0/0
- [x] Step 8: Code Review (Step 6) -- iteration: 3/3
- [ ] Step 9: Retrospective (Step 7)
- [ ] Step 10: Demo (Step 8)
-->

<!-- spec-review: passed -->

<!-- code-review: passed -->

## Archive-readiness reconciliation (2026-12-15)

- Implementation merged through
  <https://github.com/complytime/complyctl/pull/944> on 2026-11-03.
  Its `api-compatibility` check succeeded. This confirms the expected
  GitHub check exists; it does not establish merge enforcement.
- `.github/workflows/ci_local.yml` still runs the compatibility job.
  `.github/workflows/release.yml` explicitly lists `api-compatibility`
  in release preflight's `ci_checks`. Existing local workflow
  regressions remain the recorded configuration evidence, not a
  fresh controlled remote failure proving preflight refusal.
- Read-only inspection of effective `main` rules returned deletion,
  creation, force-push, and pull-request rules, but no
  `required_status_checks` rule. The classic required-status-check
  endpoint returned HTTP 404, "Branch not protected".
  This does not mean that `main` has no ruleset protections.
- Task 4.3 remains unchecked. A repository administrator must
  configure the required `api-compatibility` status check through
  the normal governance process, then retain effective-rule and
  approved failure-case evidence for merge and release refusal.
  Agent gatekeeping rules prohibit making that protected change
  in this reconciliation; no settings or CI gates were edited.
- The commented execution checklist also retains unchecked
  retrospective and demo steps. No completion artifacts were found
  under `.uf`; the published PR's demo instructions are not proof
  of an executed demo. Preserve those workflow markers and recover
  their evidence or complete the corresponding workflow steps.
- Current strict OpenSpec validation passes. Keep this change active
  until task 4.3 and the remaining workflow evidence are resolved.

## Archival disposition (2026-12-15)

The user explicitly authorized archival of the delivered implementation
with the enforcement gap documented. Task 4.3 and the retrospective/demo
markers remain unchecked historical items; archival does not claim that
required-check enforcement or those workflow steps were completed.

Repository enforcement belongs to the separately reviewed organization
configuration in `complytime/.github`. Its safe-settings repository
override, `safe-settings/repos/complyctl.yml`, already owns the stricter
complyctl ruleset. The shared baseline's `{{EXTERNALLY_DEFINED}}` status
checks preserve existing configuration but do not create the missing
`api-compatibility` requirement. A repo-specific configuration follow-up
must not impose this check on every repository in the shared baseline.

No repository settings, quality gates, or sibling-repository files were
changed during archival. The archived-task audit retains these incomplete
historical items rather than reporting them as verified completion.
