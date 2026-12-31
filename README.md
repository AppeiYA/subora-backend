# Subora Backend

Backend scaffold for Subora. Subora manages free trials and subscriptions. Each
subscription can have its own virtual card (Vibed Cards API, funded with USDC
on Solana) that stays frozen until the user wants a charge to go through.

This scaffold has the identity flow, a working subscription reference slice and
the card domain, ports and migration. It has no card endpoints yet.

## What is in the scaffold

| Module | State |
| --- | --- |
| `identity` | Register, login, refresh, logout and me. JWT access tokens and rotating refresh sessions in Redis. No invitations or roles. |
| `subscription` | Domain, ports, migration, Postgres adapter and HTTP adapter. Create and list work end to end. |
| `card` | Domain, ports, migration and a fake in-memory `CardProvider`. No real Vibed client and no HTTP endpoints yet. |

Tables: `users`, `subscriptions`, `virtual_cards`, `webhook_events`.

The scaffold never stores or logs card numbers, CVVs or one-time codes.

## Tech stack

- Go 1.26
- Gin, sqlx and PostgreSQL (`lib/pq`)
- Redis (refresh sessions and rate limiting)
- golang-migrate (plain SQL, up and down)

## Architecture

```
cmd/api/main.go
internal/
  app.go              # composition root
  router.go           # route table, /api/healthz, docs, CORS, body limit
  identity.go         # a.buildIdentity()
  subscription.go     # a.buildSubscription()
  card.go             # a.buildCard()
  identity/  subscription/  card/
    domain/
    ports/in/         # one use case interface per file, plus PortIn
    ports/out/
    usecase/          # one use case per file, Execute(ctx, cmd)
    adapters/in/http/
    adapters/out/postgres/models/
    mocks/
    module.go
  shared/
    domain/           # Email, Money (int64 minor units + USD)
    infrastructure/   # config, db, errors, response, logger, generator,
                      # hasher, authcontext, redis, ratelimit, server
migrations/
docs/                 # OpenAPI spec embedded for Scalar at /api/v1/docs
```

Rules the code follows:

- Domain and use cases import no framework, database or HTTP client packages.
  The shared errors package is allowed.
- Adapters never import `database/sql`, `sqlx` or a driver. They receive
  `db.Repository` and call `Executor(ctx)`. `shared/infrastructure/db` owns
  `DB`, `Connect`, `Executor`, `Repository`, `TransactionManager`,
  `IsUniqueViolation` and `IsNotFound`.
- Use cases that write more than one thing use a `TransactionManager` port
  (`WithinTransaction`). No transaction is held open during an external API
  call.
- Domain types have private fields, validating constructors and typed errors.
- Money is `int64` minor units with a currency. Only `USD` is accepted. No
  floats.
- IDs use the prefixed generator (`usr-...`, `sub-...`, `vcard-...`).
- Errors and responses use `customerrors` and `response`.

## API

Base path: `/api/v1`. Every response has the shape
`{success, message, data}`. Errors have `success: false` and a `message`, and
may add `error` and `details[{field, message}]`.

| Method and path | Body | `data` |
| --- | --- | --- |
| `POST /auth/register` | `name, email, password` | `{id, name, email}` |
| `POST /auth/login` | `email, password` | `{access_token, refresh_token}` |
| `POST /auth/refresh` | `refresh_token` | `{access_token, refresh_token}` |
| `POST /auth/logout` | `refresh_token` | none |
| `GET /auth/me` | -- | `{id, name, email}` |
| `GET /subscriptions` | -- | array of subscriptions |
| `POST /subscriptions` | `name, amount_minor, currency, billing_cycle, next_billing_date, is_trial` | subscription |

Protected routes use `Authorization: Bearer <access_token>`.

A subscription has the POST fields plus `id`, `status`, `created_at`.
`billing_cycle` is `monthly` or `yearly`. `currency` is `USD`. Dates are
`YYYY-MM-DD`; timestamps are RFC 3339. `status` starts as `active`.

Health check: `GET /api/healthz`.
API reference: `GET /api/v1/docs` (Scalar) and `GET /api/v1/openapi.yaml`.

## Local setup on Windows with WSL

These steps use WSL 2 with Ubuntu. Run all commands inside the Ubuntu terminal.

### 1. Install the tools

```bash
sudo apt update
sudo apt install -y docker.io docker-compose-plugin make curl git
```

Install Go 1.26 or newer from https://go.dev/dl/ (Linux amd64 tarball), then
add it to your PATH:

```bash
sudo rm -rf /usr/local/go
sudo tar -C /usr/local -xzf go1.26.0.linux-amd64.tar.gz
echo 'export PATH=$PATH:/usr/local/go/bin' >> ~/.bashrc
source ~/.bashrc
go version
```

On Windows, install Docker Desktop and enable the WSL 2 integration for your
Ubuntu distribution (Settings → Resources → WSL Integration). Then
`docker` works inside WSL.

If you keep the project on the Windows drive (`/mnt/c/...`), file access is
slower. For faster builds, keep it in the Linux home folder, for example
`~/projects/subora-backend`.

### 2. Start PostgreSQL and Redis

```bash
docker compose up -d
docker compose ps
```

This starts Postgres on `localhost:5432` (user `postgres`, password
`postgres`, database `subora`) and Redis on `localhost:6379`.

### 3. Configure the environment

```bash
cp .env.example .env
```

Edit `.env`. Set a random `JWT_SECRET` of at least 32 characters:

```bash
openssl rand -hex 32
```

