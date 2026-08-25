.PHONY: generate format test vet build run seed backup verify

GOCACHE ?= $(CURDIR)/.cache/go-build

generate:
	go run github.com/a-h/templ/cmd/templ@v0.3.1020 generate

format: generate
	gofmt -w cmd internal

test: generate
	GOCACHE=$(GOCACHE) go test ./...

vet: generate
	GOCACHE=$(GOCACHE) go vet ./...

build: generate
	GOCACHE=$(GOCACHE) go build -trimpath -o bin/dulce-control ./cmd/server
	GOCACHE=$(GOCACHE) go build -trimpath -o bin/dulce-admin ./cmd/admin

run: generate
	GOCACHE=$(GOCACHE) go run ./cmd/server

seed: generate
	GOCACHE=$(GOCACHE) go run ./cmd/seed

backup:
	GOCACHE=$(GOCACHE) go run ./cmd/admin backup

verify:
	GOCACHE=$(GOCACHE) go run ./cmd/admin verify --source "$(SOURCE)"
