# AGENTS.md — MicUp.live Server

## Stack
Go 1.26 BFF + workers | Vite+Preact `web/` | PostgreSQL 16 local / Aurora DSQL prod | S3+CDN catalogs | SQS | mise

## Sources of Truth
[CONCEPTS](docs/CONCEPTS.md) | [CONTRACTS](docs/CONTRACTS.md) | [openapi.yaml](docs/openapi.yaml) (canonical; copies generated) | [TASKS](TASKS.md) | [ARCHITECTURE](ARCHITECTURE.md) | [RUNBOOK](RUNBOOK.md) | [CONTRIBUTING](docs/CONTRIBUTING.md) | `.mise.toml` + `mise-tasks/`
- Intent, accepted future policy, current code, and verified production differ. Record discrepancies; never treat an obsolete finding or a bug as intended.

## Hard Rules
- Authentication, host eligibility, ownership, and credential scopes are separate checks. Restricted credentials never mint broader or longer-lived authority.
- Reads used for admission/placement are correctness: propagate read failures, guard state/version at commit. Atomic write ≠ valid stale read; eventually consistent index ≠ authoritative enumeration.
- Queue change + observable version commit together, including idempotent replay results. Test doubles/alternate stores must not weaken guarantees.
- Conflict retries reload and recompute with a bound. Process-local locks do not span Lambdas. Concurrency tests use controlled interleavings; sleeps and `-race` are not evidence.
- Exports distinguish unavailable from empty. Cascades/background work expose partial failure with a documented recovery path. If storage cannot enforce a guarantee, say so; no best-effort substitutes.
- Keep participant identity, request lifecycle, rotation, stage protection, and playback meaning distinct. Import merge/pruning follows its specific contract.
- Never weaken assertions, skip failures, raise limits or hotspot baselines, disable authorization, or hide storage errors to pass checks. Intentional contract changes need explanation plus spec/test changes.
- Secrets live only in SSM SecureString parameters managed by `mise run secrets:*` (RUNBOOK "Secrets"). Never put a secret in OpenTofu (`random_password`, `aws_ssm_parameter` values, variables), Lambda env vars, logs, or argv. Never read or print secret values, state files, or Lambda env.
- Comments: ONLY non-obvious "why" (concurrency, fencing, quirks). Docs/prompts: terse imperative bullets, zero fluff.

## Ownership
`internal/{queue,event,songbook,catalog,account,auth}` own capabilities; `internal/app` routing; `internal/handlers` adapters; `internal/store[/postgres]` persistence; `web/src` UI. Adapters translate; capabilities orchestrate; persistence commits atomically. Detail: ARCHITECTURE.md.

## Testing (Pets vs. Cattle)
- TDD unit tests = cattle: `*_local_test.go`, `*.local.test.js(x)` are gitignored; never commit them.
- Contract tests = pets: HTTP/router, real PostgreSQL, Playwright vignettes. Bugs get a contract-level regression.
- API/schema/behavior changes update OpenAPI, CONTRACTS, and tests in the same commit.
- Postgres tests skip without `DATABASE_URL`; a skipped run is not evidence.

## Pre-Commit Gate
- Run `mise install` and `mise exec -- lefthook install` after cloning.
- `mise run check` = hook gate and the PR `Verify application` job (fitness, shellcheck, actionlint, tofu fmt, infra validate, Go, deploy-guard, and web tests). Needs `mise run db:up`.
- `mise run lint:sonar` scans staged files: secrets block, quality warns. Resolve actionable findings. Never `--no-verify`.

## Verification
| Change | Evidence |
| --- | --- |
| Docs | Paths/commands exist; `git diff --check` |
| Go | Contract regression; `mise run test`; `mise run check:fitness` |
| DB/concurrency | `mise run test:postgres` (`-count=1`): 40001 retries, `FOR UPDATE`, rollback |
| Auth | Real router/middleware tests; denied cases |
| Frontend | `mise run web:test`, `web:build`, vignettes |
| API/headers | `openapi:sync` then `openapi:check`; CORS |
| Workers/infra | `mise run ci:verify` |
- Non-trivial code/API/persistence/infra: zero-context read-only subagent diff review before commit; fix high/medium findings.
- Report commands, results, gaps. Update TASKS evidence; mark done only when criteria pass.

## Commits
- Review the diff first. Conventional Commits via `mise exec -- convco commit`; validate with `mise run release:check`.

## Releases and deploys
- Every merge to `main` deploys to production via `.github/workflows/main.yml` (verify, build, guarded plan/apply, smoke), then tags only if convco bumps. Never tag or release by hand.
- Commit types decide the release: `feat` minor; `fix`/`perf`/`security` patch; others none. Preview: `mise run release:publish --dry-run`. See docs/CI_CD.md.
