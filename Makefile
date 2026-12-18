BINARY ?= env-drift

.PHONY: build test

build:
	go build -o $(BINARY) ./cmd/env-drift

test:
	go vet ./...
	go test -race ./...
