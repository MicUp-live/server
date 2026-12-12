# MicUp Pre-Invite Runbook

Use this runbook while the product is limited to invited KJs.

## Production deployment

If API Gateway still has a `$default` route, follow the
[two-step route migration](#migrate-production-from-the-catch-all-route)
before running a full production apply. This lets the new routes become
active before removing the catch-all.

Every merge to `main` deploys automatically through the `Main` workflow
(`.github/workflows/main.yml`): verify and build, then plan, destructive-change
guard, database migrations, apply of the saved plan, web sync, and a smoke test
(`/` returns 200, `/api/v1/healthz` returns 204). A release tag is created
afterwards only when the merged commits bump the version. Details:
[CI/CD](docs/CI_CD.md#main-verify-build-deploy-release).

- Watch a deploy: `gh run list --workflow main.yml` then `gh run watch <id>`.
- Preview the plan without deploying: `gh workflow run main.yml --ref main -f plan_only=true`.
- Re-deploy the current `main`: `gh workflow run main.yml --ref main`.
- If the guard blocks a run, nothing was migrated or applied. Read the plan in
  the run log. If the destruction is intended, take backups and re-run with
  `-f allow_destructive="destroy stateful resources"`.

The deploy runs `mise run db:migrate:production` before `tofu apply`, so
migrations must stay compatible with the code that is still running. That task
runs `cmd/pg-migrate` using IAM token auth (`STORE_BACKEND=postgres`,
`POSTGRES_DSQL_MODE=true`, `DSQL_ENDPOINT=<endpoint>`, `AWS_REGION=us-east-2`),
executing one DDL statement at a time and rewriting index creation to `ASYNC`.
Applied migrations are tracked in `schema_migrations` (`version`, SHA-256 `checksum`, `applied_at`):
recorded files are skipped, and a recorded file whose checksum changed fails the deploy before anything
else runs (error names the version, recorded checksum, and file checksum). Never edit a released
migration; add a new numbered file. Inspect without changing anything:
`mise run db:migrate:production -- -status` (exit 1 if any applied file was modified).
First run after this tracking shipped: production has no `schema_migrations`, so the task creates it,
replays `0001_initial.sql` and `0002_show_policies.sql` (every statement is `IF NOT EXISTS`, so no
schema or row changes), and records both checksums. Later runs skip them. A rollback to an older
release ignores recorded migrations it does not embed.
No static database passwords or VPC are used. The only application secret is
`AUTH_SECRET`, held in SSM; see [Secrets](#secrets-ssm-parameter-store).

## Secrets (SSM Parameter Store)

Runtime secrets are SSM `SecureString` parameters (default `aws/ssm` key,
Standard tier, no charge) under `/micup/production/`. OpenTofu never manages
their values: it knows only the names (`infra/secrets.tf`), so state, plans,
and Lambda environment variables never hold them. The API Lambda reads them
with `ssm:GetParameter` on cold start and keeps them in memory only.

| Secret | Parameter | Read by |
| --- | --- | --- |
| `AUTH_SECRET` (root key: HKDF-SHA256 subkeys sign sessions, deletion recovery, re-auth, cancel/edit, verification, and reset tokens; see [Token signing keys](#token-signing-keys-tasks-l1)) | `/micup/production/auth-secret` (`AUTH_SECRET_PARAM`) | API Lambda (`main.go`) |
| Origin verify (`X-Origin-Verify`, proves an API request came through CloudFront) | `/micup/production/origin-verify` (`ORIGIN_VERIFY_PARAM`) | API Lambda; CloudFront function `micup-production-api-origin-verify` reads its copy from KeyValueStore `micup-production-origin-verify` |

Manage them with your administrator AWS credentials. No task prints a value;
values travel only through pipes, never argv, shell history, or disk.

- `mise run secrets:status`: parameter name, type, version, last modified; the
  API's `AUTH_SECRET_PARAM` and whether a plaintext `AUTH_SECRET` variable is
  set (key name only; it must be absent); recent `[SECRETS] ... source=`
  cold-start lines. Exits non-zero when a known secret is missing or a
  plaintext `AUTH_SECRET` variable is present.
- `mise run secrets:generate auth-secret`: create a random 48-character value.
  `--force` rotates it, which signs every user out and invalidates cancel,
  verification, and reset links.
- `mise run secrets:set auth-secret`: hidden prompt (twice) or stdin
  (`... | mise run secrets:set auth-secret --force`).
- `mise run secrets:push-origin-verify`: copies `origin-verify` from SSM into
  the CloudFront KeyValueStore (SSM -> jq -> CLI over pipes; prints only the
  store ETag).

Overrides: `MICUP_ENV`, `MICUP_SSM_PREFIX`, `MICUP_API_FUNCTION`, plus the usual
`AWS_PROFILE`/`AWS_REGION`/`AWS_ENDPOINT_URL`. Local development and tests do
not set `AUTH_SECRET_PARAM` and keep using the `AUTH_SECRET` environment value.

Rotation takes effect on each container's next cold start. Force it by
re-running the deploy (`gh workflow run main.yml --ref main`); the API logs
`[SECRETS] loaded /micup/production/auth-secret from SSM (version N)`.

**Resolution order.** With `AUTH_SECRET_PARAM` set (every deployed Lambda), SSM
is the only source: any `AUTH_SECRET` environment value is ignored, and if SSM
fails (parameter missing, access denied, timeout after 5s) the API refuses to
start. A missing parameter is a failed deploy smoke test, never a silent
fallback to plaintext. Without `AUTH_SECRET_PARAM` (local development, the
local SAM production simulation, tests) `AUTH_SECRET` comes from the
environment and AWS is never called.

### Origin verification (TASKS H1)

CloudFront reaches API Gateway on its default `execute-api` hostname (there is
no API custom domain), so `disable_execute_api_endpoint` must stay `false`;
disabling it would cut CloudFront off from the API. Instead the
`micup-production-api-origin-verify` viewer-request function on `/api/*`
copies `origin-verify` from a CloudFront KeyValueStore into `X-Origin-Verify`
(replacing any client value). The API compares it with the SSM copy in
constant time and strips it. Only verified requests use
`CloudFront-Viewer-Address` (forwarded by `AllViewerExceptHostHeader`) as the
client IP; everything else keys on the API Gateway `sourceIp`.
`X-Forwarded-For` and `X-Real-IP` are never trusted.

`origin_verify_mode` (OpenTofu variable, Lambda `ORIGIN_VERIFY_MODE`):

- `report` (default): unverified requests are served and keyed on
  `sourceIp`. A missing or unreadable parameter only leaves verification off,
  so the API deploys before the secret exists.
- `enforce`: unverified requests get `403` (direct `execute-api` calls),
  except `GET /healthz`. A missing parameter stops the API from starting.

Rollout:

1. Deploy (report mode). The access log line carries `origin_verified`.
2. `mise run secrets:generate origin-verify`, then
   `mise run secrets:push-origin-verify`.
3. Force an API cold start (`gh workflow run main.yml --ref main`).
4. Confirm `origin_verified=true` and viewer (not CloudFront) addresses in
   `client_ip` on `/aws/lambda/micup-production-api` `http request` lines.
5. Set `origin_verify_mode` default to `enforce` in a reviewed PR. Confirm a
   direct `execute-api` call returns 403 and `deploy:smoke` passes.

Rotation: switch back to `report`, run `secrets:generate origin-verify --force`
and `secrets:push-origin-verify`, force a cold start, confirm
`origin_verified=true`, then return to `enforce`. In enforce mode a
mismatch between the two copies returns 403 for every API call.

### SSM cutover (one-time)

1. Done (v1.33.0, 2026-12-11): the SSM loader shipped with a legacy
   environment fallback, the value was copied from the Lambda into SSM with a
   one-time `secrets:migrate` task (since removed), and the API logged
   `source=ssm`.
2. Phase 2A (`chore/remove-legacy-auth-secret`): drops the `AUTH_SECRET`
   Lambda variable and the fallback code, and forgets
   `random_password.auth_secret` from state with a `removed` block
   (`destroy = false`). The plan shows `random_password.auth_secret` as
   `forget`, which `deploy:guard` allows and lists; nothing is destroyed.
   After it deploys, `mise run secrets:status` must show
   `no plaintext AUTH_SECRET variable` and `source=ssm`.
3. Apply the hardened `micup-production-github-actions-plan` role in
   `../aws-accounts` (`mise run apply` in `micup-production`): trusts only
   same-repository pull requests and denies SSM/Secrets Manager reads,
   `kms:Decrypt`, and old state object versions.
4. Phase 2B: the read-only `Plan infrastructure` job in `ci.yml` plans
   same-repository PRs with the hardened plan role (`-lock=false`) and runs
   `deploy:guard`; fork and Dependabot PRs skip it
   ([CI/CD](docs/CI_CD.md#plan-infrastructure)).
5. Old S3 state versions still contain the legacy value. Rotate once with
   `mise run secrets:generate auth-secret --force` (signs everyone out once)
   or purge the old state object versions.

## Production smoke flow

Record the date, account, event code, and result after each release.

1. Register or sign in as a KJ, create a songbook, and complete an import.
2. Wait for the catalog worker to publish the manifest, then open the public
   songbook and confirm title search, Artist browse, and favorites work.
3. Create an event and join it on a separate browser/device using its short code.
4. Submit a request, cancel one request with its cancellation token, then use
   the host queue to accept, reorder, and complete a request.
5. Confirm the singer queue reflects each host change and the stage view loads.

## SEO and edge routing

- `infra/functions/spa-rewrite.js` (CloudFront viewer-request, default behavior; `mise run test:edge`): `www.` and `/index.html`, `/docs`, `/docs/`, `/docs/help`, `/docs/help/index.html` 301 to the apex or `/docs/help/` in one hop (query kept); `/docs/help/` serves `docs/help/index.html`; `/` serves the prerendered `home/index.html`, `/why` serves the prerendered `why/index.html`, and `/why/`, `/why/index.html`, `/home/index.html` 301 to `/why` or `/`; other extensionless paths serve the SPA shell `index.html` (soft 404 kept by decision).
- Help Center canonical URL is `/docs/help/`; `sitemap.xml` and every help page's `<link rel="canonical">` agree with it. The Help Center HTML, `walkthrough.css/js`, and `sitemap.xml` are generated by every web build (`web/scripts/help-center`, no browser) into `web/dist/`; nothing generated is committed. Check them without a full build via `mise run docs:help` (validates manifest, screenshots, SEO tags, local links, and sitemap) or write them out with `mise run docs:help -- --out /tmp/help-site`. Only screenshots need a browser: re-capture with `mise run docs:walkthroughs` (Playwright), which updates `web/public/docs/help/manifest.json` and `shots/`.
- `web/src/utils/seo.js` sets `<title>`, `noindex, nofollow`, and canonical per client route. Only `/` and `/why` are indexable; `/e/*`, `/book/*`, auth, host, stage, kiosk, and favorites are noindex.
- `web/public/og-image.png` comes from `scripts/seo/render-og-image.mjs` (set `CHROMIUM_PATH` if Playwright's browser build differs).
- Build-time prerendering (`web/scripts/prerender-plugin.js`, run by `npm run build`; no browser): `web/dist/home/index.html` and `web/dist/why/index.html` are the app shell plus static HTML for `/` and `/why` (signed-out view; `/why` gets its own title, description, canonical, and OG/Twitter tags from `PRERENDERED_PAGE_META` in `seo.js`). `web/dist/index.html` stays the empty SPA shell for every other client route. In the browser, `mountApp` keeps the prerendered HTML visible, renders the live app into a hidden sibling, and swaps it in once the session check finishes. The SSR bundle is built in the OS temp dir and deleted, so `dist/` and the S3 sync only contain static HTML. The CloudFront function is updated before the web sync in `deploy:ship`, so `/` and `/why` can briefly return an error until the new files are uploaded.
- `deploy:smoke` checks the prerendered `/` and `/why` raw HTML, the `/why/` 301, `/docs/help/` content, `robots.txt`, `sitemap.xml`, the `www` 301, `Cache-Control` (`must-revalidate` on `/` and `sitemap.xml`, `immutable` on a hashed `/assets/*.js` chunk), and the `Content-Security-Policy` on `/`, `/docs/help/`, `/api/v1/healthz`, and `/swagger.html` plus HSTS. A page or script that needs a new origin (CDN, analytics, embed) must be added to `site_csp` in `infra/cloudfront.tf` first, or browsers will block it.

## Recovery

### Roll back a release

#### 1. Writer Stop and Drain Matrix

Before executing any cross-revision rollback, schema reconciliation, or emergency state repair in AWS, stop all active writers and verify that in-flight invocations have drained. **Fixed timeout waits alone do not prove that all writers have drained**: Lambda function timeouts bound a single execution after it starts, but disabling an SQS `EventSourceMapping` or EventBridge rule is eventually consistent, and batches already polled by the Lambda poller can still invoke the function shortly after the disable API call returns. Always verify both that the trigger/concurrency state has transitioned (`Disabled` / `0`) and that active executions have dropped to zero in CloudWatch Metrics (`ConcurrentExecutions == 0`) and CloudWatch Logs (`REPORT RequestId:` emitted for every `START RequestId:`).

| Writer Surface | AWS Resource | Stop Command | Drain Verification (Fixed Waits Alone Are Insufficient) |
| --- | --- | --- | --- |
| HTTP API (browser, developer API, OpenKJ, compatibility routes) | Lambda `micup-production-api` (`timeout = 29s`) | Record current setting with `aws lambda get-function-concurrency --function-name micup-production-api`, then set `aws lambda put-function-concurrency --function-name micup-production-api --reserved-concurrent-executions 0` | Wait at least the $29\text{s}$ timeout ceiling **and** confirm `ConcurrentExecutions == 0` in CloudWatch Metrics plus matching `REPORT RequestId:` lines in `/aws/lambda/micup-production-api` (note: `tofu apply` clears out-of-band reserved concurrency unless set in `infra/lambda.tf`) |
| Scheduled import reconciler | EventBridge rule `micup-production-import-reconciler` (`rate(15 minutes)`) -> Lambda `micup-production-import-reconciler` (`timeout = 60s`) | `aws events disable-rule --name micup-production-import-reconciler` | Confirm rule `State == "DISABLED"` via `aws events describe-rule`, then verify `ConcurrentExecutions == 0` and no unfinished `START RequestId:` in `/aws/lambda/micup-production-import-reconciler` (up to $60\text{s}$ execution ceiling) |
| Scheduled catalog compaction | EventBridge rule `micup-production-catalog-compaction` (`rate(1 hour)`) -> Lambda `micup-production-compaction-dispatcher` (`timeout = 60s`) | `aws events disable-rule --name micup-production-catalog-compaction` | Confirm rule `State == "DISABLED"` via `aws events describe-rule`, then verify `ConcurrentExecutions == 0` and no unfinished `START RequestId:` in `/aws/lambda/micup-production-compaction-dispatcher` (up to $60\text{s}$ execution ceiling) |
| Scheduled expired-row sweep | EventBridge rule `micup-production-expired-row-sweep` (`rate(1 hour)`, input `{"task":"sweep-expired"}`) -> Lambda `micup-production-catalog-gc` (`timeout = 120s`, sweep stops 15s early) | `aws events disable-rule --name micup-production-expired-row-sweep` | Confirm rule `State == "DISABLED"` via `aws events describe-rule`, then verify `ConcurrentExecutions == 0` and no unfinished `START RequestId:` in `/aws/lambda/micup-production-catalog-gc` (up to $120\text{s}$ execution ceiling) |
| Scheduled catalog GC | EventBridge rule `micup-production-catalog-gc` (`cron(0 3 ? * SUN *)`, weekly Sunday 03:00 UTC) -> Lambda `micup-production-catalog-gc` (`timeout = 120s`) | `aws events disable-rule --name micup-production-catalog-gc` | Confirm rule `State == "DISABLED"` via `aws events describe-rule`, then verify `ConcurrentExecutions == 0` and no unfinished `START RequestId:` in `/aws/lambda/micup-production-catalog-gc` (up to $120\text{s}$ execution ceiling) |
| Background import worker | SQS `micup-production-import-jobs` EventSourceMapping -> Lambda `micup-production-import-worker` (`timeout = 900s`) | `aws lambda list-event-source-mappings --function-name micup-production-import-worker` then `aws lambda update-event-source-mapping --uuid <uuid> --no-enabled` | Poll `aws lambda get-event-source-mapping --uuid <uuid>` until `State == "Disabled"`, then verify `ConcurrentExecutions == 0`, `ApproximateNumberOfMessagesNotVisible == 0` on the queue, and matching `REPORT RequestId:` lines in `/aws/lambda/micup-production-import-worker` (up to $900\text{s}$ max timeout) |
| Background catalog builder | SQS `micup-production-catalog-build` EventSourceMapping -> Lambda `micup-production-catalog-worker` (`timeout = 900s`) | `aws lambda list-event-source-mappings --function-name micup-production-catalog-worker` then `aws lambda update-event-source-mapping --uuid <uuid> --no-enabled` | Poll `aws lambda get-event-source-mapping --uuid <uuid>` until `State == "Disabled"`, then verify `ConcurrentExecutions == 0`, `ApproximateNumberOfMessagesNotVisible == 0` on the queue, and matching `REPORT RequestId:` lines in `/aws/lambda/micup-production-catalog-worker` (up to $900\text{s}$ max timeout) |

#### 2. Rollback and Forward-Recovery Procedures

> **Deploys always ship `main`.** `Main` deploys the commit that was pushed to
> (or dispatched from) `main`, and the `production` environment accepts only
> `main`. To run an older revision in production, either revert on `main` or
> apply the old tag locally.

- **Rolling back to a compatible revision**:
  1. Confirm that no incompatible persisted-state, IAM, or schema boundary was crossed between the target and current release. Prefer forward recovery whenever a release introduced new database tables, columns, or S3 layout invariants.
  2. Stop and verify drain of writers using the matrix above if in-flight writes could conflict with the target revision.
  3. Either:
     - **Revert on `main` (preferred)**: open and merge a PR that reverts the bad commits. `Main` verifies, deploys, and smoke-tests it like any other merge. Merging pauses nothing, so stop writers first if step 2 applies; or
     - **Local operator apply from the target tag**: check out the target tag (`git checkout <tag>`), then run `mise run deploy:production` with production credentials. It rebuilds `dist/*.zip` and `web/dist` from that tree and runs the same plan, guard, migrate, apply, web sync, and smoke steps as CI. Review the plan output; the guard still blocks stateful deletions. The next merge to `main` deploys `main` again.
  4. Re-enable EventBridge rules, SQS event-source mappings, and `micup-production-api` concurrency, then execute the production smoke flow.

- **Forward-Recovery Procedure (Required Across Any Incompatible State Boundary)**:
  When a regression cannot be safely rolled back without crossing an incompatible persisted-state or schema boundary:
  1. **Contain**: If an active code path is corrupting data, pause the affected writer(s) and verify drain using the matrix above (`put-function-concurrency --reserved-concurrent-executions 0` on `micup-production-api`, `disable-rule` on EventBridge schedules, or `--no-enabled` on SQS event-source mappings).
  2. **Patch & Verify Forward**: Author a forward fix on top of `HEAD` that preserves all persisted schema state (`deleting*`, `pending_catalog_versions`, `dispatch_*`, `catalog_generation`, `metadata_version`, `auth_epoch`, `catalogs/epochs/*`, and `event_requests`). Verify locally with `mise run ci:verify` (or `mise run check` plus `mise run build:all`).
  3. **Deploy Forward**: Merge the fix to `main`; `Main` deploys it and tags a patch release for a `fix:` commit. To check the plan before merging, run `mise run build:all && mise run deploy:plan` locally from the fix branch with production credentials, or read the PR's `Plan infrastructure` check (`plan_only=true` on `main` previews only what is already merged).
  4. **Reconcile & Resume**: Run the applicable idempotent operator recovery commands below (`cmd/import-reconciler`, `cmd/catalog-gc`) against the production Aurora DSQL environment (`STORE_BACKEND=postgres`, `POSTGRES_DSQL_MODE=true`, `DSQL_ENDPOINT=<cluster-endpoint>`, `AWS_REGION=us-east-2`), re-enable any paused EventBridge/SQS/Lambda triggers, and verify with the production smoke flow.

  For local schema bootstrapping against PostgreSQL 16 (`micup-postgres`), run `go run ./cmd/pg-migrate` (or `mise run local:bootstrap`). Note: `scripts/local/rehearse-m9-recovery.py` is the legacy DynamoDB-era rehearsal script and has not been ported to PostgreSQL 16.

### Rebuild a failed catalog

Use the KJ songbook import/sync flow again. It enqueues a new catalog build;
the songbook keeps serving its prior ready catalog until the replacement is
fully published. Content-addressed catalog builds use exclusive, time-bounded leases
(`LeaseExpiresAt`, default 10 minutes) with random lease tokens:
- **Failed build retry**: If a build fails (e.g., transient S3 upload failure), the version is marked `failed`. Re-importing or retrying with identical content exclusively reclaims the failed version, uploads the immutable assets, marks it ready, and points the songbook to it.
- **Abandoned build reclamation**: If a worker crashes or fails while recording failure status, the build remains in `building` until its lease expires, after which any retry or subsequent build exclusively reclaims the abandoned version.
- **Concurrent reuse**: When multiple songbooks share identical content, workers wait boundedly for active builds and publish each songbook to the resulting catalog; unfinished builds propagate `ErrBuildInProgress` to SQS for redelivery without dropping jobs.
- **Publication fencing & supersession**: Competing imports and compactions are fenced inside PostgreSQL / Aurora DSQL transactions (checking `catalog_generation`, `last_import_generation`, and `catalog_version_id` with `FOR UPDATE` fencing and `SQLSTATE 40001` OCC retries). If an older delayed import finishes after a newer one has published, publication rolls back and the worker marks the import failed (`import superseded by newer catalog publication`) to prevent catalog regression. Additive imports and compactions reload the newer active catalog, re-merge, and retry safely (up to 3 attempts).

Inspect `/aws/lambda/micup-production-catalog-worker` for specific worker errors.

### Recover from interrupted catalog cleanup or partial asset deletion

Catalog garbage collection (`catalog-gc`) and user account deletion cascades (`internal/account/service.go`) use a two-phase deletion protocol in `store.CatalogStore` to prevent asset deletion races with concurrent publication:
- **Physically disjoint epoch namespaces**: Builders write new catalog assets to disjoint epoch namespaces (`catalogs/epochs/<id>/<epochToken>`). If a legacy cleanup worker is delayed during S3 asset deletion of `catalogs/<id>` and its lease expires, a builder reclaims and publishes to the disjoint epoch namespace. When the stale legacy worker resumes, its S3 deletion of `catalogs/<id>` cannot reach `catalogs/epochs/<id>/<epochToken>`. All new assets remain 100% available and intact.
- **Layout-aware discovery & letter shard protection**: `catalog-gc` prefix discovery distinguishes `catalogs/epochs/` from legacy `catalogs/<id>/` layouts. Internal legacy shard folders like `catalogs/<id>/letters/` are never treated as independent orphan prefixes, and `PurgeOrphanCatalogPrefix` protects active asset descendants, ensuring letter shards of referenced legacy catalogs are preserved.
- **Reservation lock (`status = deleting`)**: The version is locked in `deleting` status with a time-bounded lease (`LeaseExpiresAt`, default 10 minutes) and unique lease token. Concurrent publications (`PublishCatalogVersion`) are rejected by transactional status checks (`status = 'ready'`), preventing any live songbook from pointing to assets being deleted.
- **Orphan prefix exclusion protocol**: For unmapped S3 prefixes without `catalog_versions` rows, `PurgeOrphanCatalogPrefix` claims an atomic reservation placeholder (`status = 'deleting'`, primary-key uniqueness guard returning `ErrCatalogDeletionConflict`) in PostgreSQL / Aurora DSQL before deleting S3 objects. This fences concurrent builders (`CreateCatalogVersion` / `PublishCatalogVersion`) from racing with S3 deletion.
- **Durable detachment in account deletion**: User songbooks are durably deleted in PostgreSQL / Aurora DSQL (`DeleteSongbook`) *before* unreferenced catalog versions are purged. If songbook deletion fails on any book, the cascade aborts immediately, leaving all catalog assets and versions intact.
- **Reference verification**: Before any S3 objects are deleted, `IsCatalogVersionReferenced` runs `SELECT EXISTS(… FROM songbooks WHERE catalog_version_id = $1)` against the primary (a plain read; the `deleting` reservation is what fences publishers). If any active songbook references the version, the reservation is automatically rolled back to `ready` and S3 assets remain untouched.
- **Partial S3 failure or worker interruption**: If S3 object deletion encounters transient failures (network timeouts, AWS errors) or the worker crashes mid-cleanup, the catalog version remains safely quarantined in `deleting` status with its lease token. No live songbook references it, and no publisher can attach to it.
- **Automatic recovery paths**:
  1. *Subsequent GC run*: The next scheduled `catalog-gc` invocation scans for candidate versions, including those in `deleting` status with expired leases (`lease_expires_at <= now`). `ReserveCatalogVersionForDeletion` atomically reclaims the lease, re-verifies references, idempotently completes prefix asset purging (S3 `DeleteObjects` is idempotent), and deletes the `catalog_versions` record.
  2. *Builder reclamation*: If a host re-imports or builds a songbook matching the identical content hash, `catalog.Builder` detects the abandoned `deleting` version with expired lease, reclaims it via `ReclaimCatalogVersion` (resetting status to `building`), rebuilds and re-uploads all assets fresh to a new disjoint epoch prefix (`catalogs/epochs/<id>/<token>`), and publishes the songbook.
  3. *Stale worker fencing*: A delayed or zombie worker holding an old lease token cannot delete the `catalog_versions` record once another worker has reclaimed the reservation.
- **Operational diagnosis**:
  - Filter `/aws/lambda/micup-production-catalog-gc` logs for `level = "ERROR"` or `msg` containing `candidate` (unreferenced catalogs, orphan prefixes, imports).
  - To inspect candidates without deletion, run `go run ./cmd/catalog-gc --dry-run=true`.
  - To trigger cleanup after verifying storage health, run `go run ./cmd/catalog-gc --dry-run=false`.

### Recover stuck or exhausted import jobs

Songbook imports follow a durable dispatch and worker processing protocol. If an import appears stuck in pending or queued status, or encounters transient infrastructure outages:

1. **Unattended Background Reconciliation (`cmd/import-reconciler`)**:
   - The scheduled reconciler Lambda (`micup-production-import-reconciler`) runs every 15 minutes. It is a safety net: the API dispatches jobs directly, so the reconciler only bounds the delay after a failed SQS send.
   - It queries PostgreSQL / Aurora DSQL for unconfirmed dispatch-ready jobs (`ListDispatchableImportJobs`) with no claim or an expired lease (>5m), acquires an exclusive claim, and dispatches them to SQS without requiring user API reads.
2. **Ambiguous Delivery & Attempt Exhaustion**:
   - Reaching the attempt limit (`maxAttempts = 5`) does NOT delete the job or manifest. Reaching an attempt limit cannot prove no message was delivered (e.g. SQS accepted the message before network timeout).
   - The job remains safely in `pending` or `queued` status with its source manifest preserved in S3 and its record intact, omitted from normal dispatch to prevent runaway SQS loops.
   - The reconciler logs high-priority alert warnings in `/aws/lambda/micup-production-import-reconciler`:
     an `ERROR` record with `alert = true` and `msg = "import jobs reached attempt limit and require operator attention"` (fields `count`, `max_attempts`), followed by one `ERROR` record per job (`job_id`, `songbook_id`, `attempts`, `job_error`).
3. **Operator Inspection & Recovery**:
   - **List exhausted jobs**: Run `go run ./cmd/import-reconciler --list-exhausted` to inspect all jobs that reached the attempt limit, showing job IDs, songbook IDs, attempt counts, and recorded error strings.
   - **Reset exhausted job for retry**: Run `go run ./cmd/import-reconciler --reset-job <job-id>` to clear the error, reset dispatch attempts to 0, and clear claim tokens. The next reconciler run (or direct invocation) will re-attempt dispatch cleanly. The S3 lifecycle rule `expire-import-manifests` deletes `imports/` manifests 7 days after upload, so reset within 7 days; after that the host must upload the songbook again.
   - **Terminal failed jobs**: If manifest parsing failed or an import was superseded by a newer publication, the job is in terminal `failed` status (`ImportJobFailed`). Terminal failed jobs cannot be resumed or reset; hosts must upload a fresh manifest.

### Dead-letter queue alarms

CloudWatch alarms `micup-production-catalog-build-dlq-not-empty` and `micup-production-import-jobs-dlq-not-empty` enter `ALARM` when the matching DLQ (`micup-production-*-dlq`) holds a visible message (`ApproximateNumberOfMessagesVisible` > 0, 5-minute maximum). A message lands there only after 3 failed receives, and DLQs keep messages 14 days. The alarms have no SNS action (alert email was deferred), so check them in the CloudWatch console or with `aws cloudwatch describe-alarms --state-value ALARM --alarm-name-prefix micup-production-`.

- Catalog build DLQ: read the failure in `/aws/lambda/micup-production-catalog-worker`, fix the cause, then follow "Rebuild a failed catalog".
- Import jobs DLQ: read `/aws/lambda/micup-production-import-worker`, then follow "Recover stuck or exhausted import jobs".
- Once handled, redrive with `aws sqs start-message-move-task --source-arn <dlq-arn>` or purge the DLQ; the alarm returns to `OK` when it is empty.

Each SQS event source mapping caps the worker at 2 concurrent invocations (`scaling_config.maximum_concurrency`), so a burst of builds or imports waits in the queue rather than failing.

### Recover interrupted account deletion

Account deletion (`DELETE /api/v1/auth/me`) is a multi-step cascade that immediately fences the user record (`deleting = true`, allocated `deletion_epoch`), captures initiating authority in `deletion_auth_epoch`, rotates `auth_epoch`, and clears `password_hash` before revoking sessions, passkeys, and developer keys and purging events, requests, songbooks, import jobs, and unreferenced catalog versions.

1. **Immediate Credential Revocation & Isolation**:
   - Once `BeginAccountDeletion` commits, all normal authentication surfaces (`RequireAuth`, login, session refresh, password reset, email verification, passkey login/registration, and `mk_live_` developer keys) reject the account (`401`/`400`).
   - Resource and credential writers (auth sessions, passkeys, developer keys, songbooks, events, import jobs, catalog changes) are fenced at commit time in PostgreSQL / Aurora DSQL (`FOR UPDATE` checks and `SQLSTATE 40001` OCC retries) against accounts undergoing deletion.
   - Never clear `deleting = true` or restore revoked credentials (`password_hash`, `auth_epoch`, passkeys, or sessions) to recover an interrupted deletion.
   - Any interrupted-request access token fallback must validate explicitly captured initiating authority (`claims.AuthEpoch == user.DeletionAuthEpoch`). Access tokens revoked before deletion (such as pre-password-reset tokens) are strictly rejected (`401`).
2. **Caller-Driven Retry (`X-Deletion-Token`)**:
   - When `DELETE /api/v1/auth/me` fails after `BeginAccountDeletion`, the API logs an `ERROR` record with `category = "privacy"` and the failing step and returns HTTP 500 with `X-Deletion-Token` and JSON `{detail, step, deleting: true, deletion_token}`.
   - The browser SPA (`web/src/api/client.js`) or API caller can immediately retry `DELETE /api/v1/auth/me` (`{"confirm":"DELETE"}`) with `X-Deletion-Token` (or `Authorization: Bearer <deletion_token>`) without needing an active session, password, or passkey.
   - Owned songbook `catalog_version_id`s are persisted on the user record in `pending_catalog_versions` before any songbook is deleted. Each catalog reservation allocates an exclusive per-attempt lease token and time-bounded lease (`LeaseExpiresAt`). Concurrent retries or stale workers never share execution authority; shared catalog versions referenced by other hosts remain protected (`ErrCatalogVersionInUse`), and active builds or reclaimed catalogs remain safe from stale deleters.
   - Repeated `DELETE /api/v1/auth/me` requests after completion return `204 No Content`.
3. **Operator Inspection & Entry-Point Recovery**:
   - Filter `/aws/lambda/micup-production-api` logs for `category = "privacy"` and `level = "ERROR"` to inspect the `user_id` and failing step.
   - Incomplete deletions remain marked in the `users` table with `deleting = true`, `deletion_started_at`, `deletion_step`, `deletion_error`, and `pending_catalog_versions` (discoverable via strongly consistent scan `AuthStore.ListDeletingUsers`).
   - The operator tool `cmd/catalog-gc` provides concrete CLI entry points for inspection and recovery:
     - **Inspect deleting accounts**:
       `go run ./cmd/catalog-gc -list-deleting-accounts`
       Outputs user IDs, emails, failing steps, error messages, start timestamps, and pending catalog counts.
     - **Recover all deleting accounts**:
       `go run ./cmd/catalog-gc -recover-deleting-accounts`
       Resumes cascading deletion for all accounts marked as deleting, purging remaining resources and catalog versions before finalizing each account.
     - **Recover a specific account**:
       `go run ./cmd/catalog-gc -recover-account <user-id>`
       Drives cascading deletion to completion for the targeted user ID.
   - Account finalization (`DeleteUser`) is strictly conditioned on the authoritative deletion workflow state (`deleting = true`, matching `deletion_epoch`, and zero pending catalog versions remaining).

### Remove a bad event or request

Use the KJ Live Queue to reject, complete, or delete a request. End an event
from its event controls; ending stamps `expires_at` (now + queue retention, default 14 days) on the
event and its requests. The hourly expired-row sweep (`catalog-gc` task
`sweep-expired`) then deletes ended shows past `expires_at` with their requests,
plus expired auth and WebAuthn sessions, idempotency records, and rate-limit
buckets, 500 rows per transaction. Shows that are active, restarting, or
detaching are skipped; a restart clears `expires_at`. Each run logs
`expired-row sweep finished` with `complete` and `deleted_<table>` counts;
`complete=false` means the time budget ran out and the next run resumes. Run it
on demand with `go run ./cmd/catalog-gc -sweep-expired` against the target
store. Delete a test event from the host event controls.

## Logs and cost budget

- API logs: `/aws/lambda/micup-production-api`
- Catalog worker logs: `/aws/lambda/micup-production-catalog-worker`
- Cost budget: `micup-production-cost-guardrail`

Every Go Lambda and CLI logs through `log/slog` (`internal/logging`). In Lambda
the output is one JSON object per line, so CloudWatch Logs Insights can filter
on fields; locally it is readable `key=value` text. Set `LOG_LEVEL`
(`debug`, `info` (default), `warn`, `error`) and `LOG_FORMAT` (`json` or `text`)
on a function to change that. Every record carries `service`, `level`, `msg`,
and `time`. API access lines (`msg = "http request"`) add `request_id` (the
Lambda invocation ID), `method`, `path` (never the query string), `status`,
`duration_ms`, and `client_ip`; queue workers add `request_id`, `message_id`,
`songbook_id`, or `job_id`. Logs identify people by `user_id`, never by email.
Example Logs Insights query for API failures:

```text
fields @timestamp, level, msg, path, status, request_id
| filter level = "ERROR"
| sort @timestamp desc
```

The $5 monthly budget covers account-wide spend by default. To scope it to
`Project=MicUp`, have a billing administrator activate the `Project` cost
allocation tag and confirm that `Project=MicUp` spend appears in Cost Explorer.
AWS can take up to 24 hours to activate the tag.
[AWS cost allocation tag activation](https://docs.aws.amazon.com/awsaccountbilling/latest/aboutv2/activating-tags.html)

Set the production GitHub environment variable `MICUP_BUDGET_PROJECT_FILTER` to
`true` after verifying billing data. Run `gh workflow run main.yml --ref main -f
plan_only=true` and check that the budget gains the `TagKeyValue` filter and
retains both notification thresholds. Then apply it with a normal run
(`gh workflow run main.yml --ref main`) or the next merge. AWS resets the calculated spend when the budget
is updated. After billing data refreshes, verify that the live budget reports
`Project=MicUp` spend and that both alerts are configured. Forecast alerts
require sufficient usage history.
[AWS budget updates](https://docs.aws.amazon.com/cli/latest/reference/budgets/update-budget.html)
[AWS Budgets best practices](https://docs.aws.amazon.com/cost-management/latest/userguide/budgets-best-practices.html)

To restore account-wide coverage, set the variable to `false` and deploy
again. For local plans and applies, set `TF_VAR_budget_project_filter` to the
same value.

For a failed import, filter the worker log group by the songbook ID. For an API
failure, filter the API log group by the request path or event ID. API Gateway
returns 404 for unmatched methods and paths before invoking Lambda, so those
requests do not appear in the Lambda log.

### Migrate production from the catch-all route

On the first rollout, apply a reviewed plan targeted at
`aws_apigatewayv2_route.api` to create the explicit routes while the old
`$default` route is still active. Confirm that the plan only creates API
routes. Verify the route keys in API Gateway and smoke-test health, CORS, an
authenticated-route denial, and the OpenKJ aliases before applying a second
reviewed plan targeted at `aws_apigatewayv2_route.default` to remove the
catch-all. Allow the stage to auto-deploy after each apply. After removal,
repeat the smoke tests and confirm the following responses.

| Request | Expected response |
| --- | --- |
| `GET` and `HEAD /api/v1/healthz` | 204 through CloudFront |
| `OPTIONS /api/v1/events/example/requests/reorder` | 204 with the configured Origin and `Idempotency-Key` in allowed headers, 403 with a disallowed Origin |
| `GET /api/v1/events/example/requests` without credentials | Application 401 |
| `GET /api/v1/.env` | API Gateway 404 with JSON `{"message":"Not Found"}` |

Check `/healthz` directly against the API Gateway endpoint (it stays open in
origin-verify enforce mode). The stage itself keeps the name `$default` throughout.

If the cutover needs to be rolled back, use the previous infrastructure
revision to plan and apply only `aws_apigatewayv2_route.default`, then verify
health and the affected route.

## Operational Rate Limiting & Troubleshooting 429s

MicUp enforces distributed multi-instance rate limits via the `rate_limits` table in Aurora DSQL (PostgreSQL 16 locally) on brute-force-sensitive scopes, and per-instance in-memory rate limits on high-frequency show traffic (`refresh`, `join`, `request`) to avoid unnecessary DSQL WriteDPUs and OCC contention on shared venue NAT IPs:

Each scope is a separate bucket. "Client" is the CloudFront viewer address on
origin-verified requests and the API Gateway `sourceIp` otherwise (see
[Origin verification](#origin-verification-tasks-h1)); IPv6 clients are
bucketed per `/64`.

| Scope | Backing | Routes | Limit | Key |
| --- | --- | --- | --- | --- |
| `auth` | DSQL | register, login, forgot/reset password, email-verification request, passkey register/login options and verify | 10/min (`AUTH_RATE_LIMIT_PER_MINUTE`) | client |
| `refresh` | in-memory | `POST /api/v1/auth/refresh` | 30/min | client |
| `invite` | DSQL | create and resend invitations, invitation preview and accept | 10/min (`AUTH_RATE_LIMIT_PER_MINUTE`) | client |
| `join` | in-memory | `GET /api/v1/join/{code}` | 60/min | client |
| `request` | in-memory | `POST /api/v1/events/{id}/requests`, `PATCH /api/v1/events/{id}/requests/{requestID}/song` | 12/min (`PUBLIC_REQUEST_LIMIT_PER_MINUTE`) | event + client |
| `kiosk-pin` | DSQL | `POST /api/v1/events/{id}/kiosk/verify-pin` | 10/min | event (all clients) |
| `account` | DSQL | `PATCH /api/v1/auth/me`, `POST /api/v1/auth/reauth/passkey/options` and `verify` | 10/min (`AUTH_RATE_LIMIT_PER_MINUTE`) | signed-in user |

`GET /api/v1/auth/me`, `logout`, favorites, and queue polling are not rate limited.

### Investigating HTTP 429 (Too Many Requests)

1. Filter API logs (`/aws/lambda/micup-production-api`) for `"status": 429` or `"rate limit exceeded"`.
2. Inspect the caller IP and requested path. Responses include standard rate limit headers:
   - `RateLimit-Limit`: Configured threshold (10, 12, 30, or 60).
   - `RateLimit-Remaining`: Remaining request allowance (0 when limited).
   - `Retry-After`: Seconds until the 1-minute window resets.
3. Check the `rate_limits` table:
   - Key format (`bucket_key`): `rl#<scope>#<key>#<epoch_minute>`; `request` keys are `<event_id>|<client>`, `kiosk-pin` keys are the event ID.
   - Rows record `expires_at` (`TIMESTAMPTZ`) for window expiration.
4. **Fallback Mode**: If PostgreSQL / Aurora DSQL is unreachable, the rate limiter automatically falls back to an in-memory token bucket and logs a warning (`falling back to in-memory`). Legitimate traffic is not dropped due to datastore outages.

### Tuning Limits for High-Density Venues

If a high-density venue operates all singer devices through a single shared NAT/Wi-Fi router IP and legitimate patrons encounter 429s during peak submission rushes:
1. Update Lambda environment variables in OpenTofu (`infra/lambda.tf` / `infra/variables.tf`) or Lambda runtime configuration:
   - `AUTH_RATE_LIMIT_PER_MINUTE`: default `10`
   - `PUBLIC_REQUEST_LIMIT_PER_MINUTE`: default `12`
2. Apply changes via normal deployment flow (`tofu apply`).

### Developer-Key Scope Rollout

`DEVELOPER_KEY_SCOPE_MODE` controls route-level authorization for `mk_live_`
keys. It defaults to `enforce`, where missing scopes return structured
`403 insufficient_scope` responses. Set the OpenTofu variable
`developer_key_scope_mode` to `report` when auditing an established deployment;
report mode logs missing scopes without including tokens or key prefixes and
preserves access. Pre-A6 records without a scope-version marker (including
empty-scope records) are grandfathered with full access so they can be migrated
deliberately.

## Token signing keys (TASKS L1)

`AUTH_SECRET` never signs anything directly. `internal/tokenkey` derives one
HKDF-SHA256 subkey per token family (info labels `micup.live/token/<family>/v1`:
access, deletion-recovery, email-verification, password-reset, reauth,
queue-cancel, queue-edit), so a token for one purpose cannot verify as another.
A missing or short secret fails closed: `NewAuthHandler` refuses to start, and
queue tokens are neither issued nor accepted. The hardcoded queue fallback
secret is gone.

Rollout of the subkeys (TASKS R5) needs no secret change:

- Access tokens (15 minutes) signed with the raw secret stop verifying at
  deploy. The SPA's next API call gets a 401, refreshes with its `micup_refresh`
  cookie (refresh tokens are opaque random values, unaffected), and retries.
  Player connections that pasted an access token reconnect.
- Singer cancel/edit tokens, email-verification links, password-reset links,
  and deletion-recovery tokens signed with the raw secret keep verifying until
  `tokenkey.LegacyAcceptedUntil` (2027-01-15 UTC). New tokens always use the
  subkeys. Remove the legacy path after that date (TASKS R5 follow-up).
- Rotating `AUTH_SECRET` still invalidates every token family at once.

## Credential changes (TASKS M3)

`PATCH /api/v1/auth/me` with a new email or password needs re-authentication:
`current_password`, or a `reauth_token` from `POST /api/v1/auth/reauth/passkey/options`
then `verify` (the only option for passkey-only accounts). Without it the API
returns 403 with `code: "reauth_required"` and logs `credential change refused`.
A successful change rotates `auth_epoch`, which signs out every other device
and refresh token, and re-issues the caller's session (logged as `credentials
changed; other sessions revoked`). Display name, avatar, and host-mode edits
need no proof and keep sessions. An account with neither a password nor a
passkey sets a password through "Forgot password".

## Password-reset authentication epochs

Password resets use a conditional update on the existing user record: matching
user ID, email, and prior `auth_epoch` are required to replace `password_hash`
and `auth_epoch` together. A successful reset invalidates all earlier reset links
and bearer access/refresh sessions for that account. Passkeys, developer keys,
and OpenKJ credentials remain separate authorities. Revoked refresh records
remain unusable and carry an `expires_at` timestamp in `auth_sessions`; no
session scan or new table is required.

The epoch is an additive optional attribute on users and refresh sessions and an
optional signed claim on access/reset tokens. Missing epochs on existing records
and tokens mean the empty epoch. These accounts retain their existing sessions
until their first reset. New profile and email writes condition on the epoch so
an in-flight snapshot cannot undo reset authority. New sessions issued from a
snapshot taken before reset carry the old epoch and cannot authenticate.

Release all authentication readers and user writers together. Mixed old/new
writers can drop the epoch, and old middleware ignores revocation. After an
account has reset, rollback to code without epoch support is unsafe. Roll back
only to an epoch-aware revision or forward-fix. Do not remove epochs or restore
pre-reset authentication data to regain compatibility; that would restore revoked
authority. M9 still owns a release/data recovery rehearsal; this is a code and
compatibility boundary, not evidence of a deployment drill.

A reset replay or expired/identity-mismatched link returns HTTP 400. A storage
failure returns HTTP 500. Retrying after a definitively failed commit preserves
reset authority; after an ambiguous response, the first attempt may have committed
and a retry may return 400. Sign in with the proposed new password or request a
fresh reset link. The reset-email request always returns a neutral response for
valid email input, including unknown accounts and delivery failures; inspect
application/email logs for delivery failures. Do not interpret HTTP 200 as proof
of delivery.


## Event settings snapshot versions

Event snapshot updates compare both `queue_version` and `metadata_version`, and
reject an in-progress clearing restart. Every successful snapshot write advances
`metadata_version`. Queue-visible settings/status changes also advance the public
queue version; private OpenKJ key rotation preserves its existing no-poll-bump
behavior. Nonempty rotation transitions check and advance the same metadata
version in the transaction that updates request placement and queue version.
Queue-only and specialized restart commands still fence snapshots through their
queue-version changes. No additional table, service, or normal-success read is
needed; a rejected conditional write reads the current event to report the conflict.

The internal metadata version is optional on old event records and defaults to
zero, so no bulk backfill is required. It is omitted from host/public JSON and
is not a browser/developer precondition. Deploy all event snapshot writers and
rotation transactions together. Old unconditional writers can still overwrite
newer state, so rollback must retain this conditional boundary. Keep metadata
versions when restoring event data. A production migration/rollback drill remains
M9; local legacy-record tests are not evidence of that drill.

A stale server snapshot returns HTTP 409 with `queue_version_conflict` and
`X-Queue-Version`, including expected/current public queue versions. Private
metadata changes can cause a conflict even when those public versions are equal.
Reload event/queue state and submit only the fields/action the host still intends;
do not blindly replay a cached whole event. Storage errors return failure, and
conditional conflicts do not run subsequent retention work. These endpoints do
not gain an idempotency/replay guarantee. Multi-step retention and clearing restart
retain their existing partial-failure/recovery behavior; a failure after an event
commit does not imply that the event commit rolled back.

## Songbook collaboration rollout and rollback

1. **Additive storage first:** Apply `infra/dsql.tf` and run `cmd/pg-migrate` (`internal/store/postgres/migrations/0001_initial.sql`, which runs DDL one statement at a time with `ASYNC` indexes in DSQL mode) to ensure `songbook_grants` and `songbook_invitations` exist before deploying application code that reads or writes them. Existing songbooks and events require no backfill; missing `permissions`, `deletion_confirmed`, and `detached_songbook_name` fields default to legacy owner-only behavior.
2. **Deploy API, workers, and web together:** Deploy the Go API, background workers, API Gateway routes (`infra/api-routes.json`), and Preact bundle together so every writer, OpenKJ action, compatibility queue route, and account/songbook deletion cascade enforces cross-owner boundaries before invitations are sent.
3. **Rollback preserving existing shared shows and grants:**
   - Do **not** drop `songbook_grants` or `songbook_invitations` during rollback; keep both tables intact so accepted grants and detached-event metadata are preserved.
   - To halt new invitations without disrupting active collaborator shows, disable or remove only the `POST /api/v1/songbooks/{id}/invitations` and `POST /api/v1/songbook-invitations/accept` gateway routes (or revert to a forward-fix build that disables invitation creation while retaining cross-owner event/queue/deletion support).
   - Avoid rolling back to pre-collaboration code once cross-owner events exist, because older `DeleteAccount` and songbook compatibility queue routes assume `event.owner_id == songbook.owner_id`. If an interrupted songbook deletion leaves `deleting = true` and `deletion_confirmed = true`, re-issuing `DELETE /api/v1/songbooks/{id}` as the owner resumes cleanup idempotently.
