-include .env

LOCAL_DATABASE_URL := postgres://btw:btw@localhost:5432/btw_memo?sslmode=disable
DATABASE_URL ?= $(LOCAL_DATABASE_URL)
LOCAL_TEST_DATABASE_URL := postgres://btw:btw@localhost:5432/btw_memo_test?sslmode=disable
TEST_DATABASE_URL ?= $(LOCAL_TEST_DATABASE_URL)

ifdef PORT
export PORT
endif

.PHONY: db-up db-down db-reset db-psql db-migrate db-migrate-status sqlc gen-api backend-dev frontend-dev dev test-db check

db-up:
	docker compose up -d --wait

db-down:
	docker compose down

db-reset:
	docker compose down -v
	docker compose up -d --wait

db-psql:
	docker compose exec postgres psql -U btw -d btw_memo

db-migrate: db-up
	cd backend && DATABASE_URL="$(DATABASE_URL)" DIRECT_DATABASE_URL="$(DIRECT_DATABASE_URL)" go run ./cmd/migrate up
	@if [ -z "$(DIRECT_DATABASE_URL)" ] && [ "$(DATABASE_URL)" = "$(LOCAL_DATABASE_URL)" ]; then \
		bash -euo pipefail -c ' \
			tmp_schema="$$(mktemp)"; \
			trap "rm -f \"$$tmp_schema\"" EXIT; \
			docker compose exec -T postgres pg_dump \
				--schema-only --no-owner --no-privileges \
				--exclude-table=goose_db_version --exclude-table=goose_db_version_id_seq \
				-U btw -d btw_memo \
				| grep -Ev "^\\\\(un)?restrict " > "$$tmp_schema"; \
			mv "$$tmp_schema" backend/db/schema.sql'; \
	fi

db-migrate-status: db-up
	cd backend && DATABASE_URL="$(DATABASE_URL)" DIRECT_DATABASE_URL="$(DIRECT_DATABASE_URL)" go run ./cmd/migrate status

sqlc:
	cd backend && sqlc generate

gen-api:
	mkdir -p backend/internal/handler/apigen frontend/src/lib/api
	cd backend && oapi-codegen -config oapi-codegen.yaml ../api/openapi.yaml
	pnpm --dir frontend gen:api

backend-dev: db-up
	DATABASE_URL="$(DATABASE_URL)" $(MAKE) -C backend dev

frontend-dev:
	pnpm --dir frontend dev

dev: db-up
	@set -e; \
	(cd backend && DATABASE_URL="$(DATABASE_URL)" exec air -c .air.toml) & backend_pid=$$!; \
	(cd frontend && exec pnpm dev) & frontend_pid=$$!; \
	cleanup() { \
		trap - INT TERM EXIT; \
		kill -TERM "$$backend_pid" "$$frontend_pid" 2>/dev/null || true; \
		wait "$$backend_pid" "$$frontend_pid" 2>/dev/null || true; \
	}; \
	trap cleanup INT TERM EXIT; \
	while kill -0 "$$backend_pid" 2>/dev/null && kill -0 "$$frontend_pid" 2>/dev/null; do \
		sleep 0.5; \
	done; \
	exit_code=0; \
	if ! kill -0 "$$backend_pid" 2>/dev/null; then \
		wait "$$backend_pid" || exit_code=$$?; \
	else \
		wait "$$frontend_pid" || exit_code=$$?; \
	fi; \
	exit "$$exit_code"

test-db: db-up
	@if [ "$(TEST_DATABASE_URL)" = "$(LOCAL_TEST_DATABASE_URL)" ]; then \
		exists="$$(docker compose exec -T postgres psql -U btw -d btw_memo -tAc "SELECT 1 FROM pg_database WHERE datname = 'btw_memo_test'")"; \
		if [ "$$exists" != "1" ]; then \
			docker compose exec -T postgres psql -U btw -d btw_memo -c "CREATE DATABASE btw_memo_test"; \
		fi; \
	fi
	cd backend && TEST_DATABASE_URL="$(TEST_DATABASE_URL)" go test -p 1 -count=1 ./...

check:
	$(MAKE) -C backend check
	pnpm --dir frontend check
	pnpm --dir frontend typecheck
	pnpm --dir frontend test:unit
