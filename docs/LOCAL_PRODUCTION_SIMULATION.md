# Local development environment

MicUp runs locally against PostgreSQL 16 (`postgres:16-alpine`, container `micup-postgres` on `127.0.0.1:5434`) for Aurora DSQL operational parity and LocalStack (`docker-compose.yml` on `127.0.0.1:4566`) for S3 and classic SES endpoints. Catalog imports and compactions execute inline inside the API process (`catalog.InlineExecutor`), matching the single-Lambda production architecture without SQS queues, background workers, or SAM containers.

## Start the local stack

From `server/`:

```bash
mise install
mise run local:up
mise run local:verify
docker compose ps
```

`local:up` starts both containers, waits for their health checks, lets LocalStack create the `micup-app-local` S3 bucket (with local CORS rules) and SES test identity, then applies the PostgreSQL / Aurora DSQL schema (`internal/store/postgres/migrations/*.sql`) via `cmd/local-bootstrap`.

Start the API and frontend together with:

```bash
mise run dev:all
```

## Production parity boundaries

- LocalStack S3 exercises AWS SDK presigned uploads, inline catalog compilation (`manifest.json` + `search.json.gz`), and S3 asset reads without touching AWS. LocalStack Community does not implement SESv2, so `EMAIL_TRANSPORT=log` keeps application mail local; classic SES remains available for manual CLI tests.
- PostgreSQL 16 (`postgres:16-alpine`) exercises the relational schema, `FOR UPDATE` fencing, and transaction semantics locally and persists data in the `postgres_data` volume, while production runs on Amazon Aurora DSQL with IAM token auth (`aws-sdk-go-v2/feature/dsql/auth`, zero static passwords or VPC) and `ASYNC` index creation. Local PostgreSQL does not reproduce Aurora DSQL's distributed OCC contention or transaction limits; retain the bounded `SQLSTATE 40001` retry and concurrency integration tests in `internal/store/postgres`.
- Production builds cross-compile the single API entrypoint to `linux/arm64` via `mise run build:all` (`dist/lambda.zip`). CloudFront caching, TLS, custom-domain routing, API Gateway throttling, IAM policies, and SSM SecureStrings are outside the local stack.

Never use production credentials in the local env. The defaults use local PostgreSQL credentials (`micup:micup-local-password`) and dummy AWS credentials for LocalStack.

Use `mise run local:down` to stop the stack without deleting state. The explicitly destructive `mise run local:reset` task removes both emulator volumes and recreates them; it never targets AWS.

## PostgreSQL host port

MicUp's local PostgreSQL is published on `127.0.0.1:5434`, not the default 5432, so it never clashes with another project's PostgreSQL (for example bout.day's `jamline-pg16` on 5432). The container itself still listens on 5432.

To use another host port, export `MICUP_PG_PORT` in the shell before running mise tasks (for example `MICUP_PG_PORT=5435 mise run db:up`). `docker-compose.yml` and `DATABASE_URL` both follow it. A value set inside `.mise.local.toml` does not reach the derived `DATABASE_URL`, so prefer the shell export.

If a test stalls, check connectivity first and rerun a focused package with a bounded `-timeout` before launching another full suite. Never use `local:reset` or remove persistent volumes merely to make tests pass.
