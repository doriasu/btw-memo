.PHONY: dev build lint fmt test cover check

dev:
	air -c .air.toml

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
