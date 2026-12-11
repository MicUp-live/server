# MicUp.live — Active Tasks & Roadmap

> Historical maintenance logs (M1–M14, Stages A–D, W1–W3, and the 2026-11 pruning pass P0–P6) are complete, deployed to production, and preserved in git history. This file tracks only active priorities, open roadmap items, and explicit non-goals.

## Current State (updated 2026-11-29)

- **Production baseline (`main` / `v1.23.0`):** S3-first immutable catalog architecture (S3/CloudFront catalogs, client-side MiniSearch) with operational state in Amazon Aurora DSQL (PostgreSQL-compatible, 15-table schema in `internal/store/postgres/migrations/`). Production cut over from DynamoDB on 2026-11-26 (see PG1); DynamoDB code, tables, and infra have been retired. Recent releases added kiosk exit PIN controls, private Fair Priority singer weights, account-synced favorites (`GET/PUT /api/v1/auth/favorites`), manual songbook overlays with background compaction, fixed wait estimates, and Discord support links.
- **OpenKJ support:** Upgraded to `pkircher29/OpenKJ` (`src/okjsongbookapi.cpp`) wire protocol and migrated onto `CatalogChanges` + S3 compaction.
- **Verification & fitness:** All Go packages + PostgreSQL integration tests (`mise run test`), frontend tests/build, OpenAPI sync, design token check, OpenTofu validation, and enforced maintainability hotspot ceilings (`scripts/hotspot-baseline.json`) are passing. See [vignette coverage](scripts/vignettes/COVERAGE.md) for multi-actor browser checks.
- **Local Python tooling (2026-11-25):** Mise creates a Python 3.14 `.venv`; `mise run python:install` installs pinned PyYAML. `mise run check:fitness` and `mise run openapi:check` passed locally. These checks do not establish production deployment state.

---

## Active Priorities

