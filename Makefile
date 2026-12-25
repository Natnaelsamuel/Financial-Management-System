COMPOSE = docker compose --project-directory . -f deploy/docker-compose.yml

.PHONY: up down migrate migrate-version test lint seed build

up:
	$(COMPOSE) up --build --wait --wait-timeout 120

down:
	$(COMPOSE) down

migrate:
	$(COMPOSE) up --wait db
	$(COMPOSE) run --rm migrate

migrate-version:
	@$(COMPOSE) exec -T db sh -s < deploy/postgres/migration-version.sh

test:
	cd api && go test -p 1 -count=1 ./...
	npm --prefix web test

lint:
	cd api && golangci-lint run
	npm --prefix web run lint

seed:
	@echo No seed data is required for Step 0.

build:
	cd api && go build ./...
	npm --prefix web run build
