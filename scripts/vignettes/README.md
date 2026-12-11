# MicUp.live Playwright Vignette Runner

Runs browser vignettes in isolated contexts (no session collisions) and serves double duty:

1. **Automated Browser Verification** (`storyboard.html` and `findings.json` under `scripts/vignettes/output/`).
2. **Published Help Walkthroughs** (`web/public/docs/help/*.html` and WebP screenshots), featuring a recurring cryptography-style cast (**KJ Trent** at the host booth plus singers **Alice**, **Bob**, **Charlie**, **Dave**, **Eve**, **Frank**, **Grace**, and **Heidi**).

The runner exits nonzero for an aborted vignette or a high/medium finding.
Beat descriptions and screenshots are not themselves assertions. Runs create and
delete temporary shows; favorites runs may add a favorite to the test singer's account.
Use dedicated test accounts and inspect any reported cleanup failure.

## Recurring Cast (`lib/cast.mjs`)
- **Trent (`KJ Trent`)**: Host (`1440×900` desktop) running shows, songbooks, Stage TV, and kiosk
- **Alice**: Authenticated singer (`390×844` @ `2x` mobile) / first-time account holder
- **Bob, Charlie, Dave, Eve, Frank, Grace, Heidi**: Guest and newcomer singers (`390×844` @ `2x` mobile)
- **Stage TV** (`1280×720` desktop, `/stage/event/<id>`) and **Venue Tablet Kiosk** (`/kiosk/<code>`)

## Automated Checks Captured on Every Beat
- Uncaught page errors (`pageerror`) and `console.error`
- Unexpected `4xx`/`5xx` API responses
- Mobile/desktop horizontal overflow (`scrollWidth > innerWidth`)
- Broken images and visible alert/error banners
- Logged-in singer screen-name prefill & polling sync behavior

## Setup
```bash
npm --prefix scripts/vignettes ci
npm --prefix scripts/vignettes test
npm --prefix scripts/vignettes run coverage   # every route and dialog is in the TASKS.md screen matrix
```

The helper regression tests require Chrome/Chromium, as does the runner; set
`CHROME_PATH` if it is not in a detected location.

For a local-only run, start the emulators and app with `mise run local:up` and
`mise run dev:all`, then bootstrap dedicated test accounts with
`node scripts/vignettes/run.mjs --base-url http://localhost:3000 --bootstrap-bots`.
These commands do not reset existing local data.

### Option A: Save auth once via headed browser (recommended for prod / passkeys)
```bash
node scripts/vignettes/run.mjs --base-url https://micup.live --save-auth host
node scripts/vignettes/run.mjs --base-url https://micup.live --save-auth singer-auth
```
Auth files are stored in `scripts/vignettes/.auth/` (gitignored).
The `favorites-and-edge-cases` vignette additionally requires singer credentials
for its second, initially unauthenticated device. It searches the catalog for an
unsaved track without removing existing favorites; if all tracks are saved, it
verifies an existing favorite on Device B without changing account state.

### Option B: Pass credentials via environment variables
```bash
HOST_EMAIL=bot-host@example.com HOST_PASSWORD=... \
SINGER_AUTH_EMAIL=bot-singer@example.com SINGER_AUTH_PASSWORD=... \
node scripts/vignettes/run.mjs --base-url https://micup.live
```

## Running a Vignette
```bash
# Against live prod (headless, cleans up temporary test event automatically)
node scripts/vignettes/run.mjs --base-url https://micup.live

# Watch all browser windows live
node scripts/vignettes/run.mjs --base-url https://micup.live --headed --slow-mo 250

# Against local dev server
node scripts/vignettes/run.mjs --base-url http://localhost:3000

# Fair Priority with the host, Stage TV, and guest singers
node scripts/vignettes/run.mjs --base-url http://localhost:3000 --vignette fair-priority-rotation

# Show policies: pre-call song swap, call-to-stage lock, host Defer, disabling swap
node scripts/vignettes/run.mjs --base-url http://localhost:3000 --vignette show-policies

# Kiosk patron session, Round Robin/admission rules, and host reorder/reconnection
node scripts/vignettes/run.mjs --base-url http://localhost:3000 --vignette kiosk-patron-session
node scripts/vignettes/run.mjs --base-url http://localhost:3000 --vignette round-robin-and-admission
node scripts/vignettes/run.mjs --base-url http://localhost:3000 --vignette host-reorder-and-reconnection

# Songbook catalog CRUD/export and worker-backed additive CSV import
node scripts/vignettes/run.mjs --base-url http://localhost:3000 --vignette songbook-catalog-management
node scripts/vignettes/run.mjs --base-url http://localhost:3000 --vignette songbook-import-management

# Local-only temporary account export and deletion
node scripts/vignettes/run.mjs --base-url http://localhost:3000 --vignette account-privacy

# First visit, sign-up and account screens (registers and deletes a disposable local account)
node scripts/vignettes/run.mjs --base-url http://localhost:3000 --vignette first-visit-and-account

# Doors open: publish a book, start the show, TV/kiosk, guests join two ways
node scripts/vignettes/run.mjs --base-url http://localhost:3000 --vignette doors-open

# Run all 12 vignettes and publish HTML walkthroughs + WebP screenshots to web/public/docs/help/
mise run docs:walkthroughs -- --base-url http://localhost:3000
# Or directly:
node scripts/vignettes/run.mjs --base-url http://localhost:3000 --all --publish-docs
```

The import vignette requires the local import/catalog workers and LocalStack S3.
`scripts/local/localstack-init.sh` configures browser CORS for local app origins;
it is safe to rerun and does not reset bucket contents.
`account-privacy` creates and deletes a fresh account and associated test data;
it blocks direct non-loopback browser requests and rejects non-loopback target
URLs. A local proxy can still forward elsewhere: ensure it targets an isolated
local backend before running.

Outputs land in `scripts/vignettes/output/<timestamp>-<vignette>/` (gitignored):
- `storyboard.html` — side-by-side walkthrough + collapsible test diagnostics
- `findings.json` — structured JSON report for triage
- `shots/*.png` — individual actor screenshots

When `--publish-docs` is passed (and a vignette finishes with zero high/medium findings),
the runner also writes the unified multi-page Help Center to `web/public/docs/help/`:
- `web/public/docs/help/index.html` — Help Center landing hub with sidebar navigation
- `web/public/docs/help/<section>.html` — 10 static Reference Guides (Quick Start, Live Queue, Songbooks, OpenKJ, VirtualDJ, Developer API, etc.)
- `web/public/docs/help/<vignette>.html` — 12 standalone step-by-step Visual Walkthroughs (no QA tables or local URLs)
- `web/public/docs/help/shots/<vignette>/*.webp` — WebP screenshots
- `web/public/sitemap.xml` — site sitemap (`/`, `/why`, and every Help Center page at its canonical URL; `index.html` is `/docs/help/`)

Songbook invitation acceptance and permission changes are documented as a
[manual vignette](COVERAGE.md#manual-vignette-songbook-collaboration); they do
not require a Mailpit installation or automated mail-capture fixture.