- [ ] **BUDGET1 — Roll out the MicUp project budget filter**
  - OpenTofu validation and two mocked plans passed on 2026-12-05. The default plan keeps account-wide coverage, and the opt-in plan selects `Project=MicUp` and retains the $5 limit and both alerts.
  - Full local verification stopped at emulator startup because another PostgreSQL container occupied port 5432. No production plan or apply was run.
  - Follow the [budget rollout in the runbook](RUNBOOK.md#logs-and-cost-budget) to verify tagged billing data, then preview and deploy the filter.

### 0. Code Review Fixes (review of 2026-11-29, main a590c75)

Confirmed findings from a read-only review of the server and the `micup-player` MicUp.live integration (full write-up kept outside the repo). Listed in recommended fix order. Baseline checks on review day: `go vet` clean; `go test ./...` passes (26 store tests skip without `DATABASE_URL`, and all pass against PostgreSQL 17); web 199/199 + build OK; player 112/112 + build OK; `npm audit` 0. `govulncheck` flags GO-2026-6859 (stdlib net/http), and `.mise.toml` pins go 1.26.0.

- [ ] **H1 — Rate limiting keys on the CloudFront edge IP, and join, requests, and the kiosk PIN share one bucket (High)**
  - Problem: `clientIP` uses `RemoteAddr`, which `httpadapter.NewV2` sets to API Gateway `sourceIp`. Behind CloudFront, that's the edge server's IP, not the viewer's. One `"request"` limiter (12/min) covers `GET /join/{code}`, `kiosk/verify-pin`, `POST …/requests`, and `PATCH …/song`. One `"auth"` limiter (10/min) covers all auth routes.
  - Evidence: `internal/app/rate_limit.go:126-142`, `main.go:40`, `internal/app/router.go:149-151,203-209`, `infra/cloudfront.tf:56-80`. The `execute-api` endpoint is not disabled.
  - Impact: a busy bar on one NAT, or a region on one POP, shares 12 actions a minute, so singers get 429s. One client can lock out logins regionally. PIN and join-code brute-force limits are meaningless.
  - Fix: forward `CloudFront-Viewer-Address` and trust it only with a secret origin header. Set `disable_execute_api_endpoint = true`. Split limiters per route: loose for join/queue reads, per event + device for submits, tight per event for the PIN.
  - Verify: CloudWatch `http request` records (`client_ip` field) currently show CloudFront ranges. Add tests that two viewer IPs through the same edge get separate buckets and that a forged header without the origin secret is ignored.

- [ ] **H5 — The write-in toggle can be bypassed, and catalog requests aren't validated (High)**
  - Problem: only `is_write_in=true` is rejected when write-ins are off. `is_write_in:false` with any title/artist and any (or no) `song_id` is accepted, and `song_id` is never checked against the songbook.
  - Evidence: `internal/queue/service_helpers.go:56-85`.
  - Impact: with auto-accept on, anyone with the join code can put arbitrary text on the venue TV and stage screen.
  - Fix: for non-write-ins, resolve `song_id` against the published catalog plus overrides and take title/artist from the server copy. Optionally add a host "hold for review" mode or a profanity filter.
  - Verify: test that a fake or missing `song_id` with write-ins off returns 4xx, and that a valid `song_id` stores the catalog title, not the client's.

- [ ] **H2 — Restarted or recurring shows carry previous nights' history into placement (High)**
  - Problem: restart with `clear_queue` (the default) archives `pending/accepted/up_next` as `completed` with `completed_at = now`. Rows stay in the same event and `current_round` isn't reset. Placement and turn counts read every request in the event.
  - Evidence: `internal/store/postgres/restart.go:166-169`, `internal/queue/domain.go:176-197`, `internal/queue/service_helpers.go:130-142`, `internal/handlers/event.go:219` (default `shouldClear := true`).
  - Reproduced with a temporary test (not committed): a singer with 4 completed songs last week is placed in **Round Robin round 5** with `SingerTurn=5` on her first song tonight. In **Fair Priority**, a newcomer who arrives after her is placed ahead of her.
  - Impact: regulars are penalized every week, and singers who were never called are recorded as having sung.
  - Fix: scope history to a show session (`session_id`/night on `event_requests`, bumped on restart), and filter placement and turn counts to the current session. Archive as `archived`, not `completed`. Reset `current_round` to 1 on restart.
  - Verify: Round Robin, Fair Priority, and FCFS placement tests after restart, with prior-session history present. A returning singer must be treated like a first-of-night singer.

- [ ] **H3 — Stage and on-deck alerts don't fire when the phone sleeps or the tab is in the background (High)**
  - Problem: wake lock is requested (`web/src/hooks/useSingerQueue.js:122` while the queue modal is open, `web/src/pages/singer/publicBookHelpers.js:122` on polls with an active request), but the browser releases it when the tab is hidden and the modal path doesn't re-acquire it on `visibilitychange`. Polling stops while `document.hidden`. There is no Push API, so alerts only fire from in-page polling. (Corrected 2026-11-29: the original review wrongly said wake lock was never called.)
  - Evidence: `web/src/hooks/useSingerQueue.js:122`, `web/src/pages/singer/publicBookHelpers.js:122`, `web/src/hooks/useQueuePolling.js:107`.
  - Impact: the core singer promise ("your phone alerts you when you're on deck") only works with the page open in front of the singer and the screen on.
  - Fix: re-acquire the wake lock on `visibilitychange` whenever the singer has an active request. Add Web Push (VAPID) triggered server-side when a request enters the top 2. Keep a low-rate poll while hidden as a fallback.
  - Verify: frontend test that a wake lock is requested and re-acquired. Manual check on iOS Safari and Android Chrome with the screen locked.

- [ ] **H4 — Revoking a co-host doesn't stop their shows, and the songbook owner can't see or stop them (High)**
  - Problem: `DeleteSongbookGrant` only deletes the grant. Hosting rights are re-checked only on ended → active, so `paused → active`, queue mutations, OpenKJ, and Player access keep working. Event management and `ListEvents` are limited to `ev.OwnerID` (the co-host).
  - Evidence: `internal/store/postgres/songbook_grants.go` (`DeleteSongbookGrant`), `internal/event/access.go:69-100`, `internal/handlers/event.go:52-66`, `internal/songbook/access.go:493-532`.
  - Impact: a removed co-host keeps running shows on, and exposing, the owner's library.
  - Fix: on grant removal or `can_host=false`, end or detach that user's non-ended events on the songbook in the same transaction. Let the songbook owner list and end shows on their book. Re-check `CanHostShows` on resume and queue mutations.
  - Verify: integration test: revoke a co-host with an active show, then the show is ended/blocked and resume, PATCH, and OpenKJ calls fail. The owner can list the show.

- [ ] **M1 — Expiry and retention are never enforced (a leftover from DynamoDB TTL) (Medium)**
  - Problem: `expires_at` is written but nothing deletes expired `events`, `event_requests`, `auth_sessions`, `webauthn_sessions`, `idempotency_records`, or `rate_limits`. `rate_limits` gets a new row per IP per scope per minute. Join codes are globally unique across ended events. Generated codes are 4 letters (331,776 possibilities) with no retry on collision.
  - Evidence: `internal/store/postgres/requests.go:535`, `restart.go:309,335`, `rate_limits.go:28`, `migrations/0001_initial.sql:229`, `internal/event/helpers.go:13-23`, `internal/event/service.go:98-101`, `internal/store/postgres/events.go:184`.
  - Impact: unbounded table growth, the queue retention promise isn't kept, and show creation starts failing at random as events accumulate.
  - Fix: add a scheduled batched sweeper (`DELETE … WHERE expires_at < now()`, sized for DSQL limits). Make join codes unique only among non-ended events, or free them on end. Retry generated codes and use 5-6 characters.
  - Verify: sweeper test (expired rows removed, live rows kept). Test that a forced join-code collision retries and succeeds.

- [ ] **M2 — Host dashboard mutations don't use optimistic locking (Medium)**
  - Problem: host PATCH and reorder calls omit `expected_queue_version`, so the server takes the unfenced path. Reorder posts the client's full, possibly stale, order and ranks are reassigned by index. Requests missing from the list keep old ranks that can collide.
  - Evidence: `web/src/pages/kj/hooks/useHostQueueMutations.js:52,72,93,161,190`, `internal/store/postgres/requests.go:323-327`, `internal/store/postgres/idempotency.go:84`.
  - Impact: co-host, Player, OpenKJ, or a double-click can silently undo each other or misorder the stage.
  - Fix: send `expected_queue_version` from the last poll plus an `Idempotency-Key`. On 409, refetch and reapply.
  - Verify: frontend tests that the version and key are sent and 409 is handled. A server test that a stale reorder returns 409.

- [ ] **M3 — Account-security gaps (Medium)**
  - Problem: `PATCH /auth/me` changes email and password with no current-password check and doesn't rotate `auth_epoch`, so other sessions and 30-day refresh tokens survive. Developer keys and passkeys survive a password reset. Email is claimable without verification (password or passkey registration), which allows pre-account hijacking.
  - Evidence: `internal/handlers/auth.go:190-280`, `internal/store/postgres/auth.go:151-155`, `internal/handlers/passkey.go:160-185`.
  - Impact: a stolen session can lock out the owner, and an attacker's passkey on a pre-registered email persists after the real owner's reset.
  - Fix: require re-auth (password or passkey) for email and password changes and bump `auth_epoch`. On reset, offer to revoke passkeys and PATs. Require email verification before host features, or wipe credentials when a reset proves ownership of an unverified account.
  - Verify: tests that a password change invalidates other refresh tokens, that a change without re-auth returns 401/403, and that an unverified account's foreign passkey is removed on reset.

- [ ] **M4 — Singer identity is just a free-text name (Medium)**
  - Problem: the max-active limit, cooldown, Fair Priority, and turn counts key on `lower(trim(name))`. "Bob." bypasses every limit and earns newcomer credit, and typing someone else's name hijacks their history. Singers can `DELETE` their own completed request with the cancel token, which resets their history.
  - Evidence: `internal/queue/service_helpers.go:112-142`, `internal/store/postgres/requests.go:158-178`, `internal/handlers/queue.go:405-422` (no status check).
  - Impact: fairness and spam limits are easy to game.
  - Fix: issue an anonymous per-device singer ID (signed token) and key limits and fairness on it, keeping the name for display. Block singer deletes once a request is `up_next` or `completed`.
  - Verify: tests that a name variation from the same device still hits the limit and that a singer DELETE of a completed request returns 409/403.

- [ ] **M5 — OpenKJ `clearRequests` marks unperformed requests as completed (Medium)**
  - Problem: loops `UpdateEventRequest(status=completed)` over pending/accepted/up_next, one at a time, with no transaction or version.
  - Evidence: `internal/handlers/openkj.go:533-545`.
  - Impact: the same history pollution as H2, and a partial failure leaves half the queue cleared.
  - Fix: mark them `cancelled`/`archived` in a single transaction.
  - Verify: OpenKJ adapter test: after `clearRequests`, no new `completed` rows and an all-or-nothing outcome.

- [ ] **M6 — Import manifest size is unbounded (Medium)**
  - Problem: `CreateImportUpload` presigns any client-declared `size` (up to 5 GB on S3). The workers `io.ReadAll` the manifest on a 1 GB Lambda.
  - Evidence: `internal/handlers/songbook.go:450-458`, `internal/importjob/s3.go:24`, `cmd/import-worker/main.go:177`, `cmd/catalog-worker/main.go:259`.
  - Impact: OOM and a poison SQS message retried until max receives, plus S3 and Lambda cost.
  - Fix: cap `size` (for example 50 MB), read with `io.LimitReader`, and fail the job cleanly when oversize.
  - Verify: handler test that an oversize request returns 400, and a worker test that an oversize manifest marks the job failed without retries.

- [ ] **M7 — Player ↔ MicUp.live integration gaps (Medium, mostly in `micup-player`)**
  - Problem:
    - Offline "Keep local order" is never sent to the server, so the singer queue and alerts diverge from playback.
    - Offline completions are stamped at sync time.
    - The connect dialog invites a "host session token", but access tokens last 15 min, and the Player stops on 401.
    - PATs are account-wide, and a key with no scopes defaults to all scopes, including `catalogs:write`.
  - Evidence: player `src/state/use-micup-show.js:84-88,121-136`, `src/components/MicUpEventDialog.jsx:160`. Server `internal/handlers/auth.go:25`, `internal/handlers/developer.go:296-298`.
  - Impact: a mismatched queue, a scrambled Fair Priority order after an outage, and mid-show disconnects.
  - Fix: sync reorders (with version). Accept an optional, clamped `performed_at` on completion. Recommend PATs scoped to `requests:read/write`, or add per-event Player tokens. Show a clear "token expired" state.
  - Verify: player tests for reorder sync and `performed_at`. Server tests that a PAT created without scopes isn't granted `catalogs:write`, and that `performed_at` is clamped.

- [ ] **M8 — Docs that agents treat as sources of truth are stale (Medium)**
  - Problem: `docs/CONTRACTS.md` cited deleted `internal/store/dynamo/*` tests, and several docs described DynamoDB-era behavior. `cmd/import-worker/main.go:142` still has a stale DynamoDB comment (code, not yet fixed).
  - Progress (2026-11-29, uncommitted): doc sweep done across 11 files (Current State, CONTRACTS evidence links with remaining evidence gaps noted, ARCHITECTURE, README, RUNBOOK, CI_CD, CONCEPTS, vignette docs). Remaining: the import-worker comment.
  - Impact: coding agents following AGENTS.md reason from wrong facts.
  - Fix: run a doc sweep to bring TASKS Current State, CONTRACTS evidence links, ARCHITECTURE, and README in line with the Postgres/DSQL code.
  - Verify: `rg -i dynamo docs ARCHITECTURE.md README.md TASKS.md cmd internal` returns only intentional historical mentions.

- [ ] **L1 — Low-severity hardening (grouped) (Low)**
  - Developer keys: keys with no `ScopeVersion` or no scopes pass every scope check, even in enforce mode (`internal/handlers/developer.go:232-235`). The app default is `report` if the env var is unset (`internal/config/config.go:119`). Unknown scope strings are accepted.
  - Kiosk PIN: 4 digits, stored in plaintext (`HashKioskPIN` is unused), and only protected by the broken limiter from H1.
  - `tip_url`/`avatar_url` aren't validated (`internal/event/helpers.go:47`, `internal/handlers/auth.go:231`). `avatar_url` goes into `<img src>`. Require https.
  - `imports/*` S3 objects are readable via CloudFront's default behavior. The bucket policy denies only `private/*` (`infra/s3.tf`). Move them under `private/` or deny the prefix.
  - Token secrets: there's a hardcoded fallback cancel-token secret (`internal/handlers/queue.go:32`). One `AUTH_SECRET` signs sessions, cancel/edit, and verification tokens (key reuse). The secret is in plaintext in Lambda env and OpenTofu state. Progress (2026-12-11): v1.33.0 reads it from SSM `/micup/production/auth-secret` (seeded, `source=ssm`). Phase 2A (`chore/remove-legacy-auth-secret`) removes the Lambda env var, the fallback, and `random_password.auth_secret` from state (`removed`, `destroy = false`). Remaining: apply the hardened plan role in `aws-accounts`, add the PR `tofu plan` (Phase 2B), rotate once because old state versions hold the old value (RUNBOOK "SSM cutover"). Hardcoded fallback and key reuse still open.
  - Enumeration: login timing and register 409 reveal which emails have accounts.
  - Bad-random fallbacks: `"KARA"` and `"1234"` (`internal/event/helpers.go:17,30`) should fail closed instead.
  - Toolchain: bump the go 1.26.0 pin in `.mise.toml` to the latest 1.26.x (govulncheck GO-2026-6859).
  - Verify: each fix has a focused unit test. Re-run `govulncheck ./...`.

- [ ] **INV1 — Needs investigation (suspected, not confirmed)**
  - Fair Priority rank-gap fallback (`internal/queue/domain.go:282-306`): when adjacent ranks are millisecond values 1 apart, the new request keeps `prevRank+1` while the others are re-ranked to 1…N, so it may land at the tail. Re-rank the new request in the same pass.
  - Position-based import IDs (`cmd/catalog-worker/main.go:286-288`): songs without an ID get `hash(fingerprint, index)`. Reordering the library could shift IDs and break the Player's song→file mapping (`trackKey` uses `micupSongId`). Check against real manifests.
  - DSQL per-transaction row/size limits: check bulk delete, restart, and import paths (for example `internal/store/postgres/events.go:540`) at large catalogs and long shows.
  - `internal/queue/service.go:150`: `req.EventID != "" &&` would let an empty-event request through. It looks unreachable because `event_id` is `NOT NULL`, but confirm and tighten.
  - Passkey `RegisterVerify` doesn't re-check `auth_epoch` at verify time (5-minute window after logout-all).

### 1. Hosting, Queue & Songbook Capabilities

- [x] **HP1 — Configurable show policies (Tier 1: pre-call song replacement & absent singer deferral)**
  - Scoped on 2026-11-26 in [CONCEPTS.md](docs/CONCEPTS.md#accepted-configurable-hosting-policies) and [CONTRACTS.md](docs/CONTRACTS.md) (C11).
  - Scope: pre-call singer song replacement (`allow_song_replacement` toggle defaulting `true` on new shows, domain-separated `edit_token`, locked once called/`up_next`, host can always edit) and one-click host absent-singer deferral (bumps down 3 active spots, returns `up_next` to `accepted` without incrementing completed history, idempotent via `Idempotency-Key`). `paused` vs `ended` intake separation is already live.
  - **Won't Do (2026-11-26):** Empty singer queue retention (redundant under Fair Priority), strict stage-override locking, and separate participant identity / duet turn accounting.
  - **Completed locally, 2026-11-26:** Implemented DSQL-compatible migration (`0002_show_policies.sql`), domain-separated `GenerateEditToken`/`ValidateEditToken`, `ReplaceRequestSongAtomic` (`FOR UPDATE` fenced), `PlanDeferRequest`/`DeferEventRequest` (version-fenced bounded retry + `Idempotency-Key` replay), HTTP routes (`PATCH /api/v1/events/{id}/requests/{requestID}/song`, `POST /api/v1/events/{id}/requests/{requestID}/defer`), OpenAPI/API Gateway route sync, and host/singer UI (`ShowPolicyToggles`, `RequestCard`, `SingerActiveRequests`, `ReplaceSongModal`).
  - **Verification:** `mise run test` (all Go packages + PostgreSQL 16 integration tests including `TestEditAndCancelTokensAreDomainSeparated`, `TestPlanDeferRequest_*`, `TestPostgresReplaceRequestSongAtomic_PreservesPositionAndFencesCallToStage`, `TestRouterShowPolicies_SongReplacementAndAbsentDeferral`), `mise run check:fitness`, `npm --prefix web test` (199/199 including `useSingerQueuePolicies.test.js`), `npm --prefix web run build`, `npm --prefix scripts/vignettes test` (12/12), Playwright vignette `show-policies` (`output/2026-11-27T01-24-44-show-policies`, 4 beats, 0 findings on local PostgreSQL 16), and `git diff --check` all passed. Zero-context read-only diff review completed with all High/Medium findings resolved. No production deployment performed yet. (Wave 1 cleanup later retired the temporary unit tests `internal/queue/policies_test.go` and `web/src/components/singerQueue/hooks/useSingerQueuePolicies.test.js`, leaving `TestRouterShowPolicies_SongReplacementAndAbsentDeferral`, `TestPostgresReplaceRequestSongAtomic_PreservesPositionAndFencesCallToStage`, and the `show-policies` vignette as surviving contract evidence.)

- [ ] **Host Queue Version Resolution & Playback Stamping**
  - In `LiveQueue.jsx`, display singer-selected versions (`SC8101-02 • Singer Selected`) or an inline version dropdown for host's choice.
  - Stamp `played_disc` and `played_brand` onto `SongRequest` upon completion for deterministic performance history.

- [ ] **Track Quality Intelligence & "Bad Track Radar"**
  - Optional post-performance track quality ratings attributed to the stamped manufacturer/disc, surfacing warnings to KJs in the queue.

- [ ] **Songbook Catalog Comparison**
  - Let hosts compare their songbook with one or more selected catalogs and see which songs are missing, with the source catalogs shown for each result.
  - Distinguish missing songs from missing versions of songs already in the songbook.
  - Possible extension: a **Browse Catalogs** view for exploring and searching catalogs without starting a comparison.

- [ ] **Reference catalog compilation runtime**
  - Reference compilation currently runs from a scheduled GitHub Actions workflow. Some sources are not reachable from hosted runners, so those sources are compiled locally or left out until a runtime is chosen.
  - Evaluate moving compilation and publication to an AWS scheduled job (Lambda or Fargate): `pdftotext` packaging, runtime and memory limits, IAM, S3/CloudFront publication, failure recovery, concurrency, and cost against the $5/month budget. Verify source access from the proposed runtime before adding any source that needs it.
  - Preserve existing source freshness and shrinkage guardrails, and test that a failing source cannot block publication of the other catalogs.

### 2. Staging, Vignette Coverage & Edge Hardening

- [ ] **Vignette Boundary and Recovery Follow-up (VB1)**
  - Browser vignettes should cover cross-boundary journeys: replacement-import confirmation and resulting catalog, and recovery after interruption, plus isolated account export/deletion and show restart. Existing reconnect coverage is one recovery case, not exhaustive. Invitation acceptance and changed permissions are a [manual vignette](scripts/vignettes/COVERAGE.md#manual-vignette-songbook-collaboration), not an automation or mail-capture task.
  - Keep concurrency, transaction conflicts, migrations, and publication fencing primarily in deterministic backend/PostgreSQL tests; browser journeys may illustrate outcomes but do not prove these guarantees. Tier 1 show policies have the `show-policies` vignette; add catalog-comparison vignettes only when that feature exists.
  - Use temporary, dedicated accounts and resources; never reset local data or use production. Record local report paths and unresolved gaps in [COVERAGE.md](scripts/vignettes/COVERAGE.md).
  - Working invariant: a replacement import changes the catalog only after confirmed worker publication; callers are the importer UI and managed/public catalog readers. A canceled warning must not dispatch; failure must remain visible and not appear as success. Browser assertions cover cancel/confirm and resulting catalog; concurrency and retry fencing remain backend evidence.
  - **Local progress, 2026-11-25:** `songbook-import-management` now asserts cancel without dispatch and confirmed replacement (5 beats, one expected informational no-prior-job finding); `host-reorder-and-reconnection` asserts end/restart without clearing (4 beats, zero findings); `account-privacy` creates a disposable host, exports its book and show, deletes the account and checks login/show denial (3 beats, zero findings). Report paths and evidence boundaries are in [COVERAGE.md](scripts/vignettes/COVERAGE.md). The collaboration vignette is documented for manual execution and has not been run. Changed files: `scripts/vignettes/run.mjs`, `lib/runner.mjs`, `test/runner.test.mjs`, `vignettes/account-privacy.mjs`, `vignettes/host-reorder-and-reconnection.mjs`, `vignettes/songbook-import-management.mjs`, `README.md`, and `COVERAGE.md`. Next: cover interruption recovery beyond a clean restart.
  - **Checks:** `npm --prefix scripts/vignettes test` passed 12 checks, including nonlocal-request blocking, deletion recovery-token cleanup and report redaction; the three updated scenarios passed against local services. `git diff --check` passed. No production observations or local-data reset.

- [ ] **Standing `dev.micup.live` AWS Environment (Local-Only Deploy)**
  - Parameterize `infra/` so `environment = "dev"` deploys an isolated serverless stack at `dev.micup.live` (separate state key, prod singletons gated, `production` plan = no-op) with a local `mise` deploy task.

- [x] **Expand Playwright Vignette Coverage** ([COVERAGE.md](scripts/vignettes/COVERAGE.md))
  - `fair-priority-rotation` passed locally on 2026-11-24 with five beats and zero findings. It checks least-recently-sung placement, submission order for equally ranked newcomers, the three protected positions, positive host-only weights, auto-accept, and synchronized host, stage, and singer views. `mise exec -- go test -count=1 ./internal/queue -run FairPriority` also passed.
  - **Completed locally, 2026-11-25:** Re-ran `queue-lifecycle` (10 beats), `favorites-and-edge-cases` (8), and `fair-priority-rotation` (5), each with zero findings. Added and passed `kiosk-patron-session` (3 beats, zero findings), `round-robin-and-admission` (3 beats, two informational expected rejections; zero high/medium findings), and `host-reorder-and-reconnection` (2 beats, zero findings). Report paths and per-run finding counts are recorded in [COVERAGE.md](scripts/vignettes/COVERAGE.md). All targets were `http://localhost:3000`; verification used local emulators and authorized `mise run local:workers`, with no production resources or local data reset.
  - **Songbook management follow-up, completed locally, 2026-11-25:** Added `songbook-catalog-management` (5 beats, zero findings) for owner book details/visibility, track add/edit/delete, CSV export, and pending invitation create/cancel; added `songbook-import-management` (3 beats, zero high/medium findings) for CSV audit and additive worker-backed import preserving existing tracks. Reports are recorded in [COVERAGE.md](scripts/vignettes/COVERAGE.md). LocalStack S3 browser CORS is now provisioned idempotently for loopback origins to exercise presigned imports; only local settings were touched. At that point invitation acceptance/grant enforcement and replacement/pruning were uncovered; see VB1 for subsequent progress.
  - `npm --prefix scripts/vignettes test` passes eight helper/runner checks. The favorites fixture now searches across the catalog for an unsaved track and never toggles a previously saved track; cleanup navigates live views without losing host auth, and expected admission errors are informational rather than run failures. C02 concurrency/atomicity and broader C09 polling races remain backend or future browser evidence.

- [ ] **Bot Submission Heuristics**
  - Add subtle client-side challenge/honeypot fields to public song request submissions to curb automated spam without degrading singer UX.

- [ ] **P2 — Cross-Repository Contract Fixtures (`micup-hoster`)**
  - Server-side canonical JSON fixtures in [testdata/contracts/](testdata/contracts/README.md) and router/PostgreSQL contract tests (`internal/app/contract_fixtures_test.go`) are complete and passing.
  - Remaining external work: consume `testdata/contracts/*.json` in Rust `micup-client` (`micup-hoster` repository) and verify its cargo test suite.

- [ ] **External: `micup-store` (`micup-hoster`) & YouTube Player Handoff (`micup-player`)**
  - External repository work tracked for cross-client coordination; not a blocker on server maintenance.

- [x] **Player production API origin**
  - On 2026-11-26 UTC, production queue GET and PATCH preflights returned `204` for `https://player.micup.live` with the expected CORS headers. The shared GitHub Pages origin returned `403`. The API Lambda deployment changed only `CORS_ALLOW_ORIGIN`.

### 3. Persistence Migration (PostgreSQL / Aurora DSQL)

- [x] **PG1 — Migrate operational persistence from DynamoDB to Aurora DSQL-compatible PostgreSQL**
  - **Intent & scope:** Keep immutable S3/CloudFront song catalogs and client-side MiniSearch unchanged; replace only the operational state layer behind [internal/store/store.go](internal/store/store.go). Develop and test locally against **PostgreSQL 16** (Docker) with a schema and transaction model compatible with **Amazon Aurora DSQL** (`us-east-2`, \$0 idle compute, IAM auth, no VPC).
  - **Cutover priority:** Prioritize 1:1 behavioral parity first (retain `rate_limits` and `JSONB` favorites on `users` for a smooth cutover). Future KJ and Karaoke Producer metrics can query `event_requests` directly in SQL and normalize favorites later if needed.
  - **Completed, 2026-11-26:**
    - Implemented 15-table DSQL-safe schema (`internal/store/postgres/migrations/0001_initial.sql`), full `internal/store/postgres` (`pgx/v5`, `SQLSTATE 40001` OCC retries, `FOR UPDATE` fencing, IAM token auth via `aws-sdk-go-v2/feature/dsql/auth`), `cmd/pg-migrate`, and `infra/dsql.tf`.
    - Verified locally with 16 PostgreSQL integration tests (including 110-request atomic reorder/rotation), `internal/app` contract/cross-adapter router tests on isolated Postgres schemas, and all 9 Playwright vignettes (`STORE_BACKEND=postgres`).
    - Provisioned live Aurora DSQL (`wruimmfjrsxf6eq2g4cxgeyp44.dsql.us-east-2.on.aws`) via GitHub Actions (`Deploy production` run 45866337299), migrated and verified all 72 production operational rows (zero delta on post-cutover re-scan), cut over all 6 production Lambdas (`Deploy production` run 45868527773), and verified 7/8 prod-safe Playwright vignettes on live `https://micup.live` (noting one pre-existing fast-compaction UI race in `songbook-catalog-management` unrelated to DSQL).
    - Retired `internal/store/dynamo`, `cmd/dynamo-to-pg`, `infra/dynamodb.tf`, `scripts/test-dynamo-shard.sh`, DynamoDB SDK dependencies, and DynamoDB IAM/env/compose/mise scaffolding (using a `moved` block to preserve `aws_dsql_cluster.main` in OpenTofu state without replacement).
  - **Migration tracking, 2026-12-11 (local, pending merge):** `EnsureSchema`/`cmd/pg-migrate` now record each embedded migration's SHA-256 in `schema_migrations`, skip recorded files, and fail fast on a modified applied file (`pg-migrate -status` inspects read-only). First production run replays the idempotent `0001`/`0002` once and records them. Evidence: `internal/store/postgres/migrations_test.go` (fresh, rerun, mismatch, new-file, failed-file, legacy-bootstrap, status). Not verified against live DSQL: `CREATE INDEX ASYNC` jobs are not awaited before a migration is recorded, so a future migration that adds an index could be recorded before its build finishes.
  - **Structured logging, 2026-12-11 (local, pending review):** every Lambda and CLI now logs through `log/slog` via `internal/logging` (JSON in Lambda, text locally; `LOG_LEVEL`, `LOG_FORMAT`), with request-scoped `request_id`/`method`/`path`, `category` and ID attributes, and no raw email addresses in logs. Evidence: `internal/logging/logging_test.go`, `internal/app/logging_middleware_test.go`, `internal/app/auth_logging_test.go`. Not verified live: CloudWatch Logs Insights field discovery on the deployed JSON output. `writeAuthError`/`DeveloperHandler.fail` still log through `slog.Default()` without `request_id` (follow-up: pass the request).
  - **Follow-up (non-blocking):** Investigate the pre-existing `catalog-worker` fast-compaction UI race in `songbook-catalog-management` (`GET /managed-manifest` returning `v1` right before `catalog-worker` publishes `v2` and clears `catalog_changes` ahead of `GET /catalog-overrides`).

### 4. Pro & White-Glove Feature Roadmap

Maintained privately and not tracked in this repository (local `.private/PRO_ROADMAP.md`, gitignored).

---

## Explicit Architectural Non-Goals

- **No outbound webhooks for live queue synchronization:** Venue hosters run behind NAT/firewalls; monotonic conditional polling (`?since=v` returning `204 No Content`) is resilient and <\$0.01/show.
- **No always-on provisioned SQL instances for idle workloads:** Operational relational persistence targets scale-to-zero / consumption-priced AWS-native serverless SQL (Aurora DSQL, see PG1) rather than 24/7 provisioned RDS compute.
- **No OpenSearch:** Client-side Web Worker search (`search.json.gz` + MiniSearch) handles 50,000+ songs off the main thread at \$0 server cost.
- **No serving full catalogs from Lambda:** Large catalogs remain immutable, versioned S3 assets delivered via CloudFront.
- **No AWS WAF at current scale:** Rate limits and validation remain in application code for cost efficiency.

## Vignette screen coverage

Vignettes are walk-throughs of user stories; together they should cover every screen we maintain. The matrix covers 21 routes (including two legacy links) and 25 dialog, sheet, and picker components. The coverage command reports the current breakdown of screen states.

### Screen inventory and vignette matrix

Every screen, route and dialog the web app maintains, mapped to the vignette
beats that walk through it. A beat is written `vignette#beat-slug` (the slug in
`runner.snap`). Run `npm --prefix scripts/vignettes run coverage` (also part of
its `npm test`) to check that every route in `web/src/app.jsx` and every
`…Modal`/`…Splash`/`…Picker` component is listed here and that every cited beat
exists. Add a row when you add a screen.

Status: **Shot** = a beat screenshot shows this screen or state. **Walked** = a
beat drives it and its screenshot shows the result. **Partial** = some states
are shot, the rest are noted. **Manual** = needs a mailed token or other
fixture the vignettes deliberately do not build. **Alias** = another URL for a
screen covered elsewhere.

<!-- screen-matrix:start -->
| Screen / state | Route or component | Beats | Status |
|---|---|---|---|
| **Public and docs** | | | |
| Landing: show-code entry (phone and desktop) | `/` `Home` | `first-visit-and-account#landing`, `doors-open#browse-by-artist` | Shot |
| Why MicUp | `/why` `WhyMicUp` | `first-visit-and-account#why-and-docs` | Shot |
| Docs: home (Quick Start) and a deep-linked section | `/docs` `/docs/:section` `Docs` | `first-visit-and-account#why-and-docs`, `first-visit-and-account#docs-home-and-not-found` | Shot |
| Page not found | `NotFound` (default route) | `first-visit-and-account#docs-home-and-not-found` | Shot |
| **Sign-in and account recovery** | | | |
| Sign in (with return path) | `/login` `Login` | `first-visit-and-account#signed-out-host-redirect` | Shot |
| Create account | `/login` (register mode) | `first-visit-and-account#register-form` | Shot |
| Forgot password: link sent | `/login` (forgot mode) | `first-visit-and-account#forgot-password-sent` | Shot |
| Reset password: bad or expired token | `/reset-password` `ResetPassword` | `first-visit-and-account#reset-password-bad-link` | Shot |
| Reset password: success | `/reset-password` `ResetPassword` | | Manual: used a local mailed link and signed in with the replacement password |
| Verify email: prompt and bad link | `/verify-email` `VerifyEmail` | `first-visit-and-account#verify-email-prompt`, `first-visit-and-account#verify-email-bad-link` | Shot |
| Verify email: success | `/verify-email` `VerifyEmail` | | Manual: used a local mailed link and reached the verified screen |
| Host gate: signed out, host mode off | `KjAuthGate` | `first-visit-and-account#signed-out-host-redirect`, `first-visit-and-account#host-mode-gate` | Shot |
| Songbook invitation: dead link | `/invitations/accept` `AcceptInvitation` | `songbook-catalog-management#dead-invitation-link` | Shot |
| Songbook invitation: preview and acceptance | `/invitations/accept` `AcceptInvitation` | | Manual: [collaboration vignette](scripts/vignettes/COVERAGE.md#manual-vignette-songbook-collaboration) |
| **Account** | | | |
| Account menu | `HeaderMenu` | `first-visit-and-account#profile-menu` | Shot |
| Edit profile and data export | `EditProfileModal` | `first-visit-and-account#edit-profile`, `account-privacy#account-data-exported` | Shot |
| Delete account | `DeleteAccountModal` | `account-privacy#account-deletion-confirmation`, `account-privacy#account-deleted` | Shot |
| Passkeys: empty and registered | `PasskeyModal` | `first-visit-and-account#passkeys`, `first-visit-and-account#passkey-registered` | Shot |
| Developer API keys | `DeveloperKeysModal` | `first-visit-and-account#developer-keys` | Shot |
| **Singer** | | | |
| Show songbook by join code | `/e/:code` | `queue-lifecycle#singers-joined`, `doors-open#browse-by-artist` | Shot |
| Show songbook by event id | `/event/:eventId` | `show-policies#pre-call-song-swap`, `fair-priority-rotation#newcomer-placement` | Shot |
| Public songbook, no live show | `/book/:id` `PublicBook` | `songbook-catalog-management#public-book-browsed`, `doors-open#join-from-songbook` | Shot |
| Join tonight's show from a book | `JoinShowModal` | `doors-open#join-from-songbook` | Shot |
| Songs tab and search | `CatalogSongsView` | `queue-lifecycle#singers-joined`, `songbook-catalog-management#public-book-browsed` | Shot |
| By Artist tab | `CatalogArtistsView` | `doors-open#browse-by-artist` | Shot |
| Favorites tab inside a show | `CatalogFavoritesView` | `favorites-and-edge-cases#singer-device-a-favorites`, `favorites-and-edge-cases#device-b-cross-device-sync` | Shot |
| Request sheet (name, key, notes) | `SongRequestModal` | `favorites-and-edge-cases#request-sheet-open` | Shot |
| Pick a song version | `SongVersionPicker` | `doors-open#pick-a-version` | Shot |
| Write-in request | `WriteInSongFields` | `favorites-and-edge-cases#custom-write-in-submitted` | Shot |
| Queue drawer: pending, declined, on deck, on stage | `SingerQueueModal` | `queue-lifecycle#requests-in-staging`, `queue-lifecycle#after-triage`, `queue-lifecycle#called-to-stage`, `favorites-and-edge-cases#singer-self-cancellation` | Shot |
| Swap my song before I'm called | `ReplaceSongModal` | `show-policies#swap-song-sheet`, `show-policies#pre-call-song-swap`, `show-policies#called-to-stage-locks-swap` | Shot |
| Change screen name | `EditScreenNameModal` | `doors-open#change-screen-name` | Shot |
| Announcement banner | `ShowStatusBanner` | `queue-lifecycle#announcement-live` | Shot |
| Show paused and ended (singer) | `ShowStatusBanner` | `queue-lifecycle#show-paused`, `queue-lifecycle#show-ended`, `host-reorder-and-reconnection#show-ended-for-singer` | Shot |
| Request rejected: active limit, cooldown | `SongRequestModal` | `round-robin-and-admission#active-request-limit`, `round-robin-and-admission#submission-cooldown` | Walked |
| Favorites page: empty and saved songs | `/favorites` `Favorites` | `first-visit-and-account#favorites-empty`, `favorites-and-edge-cases#favorites-page` | Shot |
| **Host: songbooks** | | | |
| Songbooks library: empty | `/kj/songbooks` `Songbooks` | `first-visit-and-account#songbooks-empty` | Shot |
| Songbooks library: create, rename, slug, publish, make private | `SongbookCard` | `songbook-catalog-management#songbook-created`, `songbook-catalog-management#songbook-details-updated`, `songbook-catalog-management#songbook-privacy-managed`, `doors-open#book-published` | Shot |
| Share link and printable QR | `SongbookQRModal` | `songbook-catalog-management#songbook-share-qr` | Shot |
| Manage Songs: add, edit, delete, export | `SongManagerView` | `songbook-catalog-management#songbook-catalog-managed`, `doors-open#book-published` | Shot |
| Edit a song | `EditSongModal` | `songbook-catalog-management#edit-song-dialog` | Shot |
| Assistant import: source, audit, replace warning | `AssistantImport` `ImportSourcePicker` | `songbook-import-management#import-preview-reviewed`, `songbook-import-management#additive-import-selected`, `songbook-import-management#replacement-import-cancelled`, `songbook-import-management#replacement-import-completed` | Shot |
| Collaborators and invitations | `ManageAccessModal` | `songbook-catalog-management#songbook-collaborator-invited` | Partial: accepting and changing permissions is [manual](scripts/vignettes/COVERAGE.md#manual-vignette-songbook-collaboration) |
| Delete a songbook | `SongbookCard` (browser confirm) | `songbook-catalog-management#songbook-deleted` | Walked |
| Delete a songbook a collaborator hosted shows with | `DeleteSongbookModal` | | Manual: saw the linked-show warning and cancelled while the collaborator show was live |
| **Host: live show** | | | |
| Start a show from a songbook (`?id=` handoff) | `/kj/queue` `LiveQueue` | `doors-open#show-setup`, `doors-open#room-ready` | Shot |
| Live queue with no requests yet | `/kj/queue` | `doors-open#room-ready` | Shot |
| New show setup and policies | `CreateShowModal` | `doors-open#show-setup`, `queue-lifecycle#show-created`, `favorites-and-edge-cases#show-created-with-write-ins` | Shot |
| Staging inbox | `RequestList` | `queue-lifecycle#requests-in-staging`, `favorites-and-edge-cases#host-sees-write-in` | Shot |
| Active queue: call, done, reorder, defer | `RequestCard` | `queue-lifecycle#called-to-stage`, `queue-lifecycle#rotation-advanced`, `host-reorder-and-reconnection#host-reorders-around-stage-lock`, `show-policies#absent-singer-deferred` | Shot |
| Queue order by policy (fair priority, rounds) | `RequestList` | `fair-priority-rotation#least-recently-sung`, `fair-priority-rotation#newcomer-tie`, `round-robin-and-admission#round-two-reserve` | Shot |
| History tab | `RequestList` | `queue-lifecycle#host-history`, `favorites-and-edge-cases#host-verified-cancellation` | Shot |
| Decline with a reason | `DeclineRequestModal` | `queue-lifecycle#decline-reason`, `queue-lifecycle#after-triage` | Shot |
| Edit a request | `EditRequestModal` | `doors-open#host-edits-request`, `doors-open#edited-request-everywhere` | Shot |
| Shout-out announcement | `AnnouncementModal` | `queue-lifecycle#announcement-drafted`, `queue-lifecycle#announcement-live` | Shot |
| Show settings: details, policies, pause, end | `ShowSettingsModal` `ShowDetailsSection` `ShowPolicyToggles` | `show-policies#show-settings`, `show-policies#song-replacement-disabled`, `show-policies#show-details-updated`, `queue-lifecycle#show-paused`, `queue-lifecycle#show-ended` | Shot |
| End show confirmation | `ShowSettingsModal` | `queue-lifecycle#end-show-confirmation` | Shot |
| Restart an ended show | `RestartShowModal` | `host-reorder-and-reconnection#restart-show-dialog`, `host-reorder-and-reconnection#show-restarted-with-queue` | Shot |
| Private singer weights | `SingerWeightsModal` | `fair-priority-rotation#weights-dialog`, `fair-priority-rotation#private-weight-placement` | Shot |
| Legacy queue deep links | `/kj/queue/:id` `/kj/queue/event/:id` | `host-reorder-and-reconnection#legacy-queue-links` | Shot |
| **Stage TV** | | | |
| Stage by event id: empty, now singing, on deck | `/stage/:id` `Stage` | `doors-open#room-ready`, `doors-open#edited-request-everywhere` | Shot |
| Stage by event route: queue, announcement, ended | `/stage/event/:id` | `queue-lifecycle#singers-joined`, `queue-lifecycle#called-to-stage`, `queue-lifecycle#announcement-live`, `queue-lifecycle#show-ended` | Shot |
| Big join QR | `QRCodeDisplay` | `doors-open#stage-big-qr` | Shot |
| **Venue kiosk** | | | |
| Kiosk by join code: search | `/kiosk/:code` `Kiosk` | `kiosk-patron-session#kiosk-request-sheet`, `kiosk-patron-session#idle-session-reset` | Shot |
| Kiosk by event id | `/kiosk/event/:id` | `doors-open#room-ready` | Shot |
| Kiosk request | `KioskRequestModal` | `kiosk-patron-session#kiosk-request-sheet` | Shot |
| Kiosk success | `KioskSuccessSplash` | `kiosk-patron-session#patron-request-success` | Shot |
| Exit kiosk with the host PIN | `KioskExitModal` | `kiosk-patron-session#kiosk-exit-pin`, `kiosk-patron-session#pin-unlocked` | Shot |
<!-- screen-matrix:end -->

Deprecated screens skipped: none. The only unused UI module is
`EmotionSymbols.jsx` (decorative icons, not a screen). The two legacy
`/kj/queue/…` routes are live aliases, listed above.

### Screen gap status

- [x] **Verify email success** (`/verify-email?token=…`). Used the local development email for a disposable account and reached the success screen.
- [x] **Reset password success** (`/reset-password?token=…`). Used the local development email, reached the success screen, and signed in with the replacement password.
- [x] **Valid invitation preview and acceptance** (`/invitations/accept`, `ManageAccessModal` permission changes). A disposable invitee previewed and accepted the invitation. The owner removed catalog editing while retaining hosting (`403` for writes), then removed the grant (`404` for writes). The already-live collaborator show stayed available. See the manual collaboration vignette.
- [x] **Delete a songbook a collaborator hosted shows with** (`DeleteSongbookModal`). The owner saw the warning for one linked live show. Cancel closed the warning and the show stayed available.
- [x] **Passkey registration** (`PasskeyModal`). `first-visit-and-account` creates a CTAP2 virtual authenticator at the default local WebAuthn origin. The registered name remains visible after reopening the manager (17 beats, zero findings, `23-34-02`).
- [x] **Legacy `/kj/queue/:id` and `/kj/queue/event/:id`**. Both routes remain available for saved links. `host-reorder-and-reconnection` verifies both routes switch to the named ended show within the same browser document while another show is live (6 beats, zero findings, `23-35-20`).
- [x] **Catalog add race (C06).** The owner approved the no-schema change to atomically publish the version and retire the absorbed overrides, and the private track locations gap is fixed without a schema change.
  - **Commit boundary.** Capture the active version and pending override revisions together, then build immutable assets outside the transaction. Publication checks the version and exact revisions under the songbook write fence and commits the version pointer with a durable cutoff in `catalog_changes`. A concurrent edit, add, delete, or clear invalidates the snapshot and triggers a bounded reread and rebuild. Aurora DSQL permits up to 3,000 changed rows per transaction, so the cutoff hides the absorbed rows at commit and the worker deletes them afterward in batches of 500. The dispatcher retries interrupted cleanup. [Aurora DSQL limits](https://docs.aws.amazon.com/aurora-dsql/latest/userguide/CHAP_quotas.html)
  - **Read and write boundaries.** Manage Songs, CSV export, direct catalog lookups, and paginated server reads resolve a single snapshot. Singer and kiosk catalog resolution use the public sanitized snapshot. A stale edit or delete returns `409` so the manager can reload. A failed snapshot or asset fetch leaves the prior managed list available. During rollout, deploy readers and override writers that honor the cutoff before enabling the updated compaction workers, and drain older compaction workers before enabling publication.
  - **Large overlays.** The two manifest routes accept `include_overrides=true` and return bounded pages with `snapshot_revision` and `next_override_offset`. Continuations that race a write or publication return `409`, and the browser restarts once. The singer and kiosk workers index the same overrides as the shard views, including edits, deletions, and clear. Account export also reads the active version and pending overrides together. Account and songbook deletion drain retired overrides before the parent delete.
  - **Acceptance.** Force publication between the former two reads and verify an add appears exactly once. Cover re-keyed edits, deletes and clear operations, concurrent override changes, stale publication, rollback, and worker retry on PostgreSQL 16. Require the `doors-open` add to appear without reopening Manage Songs.
  - **Immutable private track locations (fixed 2026-11-30, no schema change):** Non-empty private locations upload to content-addressed immutable S3 keys `private/songbooks/{songbookID}/{catalogID}/{locationsHash}/locations.json.gz` (omitted when empty). `PublishCatalogVersion` checks `ExpectedPrivateLocations` under the songbook write fence and atomically commits the active key (or explicit empty `""`) in `catalog_changes` (`__private_locations__`). `S3CatalogReader` reads the committed reference (falling back to the legacy key only when uncommitted) and rejects cross-songbook keys or missing committed objects. `catalog-gc` retains only the active committed key per songbook (or none when committed empty) and sweeps retired/legacy objects after the grace period. Verified with `TestBuilderStaleBuildCannotOverwriteNewerPrivateLocations`, `TestBuilderRemovingLastLocationClearsPrivateLocationsOnRead`, `TestBuilderSharedCatalogVersionIsolatesPrivateLocationsPerSongbook`, `TestS3CatalogReader_CommittedPrivateLocationsModes`, `TestCompactSongbook_ConcurrentLocationCompactionFencesAndRetriesWithoutClobbering`, `TestBuildManifestCatalog_MergeFencesConcurrentLocationUpdateAndReplaceClears`, `TestPostgresPrivateLocationsPointerPublicationAndFencing` (PG16), and `TestRunGC_SweepsRetiredImmutableAndClearedPrivateLocations`.

### UI rework verification (2026-11-30)

- [x] **Priority vignette reruns.** Zero findings in `kiosk-patron-session` (5 beats, `23-19-06`), `account-privacy` (3 beats, `23-22-28`), `round-robin-and-admission` (3 beats, `23-31-17`), and `songbook-import-management` (5 beats, `23-32-44`). Round Robin checks the exact policy status, error code and visible alert. The import checks the initial empty-job response, additive merge, cancellation, and confirmed replacement on the local workers.
- [x] **Additional browser evidence.** `doors-open` requires every newly added track to appear exactly once without reopening Manage Songs (10 beats, zero findings, `2026-12-01T00-01-07` UTC). `queue-lifecycle` checks End Show focus, cancel, recovery from a failed update, and success (13 beats, zero findings, `23-52-38`).
- [x] **W7 Sheet and style sweep.** Every custom dialog (host queue, songbook, account, singer, kiosk, QR lightbox) now uses `Sheet`; the shared Sheet keeps focus inside the open dialog and handles Escape. Inline style objects moved to token-based CSS; only dynamic sizes remain (virtualizer height/transform, import progress width, QR frame size). Functional emoji replaced with `Icon`. `--color-brand-discord` remains only in `tokens.css` and the Discord docs links. A zero-context review found 0 high and 4 medium issues, all fixed in `265c6e7`.
- [ ] **Before merge.** Delete the temporary handoff (`docs/tasks/UI_REWORK.md`) and remove the local backup branch `backup/ui-design-system-pre-regroup` after the owner approves cleanup.
- **Local test incident.** `mise run test` passed, but the PostgreSQL store test setup calls `TRUNCATE` on `DATABASE_URL`. The default local database lost the disposable vignette accounts. `.mise.toml` `[env]` also overrides a `DATABASE_URL` set before `mise exec`, so Go tests must be run as `mise exec -- env DATABASE_URL=<isolated test db> go test ...`. Runs earlier in the W7 session that set it only outside `mise exec` may have truncated the development database, which is ephemeral. Future database test runs need an isolated test database that contains no development data.

### Resume point on `refactor/ui-design-system`

- C06 is fixed (see the catalog add race entry above, no schema change). W7 is complete. All work is committed on the local branch; nothing is pushed. `backup/ui-design-system-pre-regroup` and `docs/tasks/UI_REWORK.md` remain until the owner approves cleanup.
- Branch commits since `72b4dc3`: `ad75b93`, `5a07baa`, `a0f6268`, `9286a84`, `533628a`, `9a5d097`, `cb3f6a7`, `108d45b`, `8b6e580`, `47d8922`, `265c6e7`.
- Final browser sequence against `http://localhost:3000` (2026-12-01 UTC), all with zero findings: `doors-open` (10 beats, `01-08-57`), `queue-lifecycle` (13, `01-10-12`), `show-policies` (6, `01-11-33`), `fair-priority-rotation` (6, `01-12-46`), `host-reorder-and-reconnection` (6, `01-14-01`), `kiosk-patron-session` (5, `01-15-12`), `favorites-and-edge-cases` (10, `01-16-28`), `songbook-catalog-management` (10, `01-22-51`), `songbook-import-management` (5, `01-23-48`), `round-robin-and-admission` (3, `01-24-45`), `first-visit-and-account` (17, `01-26-03`), `account-privacy` (3, `01-27-02`). Reports and screenshots are in `scripts/vignettes/output/`. The runner needs an absolute `MICUP_AUTH_DIR`, because `npm --prefix scripts/vignettes` changes the working directory.
- Final verification on the branch: 213 frontend tests, design tokens (127 declared), production build, the 68-row screen matrix and 16 vignette runner tests, OpenAPI sync, the fitness script, `git diff --check`, and `go test -count=1 ./...` against the isolated database `micup_c06_test_20261130_2350`. Run Go tests as `mise exec -- env DATABASE_URL=<isolated db> go test ...`; the development database kept its vignette accounts during this run.
