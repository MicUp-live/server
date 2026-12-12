# CI/CD and releases

GitHub Actions is a thin runner: checks, builds, deploy steps, and release
logic are mise tasks, so every step runs the same way locally and in CI.

Three workflows:

| Workflow | Trigger | What it does |
| --- | --- | --- |
| `CI` (`ci.yml`) | pull request | Proves the change is shippable. Only `Plan infrastructure` gets AWS credentials, and only the read-only plan role. |
| `Main` (`main.yml`) | push to `main` (+ manual) | Verify, build, deploy to production, then tag/release. |
| `Catalogs` (`catalogs.yml`) | Wednesdays 06:00 UTC (+ manual) | Refresh the reference and YouTube catalogs on the CDN. |

There is no separate deploy or release workflow: **every merge to `main` is
deployed to production**, and it is tagged when its commits warrant a version.

## One-time AWS and GitHub setup

The account-level project at `../aws-accounts/micup-production` owns the S3
state bucket, GitHub OIDC provider, the GitHub deployment role, and the
read-only pull-request plan role. Apply it first
with your administrator credentials:

```bash
cd ../aws-accounts/micup-production
mise run apply
cd ../../server
mise run tofu:init
```

Do not commit a state file. No AWS access keys are stored in GitHub, and this
repository cannot modify the credential boundary that grants it deployment
access. The deploy role trusts only the `environment:production` OIDC subject.

In GitHub, the `production` environment allows deployments from `main` only and
holds the `AWS_DEPLOY_ROLE_ARN` variable (optional: `MICUP_BUDGET_PROJECT_FILTER`).
The `AWS_PLAN_ROLE_ARN` variable is a repository variable, not an environment
variable, because the plan role is only for pull requests.
It has **no required reviewers**: merging the PR is the approval. Adding
reviewers would pause every `Main` run (and the weekly catalogs) until approved.

## Pull requests: `CI`

The first five jobs run in parallel with read-only `contents` permission, and
`Plan infrastructure` follows `Build`; a new push cancels the previous run.

| Job | Runs | Required |
| --- | --- | --- |
| `Verify application` | `mise run check`: fitness (OpenAPI drift, tokens, gofmt, `go vet`, hotspots), shellcheck, actionlint, `tofu fmt`, `tofu validate`, Go tests with `-race` against PostgreSQL 16 (compose), web tests | yes |
| `Validate conventional commits` | `release:check` on the PR range, plus a release preview in the job summary (the version and notes `Main` will publish) | yes |
| `Validate infrastructure` | `tofu fmt`, offline `tofu validate`, trivy IaC scan (HIGH/CRITICAL; exceptions in `.trivyignore`) | yes |
| `Build` | `mise run build:all`: production web bundle and the reproducible linux/arm64 Lambda zips; uploads `dist/*.zip` (1-day retention) for `Plan infrastructure` | recommended |
| `Security scans` | govulncheck (pinned `@v1.11.0`) | recommended |
| `Plan infrastructure` | After `Build`, same-repository PRs only: read-only `tofu plan -lock=false` with the hardened plan role, then `deploy:guard`, with plan counts in the job summary | no |

Security scans run only on pull requests; `Main` does not repeat them.
The Go tests need PostgreSQL but not LocalStack (verified with S3/SQS
endpoints pointed at a closed port), so CI starts only the `postgres` service.

### Plan infrastructure

