COMPOSE ?= docker compose
LOCAL = $(COMPOSE) --env-file .env --env-file .env.roles -f compose.yaml

.PHONY: setup up down build logs ps watch dev-frontend dev-backend \
	lint-frontend lint-backend test-frontend test-backend \
	db-init migrate-up migrate-down migrate-status check-supabase-db \
	test-db test-db-pg17 test-db-pg18 test-db-all setup-browser test-browser-all

setup:
	@set -eu; umask 077; set -C; \
	if [ ! -e .env ] && [ ! -L .env ]; then \
		password=$$(openssl rand -hex 32); \
		while IFS= read -r line; do case "$$line" in DB_PASSWORD=) line="DB_PASSWORD=$$password";; esac; printf '%s\n' "$$line"; done < .env.example > .env; \
	fi; \
	if [ ! -e .env.roles ] && [ ! -L .env.roles ]; then \
		api=$$(openssl rand -hex 32); migrator=$$(openssl rand -hex 32); \
		printf 'DB_API_PASSWORD=%s\nDB_MIGRATOR_PASSWORD=%s\n' "$$api" "$$migrator" > .env.roles; \
	fi; \
	for file in frontend/.env backend/.env; do \
		if [ ! -e "$$file" ] && [ ! -L "$$file" ]; then cp -n "$$file.example" "$$file"; fi; \
	done

up: setup
	$(LOCAL) up --detach --build --wait

db-init: setup
	$(LOCAL) up -d --wait db
	$(LOCAL) run --rm --no-deps -T db-init

down:
	$(LOCAL) down

build:
	$(LOCAL) build

logs:
	$(LOCAL) logs --follow

ps:
	$(LOCAL) ps

watch:
	$(LOCAL) watch --no-up

dev-frontend:
	npm --prefix frontend run dev

dev-backend: setup
	@export DB_USER=leadbass_api DB_PASSWORD="$$(sed -n 's/^DB_API_PASSWORD=//p' .env.roles)"; cd backend && go run ./cmd/api

lint-frontend:
	npm --prefix frontend run lint

lint-backend:
	cd backend && go vet ./...

test-frontend:
	npm --prefix frontend test

test-backend:
	cd backend && go test ./...

migrate-up migrate-down migrate-status:
	$(LOCAL) build backend
	$(LOCAL) run --rm --no-deps -T -e ALLOW_LOCAL_DOWN migrate $(@:migrate-%=%)

test-db: test-db-pg18

test-db-pg17 test-db-pg18:
	sh backend/scripts/test-db.sh $(@:test-db-pg%=%)

test-db-all: test-db-pg17 test-db-pg18

setup-browser:
	npm --prefix tests/browser ci --include=dev --no-audit --no-fund
	PLAYWRIGHT_BROWSERS_PATH=0 npm --prefix tests/browser run install-browser

test-browser-all:
	PROGRESS_BROWSER=1 $(MAKE) -j1 test-db-all

check-supabase-db:
	$(COMPOSE) -f compose.supabase.yaml run --build --rm -T supabase-backend go run ./cmd/check-supabase-db
