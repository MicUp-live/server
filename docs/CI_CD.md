# CI/CD and releases

GitHub Actions is intentionally a thin runner: application checks, infrastructure
validation, releases, and deployment behavior live in `.mise.toml`. This makes
the commands runnable locally and in CI without separate shell-script logic.

## One-time AWS and GitHub setup

The account-level project at `../aws-accounts/micup-production` owns the S3
state bucket, GitHub OIDC provider, and GitHub deployment role. Apply it first
with your administrator credentials:

```bash
cd ../aws-accounts/micup-production
mise run apply
cd ../../server
mise run tofu:init
```

Confirm OpenTofu's migration prompt to move the existing
`infra/terraform.tfstate` into the encrypted, versioned S3 backend with S3
lockfiles. Do not commit a state file. No AWS access keys are stored in GitHub,
and this repository cannot modify the credential boundary that grants it
deployment access.

In GitHub, create a `production` environment, require the desired reviewers,
and set its `AWS_DEPLOY_ROLE_ARN` variable to that externally managed role ARN.
Restrict manual deployment and release workflows to maintainers.

## Workflows

- `CI` runs `mise run ci:verify`, `mise run release:check`, and
  `mise run ci:infra:validate`, and cancels stale runs when new commits arrive.
  The application, commit, and infrastructure-validation jobs use no AWS
  credentials or repository secrets. The infrastructure job runs on pull requests
  and `main` pushes alike, with no cloud access: it initializes OpenTofu with
  `-backend=false` and runs `tofu validate`, so it needs no OIDC token or
  `production` environment.
- `CI` also has a `Security scans` job that runs `mise run lint:security`:
  shellcheck, govulncheck (pinned `go run ...@v1.11.0`), and trivy
  (pinned `trivy@0.77.0`) over `infra` for HIGH/CRITICAL misconfigurations.
  These scans need network access, so they are CI-only and not part of the
  pre-commit `check`. Justified trivy exceptions live in `.trivyignore`.
- `CI` also has a `Plan infrastructure` job that runs only on pushes to `main`,
  never on pull requests. Only that job requests `id-token: write`. It assumes
  the read-only plan role in the `AWS_PLAN_ROLE_ARN` repository variable, whose
  trust policy accepts only the `ref:refs/heads/main` OIDC subject, and runs
  `mise run ci:infra:plan` (a production plan with `-lock=false` that writes
  nothing). To preview a plan for unmerged changes, an administrator runs
  `tofu -chdir=infra plan` locally, or a maintainer dispatches `Deploy production`
  with `plan_only=true` (protected `production` environment, deploy role).
- `Deploy production` is manual, waits for the protected environment approval,
  exchanges the GitHub OIDC token for the deploy role, then calls
  `mise run deploy:production`. With `plan_only=true` it runs
  `mise run build:all` and `mise run tofu:plan` instead of deploying. It always
  checks out `main`.
- `Update Canonical Reference Catalog` runs every Wednesday at 06:00 UTC (and on
  manual dispatch) in the `production` environment and calls
  `mise run reference:update`.
- `Release` is manual. Convco validates history, calculates the SemVer bump,
  generates notes, and the workflow creates the annotated `v*` tag and GitHub
  release. Run it only after the target commit is on `main`.

## Pre-commit gate

Run `mise install` and `mise exec -- lefthook install` after cloning. `lefthook.yml` runs two jobs in parallel on every commit:

- `mise run check`: `check:fitness` (OpenAPI drift, design tokens, gofmt, vet, hotspot baseline), `lint:shell` (shellcheck over bash tasks in `mise-tasks/`), `lint:tofu-fmt` (`tofu fmt -check`), `ci:infra:validate` (OpenTofu validate without a backend), `test` (Go packages with `-race` against local PostgreSQL 16), and `web:test`. It excludes builds, Playwright vignettes, and Sonar. Expect roughly 40 seconds.
- `mise run lint:sonar`: SonarQube CLI over staged files. The secrets scan is local and blocks the commit. Code-quality analysis needs network, `sonar auth login`, and a Sonar Vortex subscription on the SonarCloud org; when unavailable it skips with a message and never blocks. Set `SONAR_BLOCK=1` to also block on new quality issues. The CLI is pinned in `.mise.toml`.

`test` needs local PostgreSQL, which `db:up` starts on `127.0.0.1:5434` (override with `MICUP_PG_PORT`); see [local simulation](LOCAL_PRODUCTION_SIMULATION.md#postgresql-host-port).

## Authoring mise tasks

- **File-based tasks (`mise-tasks/`)**: Put executable leaf tasks under `mise-tasks/` (`chmod +x`). Subdirectory paths map to `:` namespaces (for example, `mise-tasks/db/migrate/production` becomes `db:migrate:production`), and `_default` adopts its parent directory name (`mise-tasks/dev/_default` becomes `dev`). Declare task metadata with `#MISE` headers (`description`, `depends`, `dir`, `sources`, `outputs`, `alias`).
- **Shell and script conventions**: For Bash tasks, start with `#!/usr/bin/env bash` and `set -euo pipefail`, use `exec` for leaf commands so signals propagate cleanly, forward `"$@"` when arguments are supported, and validate changes with `mise run lint:shell` (shellcheck, managed in `.mise.toml`). Standalone Python or other interpreter scripts can live directly in `mise-tasks/` with their own shebang and `#MISE` headers; `lint:shell` checks only bash scripts.
- **Composite tasks (`.mise.toml`)**: Reserve `[tasks.*]` definitions in `.mise.toml` for tasks-of-tasks that orchestrate other tasks via `depends`, sequential `run = [{ task = "..." }]`, or parallel `run = [{ tasks = [...] }]`.

## Conventional commits

Use `convco commit` locally to create commits, and `mise run release:check` to
validate them. Convco maps `feat` to a minor release, `fix` to a patch release,
and breaking changes to a major release. Chores, CI, documentation, tests, and
refactors appear as non-version-bumping changes by default.

Three pre-existing nonconforming commits are retained as historical record, so
CI validates only each pull request or push range. The first release workflow
uses commit `922e623` as the baseline until the first `v*` release tag exists;
after that it validates changes since the latest release tag.

## Pull request protection

Create a GitHub ruleset for `main` that requires the `CI` checks:
`Verify application`, `Validate conventional commits`, `Validate infrastructure`,
and `Security scans`, and
infrastructure`. Require at least one review and require branches to be current
before merging. Do not grant pull-request runs `id-token: write` or write permissions, and do
not trust the `pull_request` OIDC subject in any AWS role. A same-repository
pull request can change the workflow it runs, and even read-only AWS access
exposes Terraform state and Lambda environment secrets such as `AUTH_SECRET`.
Only the protected `production` environment may obtain deploy credentials; the
read-only plan role is limited to `main`.
