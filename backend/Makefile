.PHONY: dev build lint fmt check

dev:
	air -c .air.toml

build:
	go build -o ./bin/server ./cmd/server

lint:
	golangci-lint run ./...

fmt:
	golangci-lint fmt ./...

check: lint
