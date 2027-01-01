# Subora Backend

Backend for Subora. Subora manages free trials and subscriptions. Users pay
for their own online virtual cards (Vibed Cards API, USDC on Solana) and
top-ups with customer payment orders. Cards are issued frozen and stay frozen
until the user unfreezes one for a charge.

## Modules

| Module | State |
| --- | --- |
| `identity` | Register, login, refresh, logout and me. JWT access tokens and rotating refresh sessions in Redis. No invitations or roles. |
| `subscription` | Create and list subscriptions, and attach an owned card with `PUT /subscriptions/{id}/card`. |
| `card` | Online cards through the Vibed Cards API: pricing, customer payment orders, top-ups, freeze/unfreeze, reveal, verification codes, transactions, webhooks and sandbox simulation routes outside production. |

Tables: `users`, `subscriptions`, `virtual_cards`, `card_orders`, `webhook_events`.

The API never stores or logs card numbers, CVVs, `details_url`, verification
codes or raw webhook bodies.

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
- IDs use the prefixed generator (`usr-...`, `sub-...`, `vcard-...`, `cord-...`).
- Errors and responses use `customerrors` and `response`.
- Provider calls (Vibed) never run inside a database transaction.
- Every POST to Vibed carries an `Idempotency-Key`. Card orders save the key
  before the provider call and reuse it on retry. Freeze and unfreeze derive
  the key from the card state, so a retry after a timeout reuses it too.
- The card module uses Vibed **online** cards only (`card_type: "online"`).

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
| `PUT /subscriptions/{id}/card` | `card_id` | subscription |
| `GET /cards/pricing` | -- | online card issue price, fees and minimum (cents) |
| `POST /cards/orders` | `amount_minor, card_id?` | `{id, status, checkout_url, pay_address, pay_amount, pay_amount_minor, pay_currency, pay_network, expires_at}` |
| `GET /cards/orders/{id}` | -- | `{id, status, card_id?}` (also reconciles with Vibed) |
| `GET /cards` | -- | array of `{id, status, last4, balance_minor}` |
| `GET /cards/{id}` | -- | one card with live balance |
| `POST /cards/{id}/freeze`, `/unfreeze` | -- | card |
| `POST /cards/{id}/reveal` | -- | `{number, cvv, expiry, billing_address}` or `{details_url}` |
| `GET /cards/{id}/codes` | -- | `{codes, wallet_code_status}` |
| `GET /cards/{id}/transactions` | -- | array of card transactions |
| `POST /webhooks/vibed` | raw Vibed event JSON | webhook acknowledgement |

Protected routes use `Authorization: Bearer <access_token>`.

A subscription has the POST fields plus `id`, `status`, `card_id` (when set)
and `created_at`. `billing_cycle` is `monthly` or `yearly`. `currency` is
`USD`. Dates are `YYYY-MM-DD`; timestamps are RFC 3339. `status` starts as
`active`.

Card order notes:

- `POST /cards/orders` without `card_id` buys a new online card. With
  `card_id` it buys a top-up for one of your own cards.
- `amount_minor` is what goes on the card in cents (minimum 5 USD for online
  cards). Vibed computes fees and returns the total in `pay_amount` (decimal
  USD string) and `pay_amount_minor` (cents). No floats are used for money.
- `pay_amount` is a decimal string, not a JSON number, to follow the repo's
  no-float money rule. Vibed returns `pay_amount` as a JSON number; the Vibed
  client converts it to cents with `json.Number`.
- Order `status` uses Vibed payment statuses after creation: `waiting`,
  `paid`, `processing`, `completed`, `failed`, `expired`, `underpaid`.
  `pending` is the local state before Vibed returns a payment ID.
- Every card and order lookup uses our ID and the logged-in user. Provider
  IDs are never accepted from the client; another user's card or order
  answers 404.

### Cards and Vibed

- The server reads prices from `GET /pricing` (`online_card`). Prices are not
  hard-coded.
- Users pay for their own card and top-ups with USDC on Solana through
  Vibed customer payments. Subora does not prepay for them.
