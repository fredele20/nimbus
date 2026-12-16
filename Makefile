APP_NAME ?= nimbus
ENV_FILE ?= .env

IMAGE_NAME ?= nimbus
IMAGE_TAG ?= local

DEV_COMPOSE = docker compose \
	--env-file "$(ENV_FILE)" \
	-f docker-compose.yml

PROD_COMPOSE = docker compose \
	--env-file .env.production \
	-f docker-compose.prod.yml

LOAD_ENV = set -a; . "./$(ENV_FILE)" || exit 1; set +a;

.PHONY: run run-worker test vet build build-api build-worker tidy \
	up down logs ps postgres-up redis-up \
	docker-build \
	migrate-create migrate-up migrate-down migrate-version \
	prod-up prod-down prod-pull prod-logs prod-ps


# Application

run:
	@$(LOAD_ENV) go run ./cmd/api

run-worker:
	@$(LOAD_ENV) go run ./cmd/worker

test:
	go test ./...

vet:
	go vet ./...

build: build-api build-worker

build-api:
	mkdir -p bin
	go build -o bin/$(APP_NAME)-api ./cmd/api

build-worker:
	mkdir -p bin
	go build -o bin/$(APP_NAME)-worker ./cmd/worker

tidy:
	go mod tidy


# Development infrastructure

up:
	$(DEV_COMPOSE) up -d

down:
	$(DEV_COMPOSE) --profile local-db --profile local-redis down

logs:
	$(DEV_COMPOSE) logs -f

ps:
	$(DEV_COMPOSE) ps

postgres-up:
	$(DEV_COMPOSE) --profile local-db up -d postgres

redis-up:
	$(DEV_COMPOSE) --profile local-redis up -d redis


# Docker image

docker-build:
	docker build -t $(IMAGE_NAME):$(IMAGE_TAG) .


# Database migrations

migrate-create:
	@if [ -z "$(name)" ]; then \
		echo "Usage: make migrate-create name=migration_name"; \
		exit 1; \
	fi
	migrate create -ext sql -dir migrations -seq "$(name)"

migrate-up:
	@$(LOAD_ENV) \
	url="$${DATABASE_DIRECT_URL:-$${DATABASE_URL}}"; \
	if [ -z "$$url" ]; then \
		echo "Database URL is required"; \
		exit 1; \
	fi; \
	migrate -path migrations -database "$$url" up

migrate-down:
	@$(LOAD_ENV) \
	url="$${DATABASE_DIRECT_URL:-$${DATABASE_URL}}"; \
	if [ -z "$$url" ]; then \
		echo "Database URL is required"; \
		exit 1; \
	fi; \
	migrate -path migrations -database "$$url" down 1

migrate-version:
	@$(LOAD_ENV) \
	url="$${DATABASE_DIRECT_URL:-$${DATABASE_URL}}"; \
	if [ -z "$$url" ]; then \
		echo "Database URL is required"; \
		exit 1; \
	fi; \
	migrate -path migrations -database "$$url" version


# Production deployment

prod-pull:
	$(PROD_COMPOSE) pull

prod-up:
	$(PROD_COMPOSE) up -d

prod-down:
	$(PROD_COMPOSE) down

prod-logs:
	$(PROD_COMPOSE) logs -f

prod-ps:
	$(PROD_COMPOSE) ps
