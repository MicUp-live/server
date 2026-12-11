# Contributing

Short rules live in [AGENTS.md](../AGENTS.md). This guide holds the longer process notes.

## Reading and sources of truth

Read only the material relevant to the task. For refactoring, start with [concepts](CONCEPTS.md) and [contracts](CONTRACTS.md), identifying the concepts and contract IDs affected by the change.

Requirements, accepted future behavior, current implementation, and verified production behavior are different things. Check historical claims against current code and TASKS evidence. When they disagree, record the discrepancy; do not force an obsolete finding onto changed code or silently treat a bug as intended behavior.

## Working on a change

- Start with `git status --short`, applicable directory instructions, and the relevant task. Preserve unrelated user changes.
- Trace the affected operation and its callers, including browser, developer API, OpenKJ, compatibility routes, workers, and operator tools where applicable.
- For stateful changes, give a short implementation note in the task or progress update: the invariant, callers, commit boundary, conflict/retry behavior, failure response, and regression scenarios. Routine choices can be resolved from existing contracts and local patterns; ask when unresolved product or security semantics materially change the result.
- Prefer a coherent change that includes affected callers, persistence, contracts, and tests. Incremental replacement is usually easiest to verify. Larger replacements need characterization, compatibility, migration, and recovery evidence. Remove superseded paths or identify their compatibility owner and removal condition.
- Before completion, inspect the final diff, run `git diff --check`, and map the applicable acceptance criteria to named tests or other recorded verification.
- For non-trivial code, API, persistence, or infrastructure changes, run a zero-context read-only subagent review of the full diff and new files before committing, and fix high/medium findings before final verification.
- Update TASKS evidence as work progresses, marking completion only when criteria pass. Report changed behavior, commands/results, and remaining gaps. Distinguish inspection, automated tests, and production observations. For unfinished work, record the task ID, changed files, checks, unresolved issue, and next step.

## Verification detail

| Change | Required evidence |
| --- | --- |
| Documentation | Verify referenced paths/commands, reconcile conflicting claims, run `git diff --check`; no application suite needed |
| Go behavior | Focused contract-level regression, `mise run test` (or `mise run test:postgres` for store tests), fitness checks |
| PostgreSQL / Aurora DSQL or concurrency | Real PostgreSQL 16 tests with `-count=1` against `DATABASE_URL` (`mise run test:postgres` or focused `go test -count=1 ./internal/store/postgres -run ...`), including conflicts, `SQLSTATE 40001` retries, `FOR UPDATE` fencing, and rollback; fakes alone do not prove persistence guarantees |
| Authentication/authorization | Tests through the real router/middleware for applicable credentials, tenant boundaries, and denied actions |
| Frontend behavior | `npm --prefix web test`, `npm --prefix web run build`, token checks, and browser/vignette verification of user-promised interactions when available |
| API or headers | Update canonical OpenAPI, run `mise run openapi:sync` then `mise run openapi:check`; verify adapters and applicable CORS preflight/exposed headers |
| Workers or local/cloud wiring | `mise run ci:verify` |