- A card is created after `payment.completed` is confirmed with `GetPayment`,
  then frozen. `GET /cards/orders/{id}` also reconciles with Vibed, so a
  missed webhook does not strand a user.
- One card can be attached to a subscription through
  `PUT /subscriptions/{id}/card`. The default guard card is shared by trials.
- `X-Vibed-Signature` (hex HMAC-SHA256 of the raw body) is checked with a
  constant-time compare before parsing. Events are deduplicated by event ID
  in `webhook_events` and marked processed only after the work succeeds.
- Live keys (`vbd_live_`) reject webhook events with `livemode: false`.
- Reveal and codes responses send `Cache-Control: no-store`, are rate limited
  by `RATE_LIMIT_CARD_DETAILS_*`, and are excluded from request logging.

### Sandbox simulation routes

These routes exist only when `APP_ENV` is **not** `production`. They are not
registered at all in production (404):

| Our route | Calls on Vibed |
| --- | --- |
| `POST /api/v1/dev/cards/orders/{id}/pay` | `POST /sandbox/payments/{id}/pay` |
| `POST /api/v1/dev/cards/{id}/transactions` | `POST /sandbox/cards/{id}/transactions` |
| `POST /api/v1/dev/cards/{id}/activate` | `POST /sandbox/cards/{id}/activate` |

They need a login and ownership checks like the other card routes. The route
for `POST /sandbox/reset` is never exposed because it wipes everyone's test
data.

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
docker compose up -d postgres redis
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

The migration command can use the same `DB_HOST`, `DB_PORT`, `DB_USER`,
`DB_PASSWORD`, `DB_NAME`, `DB_SSL_MODE` and optional `DB_CA_CERT` environment
variables as the API. Set these on the hosting platform and run
`/app/migrate -path /app/migrations up` as its release/pre-deploy command.
The Docker image includes this executable; configure it as the release command,
not the API service's start command. The image's default command starts the API.
`DB_SSL_MODE` is commonly `require` for hosted databases; some providers need
`verify-full` with a CA file.

Alternatively, pass a provider connection URL through `MIGRATE_DATABASE_URL`.
Keep it in an environment variable or in your shell only. Do not commit it.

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

The server listens on `:8000` by default. `SERVER_PORT` accepts either a port
such as `8000` or a listen address such as `:8000`; if unset, the server uses
`":" + PORT`, which hosting platforms usually set. The Docker health check
tests the same port. Check it:

```bash
curl http://localhost:8000/api/healthz
```

### 6. Try the flow with curl

```bash
# Register
curl -s -X POST http://localhost:8000/api/v1/auth/register \
  -H "Content-Type: application/json" \
  -d '{"name":"Ada Lovelace","email":"ada@example.com","password":"Password123$"}'

# Log in and copy access_token
curl -s -X POST http://localhost:8000/api/v1/auth/login \
  -H "Content-Type: application/json" \
  -d '{"email":"ada@example.com","password":"Password123$"}'

# Add a subscription
curl -s -X POST http://localhost:8000/api/v1/subscriptions \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer <access_token>" \
  -d '{"name":"Streaming Plan","amount_minor":1999,"currency":"USD","billing_cycle":"monthly","next_billing_date":"2027-01-15","is_trial":false}'

# List subscriptions
curl -s http://localhost:8000/api/v1/subscriptions \
  -H "Authorization: Bearer <access_token>"
```

### 7. Run the tests

Unit tests cover domain validation, the subscription use cases, the card use
cases with the fake provider, config validation and the Vibed client against
`httptest` servers (including timeouts, error mapping and `Retry-After`). They
do not need Docker:

```bash
make test-unit
```

This runs `go test -short ./...`.

