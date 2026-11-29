-include ../.env

LOCAL_DATABASE_URL := postgres://btw:btw@localhost:5432/btw_memo?sslmode=disable
DATABASE_URL ?= $(LOCAL_DATABASE_URL)

ifdef PORT
export PORT
endif

.PHONY: dev build lint fmt test cover check

dev:
	DATABASE_URL="$(DATABASE_URL)" air -c .air.toml

build:
	go build -o ./bin/server ./cmd/server

lint:
	golangci-lint run ./...

fmt:
	golangci-lint fmt ./...

test:
	go test ./...

cover:
	go test -coverprofile=coverage.out ./...
	go tool cover -func=coverage.out

check: lint test
