COMPOSE = docker compose --project-directory . -f deploy/docker-compose.yml

.PHONY: up down migrate test lint seed build

up:
	$(COMPOSE) up --build --wait --wait-timeout 120

down:
	$(COMPOSE) down

migrate:
	$(COMPOSE) up --wait db
	$(COMPOSE) run --rm migrate

test:
	cd api && go test ./...
	npm --prefix web test

lint:
	cd api && golangci-lint run
	npm --prefix web run lint

seed:
	@echo No seed data is required for Step 0.

build:
	cd api && go build ./...
	npm --prefix web run build
