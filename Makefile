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
	@trap 'trap - INT TERM EXIT; kill 0 2>/dev/null || true' INT TERM EXIT; \
	DATABASE_URL="$(DATABASE_URL)" $(MAKE) -C backend dev & \
	pnpm --dir frontend dev & \
	wait

test-db: db-up
	cd backend && TEST_DATABASE_URL="$(DATABASE_URL)" go test -count=1 ./...

check:
	$(MAKE) -C backend check
	pnpm --dir frontend check
	pnpm --dir frontend typecheck
