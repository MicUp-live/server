# MicUp.live

A professional management platform for karaoke providers to share their songbooks and manage live events. 

MicUp.live solves the "binder problem" for local KJs by turning messy local media folders into a beautiful, searchable digital catalog that singers can access instantly on their phones.

## Documentation Index

| Document | Purpose |
| :--- | :--- |
| [**Concepts**](./docs/CONCEPTS.md) | Durable product vocabulary, actor boundaries, and design intent for refactors. |
| [**Refactor Contracts**](./docs/CONTRACTS.md) | Stable behavioral requirements, evidence map, known gaps, and refactor checklist. |
| 🏛️ [**Architecture & System Design**](./ARCHITECTURE.md) | Static-first serverless BFF pattern, PostgreSQL / Aurora DSQL schema, S3 compiler, and security model. |
| 💻 [**Local Development Environment**](./docs/LOCAL_PRODUCTION_SIMULATION.md) | Zero-cost offline stack with PostgreSQL 16 and LocalStack S3/SES. |
| 📋 [**Tasks & Roadmap**](./TASKS.md) | Active priorities, open roadmap items, and explicit non-goals. |
| 🚨 [**Production Runbook**](./RUNBOOK.md) | Deployment, logs, incident recovery, and release rollbacks. |
| 🤖 [**Agent Rules**](./AGENTS.md) | Terse hard rules, testing, pre-commit gate, and verification table for agents and contributors. |
| 🤝 [**Contributing**](./docs/CONTRIBUTING.md) | Working on a change, reading order, and evidence reporting. |
| 🔁 [**CI/CD & mise tasks**](./docs/CI_CD.md) | Workflows, pre-commit gate, task authoring, and releases. |
| 🎨 [**Branding & Design System Guide**](./docs/BRANDING_GUIDE.md) | Brand essence, "Stage Obsidian & Neon Spotlight" design system, logo anatomy, typography, and copywriting guidelines. |

## The Vision: "Easy Sharing & Live Stage Control"

1.  **For the KJ:** An Assistant that scans local media folders and imports software catalogs (VirtualDJ `database.xml`, PCDJ, SongbookDB, OpenKJ, MTU Hoster) with deduplication, soft-pruning, and cloud sync in seconds.
2.  **For the Live Show:** Decoupled events with custom Show Codes (e.g. `OMALLEY`), live queue rotation, bump reordering, TV Stage displays with QR codes, and performance history tracking.
3.  **For the Singer:** Fast, zero-app mobile catalog search, universal favorites and pitch memory (`-3♭` to `+3♯`) that follow singers across every show, collapsible artist accordions, Web Push + in-page stage alerts ("On Deck" and "Up Next", with an optional Add-to-Home-Screen PWA for iPhone lock-screen alerts), and a screen wake lock that re-acquires on return to the tab.

## Tech Stack (Serverless & Static-First)

| Component | Technology | Role |
|-----------|------------|------|
| **Frontend** | Vite + Preact | Static SPA hosted via CloudFront & S3 for sub-second global delivery. |
| **Backend (API)** | Go 1.26 (ARM64) | High-performance API for event management, queues, and metadata sync. |
| **Database** | Amazon Aurora DSQL | Serverless PostgreSQL-compatible cloud database with IAM token auth (`postgres:16-alpine` locally). |
| **Search & Virtualization** | MiniSearch + TanStack Virtual | Instant client-side fuzzy search and smooth scrolling over 50,000+ tracks. |
| **Singer Repertoire** | Web LocalStorage + Normalized Hash | Universal favorites and pitch memory persisted across venues with zero login wall. |
| **Alerts & Display** | Web Push (VAPID) + Notifications + Audio + WakeLock | Screen wake lock (re-acquired on `visibilitychange`) while the queue is open or a request is active, plus OS-level "On Deck" and "Up Next" alerts via in-page polling and RFC 8291/8292 Web Push (in-tab on Android; optional Add-to-Home-Screen PWA on iOS). |

## Key Workflows

### 1. Catalog Import & Safe Sync
The KJ drags their music folder or software export (VirtualDJ `database.xml`, CSV, TSV, PCDJ Karaoki, SongbookDB, MTU Hoster) into the dashboard. The parser normalizes track metadata, tags duplicates, and performs an atomic sync with soft-pruning so manual edits are never lost.

### 2. Live Events, Multi-Host Collaboration & KJ Command Center
KJs can manage multiple shows (e.g. Tuesday at O'Malley's, Thursday at Dive Bar) sharing the same master songbook—or invite fellow verified hosts by email with scoped **Edit catalog** and **Host shows** permissions so multiple KJs can run independent shows simultaneously from one shared (even private) library while the owner retains full control. Shows feature:
- 1-click launch with custom Show Codes (e.g. `OMALLEY`)
- Fullscreen TV Stage view (`/stage/event/:id`) with large QR codes and live ticker announcements
- Walk-up Kiosk mode (`/kiosk/event/:id`) with inactivity reset timeouts
- Request controls: pause/resume, bump up/down, up-next promotion, and performance history
- Multi-mode queue rotation: Fair Priority (turn-weighted smart weave with 3-song stage lock buffer), Classic Round Robin (singer song stacking with round tiers), and First-Come, First-Served

### 3. Universal Singer Repertoire & Pitch Memory
Singers scan the stage QR code or enter the Show Code without downloading an app or creating an account.
- Starred songs and artists follow singers to every MicUp show using normalized `(artist, title)` keys.
- Pitch transposition choices (e.g. `-1♭`) are remembered forever per song.
- Multi-mode songbook lets singers browse flat (`🎵 By Song`), grouped (`🎤 By Artist` with song counts), or personal repertoire (`⭐ Favorites`).
- Browser notifications alert singers when they are "On Deck" (1 song away) and "Up Next on Stage".
- Performance history logs "Songs Sung Tonight" with a 1-click "Sing Again" re-request button.

