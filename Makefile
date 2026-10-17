ifneq (,$(wildcard .env))
include .env
export
endif

.PHONY: proto-lint proto-generate proto db-up db-down db-status db-logs run

proto-lint:
	buf lint

proto-generate:
	buf generate

proto: proto-lint proto-generate

db-up:
	docker compose up -d --wait postgres

db-down:
	docker compose down

db-status:
	docker compose ps

db-logs:
	docker compose logs -f postgres

run: db-up
	go run ./cmd/server
