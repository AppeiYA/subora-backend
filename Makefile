.PHONY: run test migrate-up migrate-down build

MIGRATE_DATABASE_URL ?= postgres://postgres:postgres@localhost:5432/subora?sslmode=disable

run:
	go run ./cmd/api

test:
	go vet ./...
	go test ./...

build:
	go build -o bin/api ./cmd/api

migrate-up:
	go run ./cmd/migrate -path migrations -database "$(MIGRATE_DATABASE_URL)" up

migrate-down:
	go run ./cmd/migrate -path migrations -database "$(MIGRATE_DATABASE_URL)" down