`Plan infrastructure` (Phase 2B of the [SSM cutover](../RUNBOOK.md#ssm-cutover-one-time))
shows what merging a PR would change in production, and fails the PR early if
that change would destroy stateful resources.

- **Same-repository PRs only.** It runs only when
  `github.event.pull_request.head.repo.full_name == github.repository` and the
  actor is not Dependabot. PRs from forks get no OIDC token from GitHub, so the
  job is skipped rather than failed; fork PRs are still gated by the other
  checks. Never add a `pull_request_target` workflow that assumes this role.
- **Least privilege.** It is the only PR job with `id-token: write`. It assumes
  `micup-production-github-actions-plan` through `vars.AWS_PLAN_ROLE_ARN`. That
  role trusts only this repository's `pull_request` OIDC subject (not `main`,
  which uses the deploy role), cannot write to AWS or the state bucket, and
  denies `ssm:GetParameter*`, `secretsmanager:*SecretValue`, `kms:Decrypt`,
  reads of any state object except the current server state, reads of old
  state object versions, and application data reads (DSQL, DynamoDB items,
  logs, SQS messages). This is safe only because no secret values live in
  OpenTofu state or Lambda environment variables: `AUTH_SECRET` is an SSM
  `SecureString` that OpenTofu never manages.
- **Same artifacts as the deploy.** It downloads the `dist/*.zip` files that
  `Build` produced, so the plan hashes the same Lambda code the merge would
  ship.
- **Read-only plan.** `mise run deploy:plan --no-lock` runs
  `tofu plan -lock=false`, because the role cannot write the S3 lock file.
  `Main` keeps the default locking. The binary plan and `tfplan.json` stay on
  the runner and are deleted at the end of the job; they are never uploaded.
- **Guard.** `mise run deploy:guard` inspects the saved plan and fails the PR
  check if it deletes or replaces a stateful resource, with the blocked
  resources listed in the log and job summary. It also writes the plan's
  create/update/replace/delete/forget counts to the job summary. There is no
  override on pull requests; a deliberate destructive change uses the manual
  `Main` override after merge.
- `Main` still plans again at deploy time against the merged tree and current
  state, so the PR plan is a preview, not the plan that gets applied.

Vignettes (`scripts/vignettes`) are not in CI: they need the full local stack
(API, workers, LocalStack, Vite dev server), Chrome, and bootstrapped bot
accounts. Run them locally for UI changes.

The Help Center does not need them to build: `mise run web:build` (part of
`build:all` in CI and `Main`) generates all 23 `/docs/help/` pages and
`sitemap.xml` into `web/dist/` from the committed `manifest.json` and
screenshots, and fails on a missing screenshot, SEO tag, or local link.
`mise run check` runs the generator tests via `web:test`. Re-capturing
screenshots is the only Playwright step (`mise run docs:walkthroughs`).

## Main: verify, build, deploy, release

`Main` runs on every push to `main`. One run at a time (`concurrency:
production`, never cancelled). If several merges land during a run, GitHub keeps
only the newest pending run; it contains the earlier commits, so nothing is lost.

1. **`Verify main`** and **`Build artifacts`** run in parallel. `Verify main`
   repeats `mise run check` because the ruleset does not require branches to be
   up to date and rebase merges create new commits, so the merged tree was never
   tested as a whole. `Build artifacts` uploads `dist/*.zip` and `web/dist`.
2. **`Deploy production`** (environment `production`, deploy role via OIDC)
   ships exactly those artifacts:
   - `deploy:plan`: `tofu plan -out=tfplan` (+ `tfplan.json`).
   - `deploy:guard`: fails before anything changes if the plan deletes or
     replaces a stateful resource (DSQL, S3 bucket, SQS queue, CloudFront
     distribution, Route 53 zone, ACM certificate, SES identity, log groups,
     `random_password`/`random_id`, and any KMS, Cognito, DynamoDB, RDS, or
     Secrets Manager resource). `forget` actions (a `removed` block with
     `lifecycle { destroy = false }`) only drop state and are allowed and
     listed; deleting a resource block without one is still blocked.
   - `db:migrate:production`: embedded, additive schema migrations on DSQL, tracked in `schema_migrations` by SHA-256 checksum (a modified applied migration fails the deploy before apply).
   - `deploy:apply`: applies the saved plan exactly as guarded.
   - `deploy:web:sync`: two-pass S3 sync of `web/dist`. Hashed `assets/*` and `fonts/*` upload first with `public, max-age=31536000, immutable` and no `--delete`, so open tabs keep their old chunks. Everything else uploads with `public, max-age=0, must-revalidate` and `--delete`. Then one `/*` CloudFront invalidation (one path).
   - `deploy:smoke`: `/` returns 200 and `/api/v1/healthz` returns 204, plus the prerendered pages, SEO redirects, Help Center, `robots.txt`, `sitemap.xml`, `Cache-Control` headers (`must-revalidate` on `/` and `sitemap.xml`, `immutable` on a hashed `/assets/*.js` chunk), and `Content-Security-Policy`/HSTS headers, with retries.
3. **`Release`** runs only after a successful deploy, so a tag means "live in
   production". `release:publish` computes `convco version --bump`. If no
   `feat`/`fix`/`perf`/`security`/breaking commit landed since the last tag, or
   the tag already exists, it skips with a message. Otherwise it creates the
   annotated `vX.Y.Z` tag, pushes it, and creates the GitHub release with notes
   for that version only.

A failed deploy is not tagged; the next successful run tags everything since
the last release. Re-running a failed `Release` job is safe.

### Manual runs

`gh workflow run main.yml --ref main` re-runs the whole pipeline (for example,
after a transient failure). Inputs:

- `plan_only=true`: verify, build, plan, and guard only (no migrate, apply, web
  sync, or release). Use this to preview the production plan, for example
  after changing `MICUP_BUDGET_PROJECT_FILTER`.
- `allow_destructive`: the destructive override. Only the exact text
  `destroy stateful resources` sets `ALLOW_DESTRUCTIVE=true` for the guard;
  anything else leaves the guard on. Use it only after reviewing the blocked
  run's plan and taking backups; prefer a `plan_only=true` run first.

Locally, `mise run deploy:production` runs `build:all` then the same
`deploy:ship` steps (plan, guard, migrate, apply, web sync, smoke) with your
credentials; `ALLOW_DESTRUCTIVE=true` overrides the guard there too.

## Catalogs

`Catalogs` runs both refreshes in parallel every Wednesday at 06:00 UTC in the
`production` environment: `mise run reference:update` (vendor reference
dictionary) and `mise run reference:youtube` (KaraokeNerds YouTube creators).
Both read the bucket and distribution from `tofu output`; dispatch with
`catalog=reference|youtube|all` to run one. They publish only under
`reference/`, which web deploys exclude.

## Caching

`.github/actions/setup` installs the pinned mise toolchain (mise-action caches
it) and restores the Go module cache, a per-job Go build cache, and the npm
download cache. Only `main` runs save caches; pull requests restore them
read-only, so PRs start warm without filling the 10 GB repository cache.

## Pre-commit gate

Run `mise install` and `mise exec -- lefthook install` after cloning. `lefthook.yml` runs two jobs in parallel on every commit:

- `mise run check`: `check:fitness` (OpenAPI drift, design tokens, gofmt, vet, hotspot baseline), `lint:shell` (shellcheck over bash tasks in `mise-tasks/`), `lint:actions` (actionlint over workflows), `lint:tofu-fmt` (`tofu fmt -check`), `ci:infra:validate` (OpenTofu validate without a backend), `test` (Go packages with `-race` against local PostgreSQL 16), `test:guard` (`deploy:guard` against synthetic plans), and `web:test`. It excludes builds, Playwright vignettes, and Sonar. Expect roughly 30–40 seconds warm. CI's `Verify application` runs the same task.
- `mise run lint:sonar`: SonarQube CLI over staged files. The secrets scan is local and blocks the commit. Code-quality analysis needs network, `sonar auth login`, and a Sonar Vortex subscription on the SonarCloud org; when unavailable it skips with a message and never blocks. Set `SONAR_BLOCK=1` to also block on new quality issues. The CLI is pinned in `.mise.toml`.

`test` needs local PostgreSQL, which `db:up` starts on `127.0.0.1:5434` (override with `MICUP_PG_PORT`); see [local simulation](LOCAL_PRODUCTION_SIMULATION.md#postgresql-host-port).

## Authoring mise tasks

- **File-based tasks (`mise-tasks/`)**: Put executable leaf tasks under `mise-tasks/` (`chmod +x`). Subdirectory paths map to `:` namespaces (for example, `mise-tasks/db/migrate/production` becomes `db:migrate:production`), and `_default` adopts its parent directory name (`mise-tasks/dev/_default` becomes `dev`). Declare task metadata with `#MISE` headers (`description`, `depends`, `dir`, `sources`, `outputs`, `alias`).
- **Shell and script conventions**: For Bash tasks, start with `#!/usr/bin/env bash` and `set -euo pipefail`, use `exec` for leaf commands so signals propagate cleanly, forward `"$@"` when arguments are supported, and validate changes with `mise run lint:shell` (shellcheck, managed in `.mise.toml`). Standalone Python or other interpreter scripts can live directly in `mise-tasks/` with their own shebang and `#MISE` headers; `lint:shell` checks only bash scripts.
- **Composite tasks (`.mise.toml`)**: Reserve `[tasks.*]` definitions in `.mise.toml` for tasks-of-tasks that orchestrate other tasks via `depends`, sequential `run = [{ task = "..." }]`, or parallel `run = [{ tasks = [...] }]`.

## Conventional commits

Use `convco commit` locally to create commits, and `mise run release:check` to
validate them. Convco maps `feat` to a minor release; `fix`, `perf`, and
`security` to a patch release; and breaking changes to a major release. `build`,
`chore`, `ci`, `docs`, `refactor`, `style`, and `test` do not bump the version,
so merging only those deploys without a new tag.

Three pre-existing nonconforming commits are retained as historical record, so
CI validates only each pull request range. Preview the next release locally with
`mise run release:publish --dry-run`.

## Pull request protection

The `Protect main` ruleset requires one approving review (plus code-owner
review), linear history with rebase merges, and these status checks:
`Verify application`, `Validate conventional commits`, and
`Validate infrastructure`. It does not require branches to be up to date, which
is why `Main` re-runs `check`. `Build` and `Security scans` run on every PR but
are not required until they are added to the ruleset.

Only `Plan infrastructure` gets `id-token: write` on pull requests, and only to
assume the read-only plan role, which trusts only this repository's
`pull_request` OIDC subject. Do not grant any other pull-request job
`id-token: write`, do not give pull-request runs write permissions, and never
trust `pull_request` in the deploy role. Only the `production` environment
(deployments from `main`) may obtain deploy credentials.
