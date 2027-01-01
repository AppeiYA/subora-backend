# BUILD
FROM golang:1.26-alpine AS build

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -o /out/api ./cmd/api \
    && CGO_ENABLED=0 GOOS=linux go build -trimpath -o /out/migrate ./cmd/migrate

# RUNTIME
FROM alpine:3.22 AS runtime

RUN apk add --no-cache ca-certificates tzdata \
    && addgroup -S app \
    && adduser -S -G app app

WORKDIR /app

COPY --from=build --chown=app:app /out/api ./api
COPY --from=build --chown=app:app /out/migrate ./migrate
COPY --chown=app:app migrations ./migrations

USER app

EXPOSE 8000

# Use the same port resolution as the app: SERVER_PORT, then PORT, then 8000.
HEALTHCHECK --interval=30s \
    --timeout=5s \
    --retries=3 \
    CMD sh -c 'port="${SERVER_PORT:-${PORT:-8000}}"; port="${port#:}"; wget -q -O /dev/null "http://localhost:${port}/api/healthz" || exit 1'

# The API is the default command. Platforms can override it with /app/migrate
# to run migrations, for example: /app/migrate -path /app/migrations up.
CMD ["./api"]
