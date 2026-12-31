# BUILD
FROM golang:1.26-alpine AS build

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 go build -o app ./cmd/api

# API
FROM alpine:3.22 AS api

RUN apk add --no-cache ca-certificates \
    && addgroup -S app \
    && adduser -S -G app app

WORKDIR /app

COPY --from=build --chown=app:app /src/app ./app

USER app

EXPOSE 8080

# Use the same port resolution as the app: SERVER_PORT, then PORT, then 8080.
HEALTHCHECK --interval=30s \
    --timeout=5s \
    --retries=3 \
    CMD sh -c 'port="${SERVER_PORT:-${PORT:-8080}}"; port="${port#:}"; wget -q -O /dev/null "http://localhost:${port}/api/healthz" || exit 1'

ENTRYPOINT ["./app"]
