SHELL := /bin/bash
GO ?= go
NPM ?= npm
BIN_DIR := bin
BINARY := $(BIN_DIR)/aigw
WEB_DIR := web
# Build version stamped into the binary; mirrors `git describe` so a build
# from a tag is comparable by the migration upgrade-path check.
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)

.PHONY: all build web web-install web-check web-dev run dev fmt vet lint clean container help

all: build

help:
	@echo "Targets:"
	@echo "  make web          build the SvelteKit frontend into web/build"
	@echo "  make build        build the Go binary and frontend"
	@echo "  make run          run the gateway (expects config/aigw.yaml or AIGW_* env)"
	@echo "  make dev          run backend and frontend dev servers in parallel (AIGW_DEV_BACKEND overrides proxy target)"
	@echo "  make web-check    run svelte-check on the frontend"
	@echo "  make fmt          format Go sources"
	@echo "  make container    build the container image"
	@echo "  make clean        remove build artifacts"

web-install:
	cd $(WEB_DIR) && $(NPM) ci

web-check: web-install
	cd $(WEB_DIR) && $(NPM) run check

web: web-install
	cd $(WEB_DIR) && $(NPM) run build

build: web
	mkdir -p $(BIN_DIR)
	CGO_ENABLED=0 $(GO) build -trimpath -ldflags "-s -w -X github.com/gitsang/aigw/internal/version.Version=$(VERSION)" -o $(BINARY) ./cmd/aigw

fmt:
	$(GO) fmt ./...

vet:
	$(GO) vet ./...

lint: fmt vet

run:
	$(GO) run ./cmd/aigw -config $${AIGW_CONFIG:-config/aigw.yaml}

dev:
	@trap 'kill 0' SIGINT; \
	($(GO) run ./cmd/aigw -config $${AIGW_CONFIG:-config/aigw.example.yaml}) & \
	(cd $(WEB_DIR) && $(NPM) run dev -- --host 0.0.0.0); \
	wait

container:
	docker build -f Containerfile.backend -t aigw-backend:latest .
	docker build -f Containerfile.web -t aigw-web:latest .

clean:
	rm -rf $(BIN_DIR) $(WEB_DIR)/build $(WEB_DIR)/.svelte-kit $(WEB_DIR)/node_modules