## Development Setup

### Prerequisites
- [Go 1.26+](https://go.dev/)
- [Node.js 22](https://nodejs.org/)
- [Python 3.14](https://www.python.org/)
- [mise](https://mise.jdx.dev/) for tool versions, the Python virtualenv, and project tasks

### Running Locally
```bash
# Install project tools and Python tooling dependencies
mise install
mise run python:install

# Start the full local AWS simulation and the backend API on :8080
mise run local:up
mise run dev

# Start the Frontend (UI on :3000)
mise run web:dev
```

Mise creates and activates the ignored `.venv` for `mise run` and `mise exec`.
OpenAPI and fitness tasks install the pinned Python dependencies automatically.

The backend uses PostgreSQL 16 locally (`micup-postgres` on `127.0.0.1:5434` via `DATABASE_URL`; host port configurable with `MICUP_PG_PORT`) and Amazon Aurora DSQL in production (`POSTGRES_DSQL_MODE=true` with IAM token auth via `aws-sdk-go-v2/feature/dsql/auth`, zero static passwords, and no VPC required). LocalStack supplies local S3 and classic SES APIs, and the API executes catalog imports and compactions inline. Application email uses the log transport locally because LocalStack Community does not emulate SESv2. All local service ports are loopback-only and use local/dummy credentials; no AWS account or cloud resources are required. See [Local production simulation](docs/LOCAL_PRODUCTION_SIMULATION.md).

### Database Tests

Run `mise run test` (or `mise run ci:verify` for the full local verification suite). `mise run test` ensures local PostgreSQL 16 (`micup-postgres` on `127.0.0.1:5434`) is running via `mise run pg:up` and runs the full Go test suite against `DATABASE_URL` in ~8s. Run `mise run test:postgres` to execute only the `internal/store/postgres` test package.

### Common Commands

```bash
mise install
mise tasks ls                  # List all available tasks
mise run python:install        # Python dependencies in the mise-managed .venv
mise run db:up                 # Local PostgreSQL 16 (alias: mise run pg:up)
mise run local:up              # Full local emulator setup (PostgreSQL 16 + LocalStack)
mise run dev                   # Backend
mise run web:dev               # Frontend
mise run docs:help              # Validate the build-time Help Center and sitemap.xml (no browser)
mise run test:packages         # All Go package tests against local PostgreSQL 16
mise run test:postgres         # PostgreSQL store & backend tests only
mise run test                  # Full backend test suite (~8s against local PostgreSQL 16)
mise run test:all              # Backend + frontend test suites
mise run check                 # Fast pre-commit gate (see docs/CI_CD.md)
mise run check:fitness
mise run openapi:check
mise run secrets:status        # Production SSM secrets: metadata only, never values
```

Use `mise exec -- <command>` when the shell has not loaded repository tool versions/environment.

### Pre-commit Gate

Run `mise install` and `mise exec -- lefthook install` after cloning. The hook runs `mise run check` and `mise run lint:sonar` in parallel. See [CI/CD](docs/CI_CD.md#pre-commit-gate).

### Deploys and Releases

There is no manual deploy step: every merge to `main` is verified, deployed to production, and smoke-tested by the `Main` workflow, which then tags a release when the merged commits bump the version (`feat`, `fix`, `perf`, `security`). See [CI/CD](docs/CI_CD.md#main-verify-build-deploy-release).

### Testing Notes

- **Only contract tests survive in the repository.** Persistent tests verify observable behavior promised to a user (KJ host, singer, or API consumer): Playwright browser vignettes, HTTP/router/API contract tests, and real PostgreSQL persistence/concurrency contract tests.
- **Unit tests can be temporary.** Fine-grained unit tests (mock-DOM component tests, internal helper tests) are useful during TDD or debugging. Name them `*_local_test.go`, `*.local.test.js`, or `*.local.test.jsx` (gitignored), or `rm` them once the work is complete and the user-facing contract checks pass. Do not commit temporary TDD tests that mirror implementation details instead of user promises.
- For bugs, add a focused contract-level regression that shows the old failure through user-visible behavior. Existing passing suites need not be repeated without new edits or unresolved evidence.
- `internal/store/postgres` integration tests skip when `DATABASE_URL` is unset; a passing run with skipped integration tests is not persistence evidence.
- Local PostgreSQL 16 is persistent and loopback-only (`127.0.0.1:5434`, override with `MICUP_PG_PORT`); S3/SES workflows also use LocalStack (`127.0.0.1:4566`). See [local simulation](docs/LOCAL_PRODUCTION_SIMULATION.md).
- If a test stalls, diagnose connectivity and use a bounded `-timeout` on a focused test before launching another full suite. Report blocked checks honestly. Do not use `local:reset` or remove persistent volumes merely to make tests pass.
- The fitness script (`mise run check:fitness`) enforces OpenAPI sync, design tokens, Go formatting, vet, and the checked-in maintainability hotspot baseline (`scripts/hotspot-baseline.json` via `scripts/check-hotspots.py`). Tracked baseline ceilings, untracked files exceeding `default_max_lines` (600), and missing exception metadata (`owner`, `removal_condition`) fail the check; files in the warning band (501–600 lines) emit non-blocking advisory warnings. Do not silently raise baseline limits to make checks pass.

## License

Licensed under the Functional Source License, Version 1.1, Apache 2.0 Future License ([`FSL-1.1-Apache-2.0`](./LICENSE)) — converts to Apache 2.0 two years after each version's release date. See [`LICENSE`](./LICENSE) for full terms.