Integration tests start Postgres 16 and Redis 7 in containers with
testcontainers-go. They apply the real files in `migrations/`, drive the real
router and middleware through `httptest`, test the real Postgres and Redis
adapters, and run the real Vibed client against a fake Vibed HTTP server. They
cover card orders, sandbox routes, production route absence, webhooks (bad
signature, repeated event, another user's card, freeze after issue) and
provider timeouts. Docker must be running. On Windows, enable Docker Desktop's
WSL integration for your Ubuntu distribution, as in step 1.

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

## Docker

### Run the full stack

The image contains both the API (`/app/api`) and the migration tool
(`/app/migrate`) plus the migrations in `/app/migrations`.

1. Copy the environment file and fill in the required values:

```bash
cp .env.example .env
```

Set `JWT_SECRET`, `VIBED_API_KEY` and `VIBED_WEBHOOK_SECRET` in `.env`. In
Compose the container host names for Postgres and Redis are set automatically,
so `DB_HOST` and `REDIS_HOST` in `.env` do not matter for the containers.

2. Build the image and start everything:

```bash
docker compose up -d --build
docker compose ps
```

Compose starts four services in order:

- `postgres` - Postgres 16 on port 5432.
- `redis` - Redis 7 on port 6379.
- `migrate` - runs `/app/migrate -path /app/migrations up` once and exits.
  It must finish with code 0 before the API starts.
- `api` - the API on `http://localhost:8000` (change the host port with
  `API_PORT` in `.env`). It waits for the health checks of Postgres and Redis
  and for the migration step.

3. Check the API:

```bash
curl http://localhost:8000/api/healthz
```

The API container has a health check on the same endpoint. To see logs or stop:

```bash
docker compose logs -f api
docker compose down
```

`docker compose down` keeps the database and Redis data in named volumes.
Use `docker compose down -v` to delete the data too.

To run a migration by hand in the stack (for example a rollback by one step):

```bash
docker compose run --rm migrate -path /app/migrations down
```

### Run only the image

```bash
docker build -t subora-backend .
docker run --rm -p 8000:8000 --env-file .env subora-backend
```

The container expects PostgreSQL and Redis to be reachable from the container
network (`DB_HOST` and `REDIS_HOST` must point to them). To run migrations
with the same image:

```bash
docker run --rm --env-file .env subora-backend \
  ./migrate -path /app/migrations up
```

Make targets: `make docker-up`, `make docker-down`, `make docker-logs`,
`make docker-build`.

## Configuration

All config comes from environment variables. See `.env.example` for the full
list. Required values: `DB_HOST`, `DB_USER`, `DB_PASSWORD`, `DB_NAME`,
`REDIS_HOST`, `REDIS_PORT`, `JWT_SECRET`, `VIBED_API_KEY`,
`VIBED_WEBHOOK_SECRET`.

CORS allows the origin in `FRONTEND_BASE_URL`. The default is
`http://localhost:5173`.

### Vibed keys and secrets

The same code and the same Vibed endpoints (`VIBED_BASE_URL`, default
`https://vibed.cards/api/v1`) are used in every environment. Only the key
differs:

| `APP_ENV` | Required key |
| --- | --- |
| `development`, `test`, `staging` | `vbd_test_` (sandbox) |
| `production` | `vbd_live_` (real money) |

The app refuses to start when `VIBED_API_KEY` is missing or has the wrong
prefix. Never print, log or commit a key. `VIBED_WEBHOOK_SECRET` is required
for webhook signature checks. `VIBED_REQUEST_TIMEOUT` defaults to `10s`.

### Try the sandbox flow

With the API running with a `vbd_test_` key and `APP_ENV` other than
`production`:

```bash
BASE_URL=http://localhost:8000 ./scripts/sandbox_flow.sh
```

The script registers a user, creates an order, pays it with
`POST /dev/cards/orders/{id}/pay`, freezes the card, then sends an approved
purchase with `POST /dev/cards/{id}/transactions`. It prints whether the
frozen card declined. Do not assume the result: run it with a real sandbox
key and read the report.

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

## Notes and limits

- Standard cards, Apple Pay / Google Pay and Subora's own fee are not built.
  Only Vibed online cards are used.
- There is no worker, telemetry stack, S3, email or analytics.
- Webhook `card.transaction` and top-up events are acknowledged; customer
  top-ups made with `POST /payments` arrive as `payment.completed`. Card
  transactions are read live from Vibed with `GET /cards/{id}/transactions`.
- The frozen-card decline behavior of the real Vibed sandbox is not assumed;
  run `scripts/sandbox_flow.sh` with a `vbd_test_` key to see the result.
