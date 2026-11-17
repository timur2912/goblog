ifneq (,$(wildcard .env))
include .env
export
endif

.PHONY: proto-lint proto-generate proto db-up redis-up infra-up db-down db-status db-logs redis-logs run docker-up docker-down docker-logs loadtest loadtest-down

proto-lint:
	buf lint

proto-generate:
	buf generate

proto: proto-lint proto-generate

db-up:
	docker compose up -d --wait postgres

redis-up:
	docker compose up -d --wait redis

infra-up:
	docker compose up -d --wait postgres redis

db-down:
	docker compose down

db-status:
	docker compose ps

db-logs:
	docker compose logs -f postgres

redis-logs:
	docker compose logs -f redis

run: infra-up
	go run ./cmd/server

docker-up:
	docker compose up --build -d --wait

docker-down:
	docker compose down

docker-logs:
	docker compose logs -f

loadtest:
	sh loadtest/run.sh

loadtest-down:
	docker compose -f loadtest/compose.yaml down
