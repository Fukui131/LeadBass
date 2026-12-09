COMPOSE ?= docker compose

.PHONY: setup up down build logs ps watch dev-frontend dev-backend \
	lint-frontend lint-backend test-frontend test-backend \
	migrate-up migrate-down migrate-status check-supabase-db

setup:
	@for file in .env frontend/.env backend/.env; do \
		if [ ! -e "$$file" ] && [ ! -L "$$file" ]; then \
			cp -n "$$file.example" "$$file" || exit 1; \
		fi; \
	done

up:
	$(COMPOSE) up --detach --build --wait

down:
	$(COMPOSE) down

build:
	$(COMPOSE) build

logs:
	$(COMPOSE) logs --follow

ps:
	$(COMPOSE) ps

watch:
	$(COMPOSE) watch --no-up

dev-frontend:
	npm --prefix frontend run dev

dev-backend:
	cd backend && go run ./cmd/api

lint-frontend:
	npm --prefix frontend run lint

lint-backend:
	cd backend && go vet ./...

test-frontend:
	npm --prefix frontend test

test-backend:
	cd backend && go test ./...

migrate-up migrate-down migrate-status:
	$(COMPOSE) run --rm -T backend go run ./cmd/migrate $(@:migrate-%=%)

check-supabase-db:
	$(COMPOSE) -f compose.supabase.yaml run --build --rm -T supabase-backend go run ./cmd/check-supabase-db
