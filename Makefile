-include .env

LOCAL_DATABASE_URL := postgres://btw:btw@localhost:5432/btw_memo?sslmode=disable
DATABASE_URL ?= $(LOCAL_DATABASE_URL)

ifdef PORT
export PORT
endif

.PHONY: db-up db-down db-reset db-psql backend-dev frontend-dev dev test-db check

db-up:
	docker compose up -d --wait

db-down:
	docker compose down

db-reset:
	docker compose down -v
	docker compose up -d --wait

db-psql:
	docker compose exec postgres psql -U btw -d btw_memo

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
	cd backend && TEST_DATABASE_URL="$(DATABASE_URL)" go test -count=1 ./...

check:
	$(MAKE) -C backend check
	pnpm --dir frontend check
	pnpm --dir frontend typecheck
