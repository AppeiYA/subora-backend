.PHONY: run test test-unit test-integration migrate-up migrate-down build docker-build docker-up docker-down docker-logs

MIGRATE_DATABASE_URL ?= postgres://postgres:postgres@localhost:5432/subora?sslmode=disable

run:
	go run ./cmd/api

test:
	go vet ./...
	go test ./...

test-unit:
	go test -short ./...

test-integration:
	go test -count=1 ./tests/...

build:
	go build -o bin/api ./cmd/api

migrate-up:
	go run ./cmd/migrate -path migrations -database "$(MIGRATE_DATABASE_URL)" up

migrate-down:
	go run ./cmd/migrate -path migrations -database "$(MIGRATE_DATABASE_URL)" down

docker-build:
	docker compose build

docker-up:
	docker compose up -d --build

docker-down:
	docker compose down

docker-logs:
	docker compose logs -f api
