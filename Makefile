.PHONY: dev dev-api dev-web build test typecheck

PORT ?= 7450
DATA_DIR ?= ./data

test:
	go test -v ./...

typecheck:
	npm --prefix web run typecheck

build-web:
	npm --prefix web run build

build: build-web
	go build -o bin/marketplace-server ./cmd/server

dev-api:
	go run ./cmd/server -addr 127.0.0.1:$(PORT) -registry ./registry -data $(DATA_DIR)

dev-web:
	npm --prefix web run dev