Secrets stay in `.env` on the server. Never commit `.env` or put secrets in
the frontend.

### 4. Run the migrations

```bash
make migrate-up
```

To roll back the last migration:

```bash
make migrate-down
```

The default `MIGRATE_DATABASE_URL` matches `docker-compose.yml`. Override it if
your database differs:

```bash
make migrate-up MIGRATE_DATABASE_URL="postgres://user:pass@localhost:5432/subora?sslmode=disable"
```

#### Migrations against a hosted database

Use the connection URL from your hosting provider and enable TLS. Most hosted
PostgreSQL providers need `sslmode=require` (some need `verify-full` with a CA
file). Keep the URL in an environment variable or in your shell only. Do not
commit it.

```bash
export MIGRATE_DATABASE_URL="postgres://USER:PASSWORD@HOST:5432/DBNAME?sslmode=require"
make migrate-up
```

If the password has special characters such as `@`, `:`, `/` or `#`, URL-encode
them first. To roll back one migration on a hosted database, run
`make migrate-down` with the same variable. To check the current version:

```bash
go run ./cmd/migrate -path migrations -database "$MIGRATE_DATABASE_URL" version
```

Run migrations before you start the new API version. Providers such as Render,
Railway and Fly.io can run a one-off command with the same variable. The app
itself does not run migrations on start.

### 5. Run the API

```bash
make run
```

The server listens on `:8080` by default. If `SERVER_PORT` is unset, it uses
`":" + PORT`, which hosting platforms usually set. The Docker health check
tests the same port. Check it:

```bash
curl http://localhost:8080/api/healthz
```

### 6. Try the flow with curl

```bash
# Register
curl -s -X POST http://localhost:8080/api/v1/auth/register \
  -H "Content-Type: application/json" \
  -d '{"name":"Ada Lovelace","email":"ada@example.com","password":"Password123$"}'

# Log in and copy access_token
curl -s -X POST http://localhost:8080/api/v1/auth/login \
  -H "Content-Type: application/json" \
  -d '{"email":"ada@example.com","password":"Password123$"}'

# Add a subscription
curl -s -X POST http://localhost:8080/api/v1/subscriptions \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer <access_token>" \
  -d '{"name":"Streaming Plan","amount_minor":1999,"currency":"USD","billing_cycle":"monthly","next_billing_date":"2027-01-15","is_trial":false}'

# List subscriptions
curl -s http://localhost:8080/api/v1/subscriptions \
  -H "Authorization: Bearer <access_token>"
```

### 7. Run the tests

Unit tests cover domain validation and the subscription use cases with mocks.
They do not need Docker:

```bash
make test-unit
```

This runs `go test -short ./...`.

Integration tests start Postgres 16 and Redis 7 in containers with
testcontainers-go. They apply the real files in `migrations/`, drive the real
router and middleware through `httptest`, and test the real Postgres and Redis
adapters. Docker must be running. On Windows, enable Docker Desktop's WSL
integration for your Ubuntu distribution, as in step 1.

```bash
make test-integration
```

This runs `go test -count=1 ./tests/...`. The containers start once per
package in `TestMain` and stop when the tests finish. Integration tests skip
when `-short` is used.

Run everything (vet, unit tests and integration tests):

```bash
make test
```

CI in `.github/workflows/ci.yml` runs `go vet ./...` and `go test ./...` on
every push and pull request.

## Docker image

```bash
docker build -t subora-backend .
docker run --rm -p 8080:8080 --env-file .env subora-backend
```

The container expects PostgreSQL and Redis to be reachable from the container
network (`DB_HOST` and `REDIS_HOST` must point to them).

## Configuration

All config comes from environment variables. See `.env.example` for the full
list. Required values: `DB_HOST`, `DB_USER`, `DB_PASSWORD`, `DB_NAME`,
`REDIS_HOST`, `REDIS_PORT`, `JWT_SECRET`.

CORS allows the origin in `FRONTEND_BASE_URL`. The default is
`http://localhost:5173`.

### Rate limiting behind a hosting proxy

The rate limiter keys on the client IP. Behind a reverse proxy or hosting
platform, the socket IP is the proxy, not the user. Set
`RATE_LIMIT_TRUSTED_PROXIES` to the proxy IPs or CIDRs so Gin reads the real
client IP from `X-Forwarded-For`:

```bash
# One proxy
RATE_LIMIT_TRUSTED_PROXIES=203.0.113.10

# A proxy range
RATE_LIMIT_TRUSTED_PROXIES=10.0.0.0/8,203.0.113.0/24
```

Never trust all addresses. Do not use `0.0.0.0/0`, `::/0` or `*`. If any client
can set `X-Forwarded-For`, it can bypass the rate limit by sending a new fake
IP on each request. Leave the variable empty when the app is not behind a
proxy. Restart the app after you change it.

The proxy must also overwrite `X-Forwarded-For`, not append to a value sent by
the client. Check your provider's documentation for its proxy IP range.

## Notes and limits of this scaffold

- Card endpoints, use cases and the Postgres card repository are not built
  yet. `card/ports/out/card_provider.go` defines `CardProvider` (`Issue`,
  `TopUp`, `Freeze`, `Unfreeze`, `Get`) and `card/adapters/out/fake` is an
  in-memory fake for local work. The real Vibed client is not written, and no
  Vibed endpoint or field is invented here.
- `webhook_events` exists in the migration only; there is no webhook handler
  yet.
- There is no worker, telemetry stack, S3, email or analytics.
