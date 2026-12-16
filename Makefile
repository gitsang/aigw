SHELL := /bin/bash
GO ?= go
NPM ?= npm
BIN_DIR := bin
BINARY := $(BIN_DIR)/aigw
WEB_DIR := web

# Build metadata stamped into the binary. VERSION is the raw `git describe`
# output: tag + commit distance + short hash, with a -dirty suffix when the
# worktree has uncommitted changes. It is comparable by the migration
# upgrade-path check (which strips the commit distance / -dirty suffix).
VERSION    ?= $(shell git describe --tags --always --match "v*" --dirty 2>/dev/null || git describe --tags --always --dirty 2>/dev/null || echo dev)
BUILD_DATE ?= $(shell date -u --iso-8601=seconds)
GIT_COMMIT := $(shell git rev-parse HEAD 2>/dev/null || echo unknown)
GO_MODULE  := $(shell $(GO) list -m -f '{{.Path}}' 2>/dev/null || echo github.com/gitsang/aigw)
GO_VERSION := $(shell $(GO) version | awk '{print $$3}')
GOOS       := $(or $(GOOS),$(shell $(GO) env GOOS))
GOARCH     := $(or $(GOARCH),$(shell $(GO) env GOARCH))

LDFLAGS := -s -w \
	-X $(GO_MODULE)/internal/version.Version=$(VERSION) \
	-X $(GO_MODULE)/internal/version.BuildDate=$(BUILD_DATE) \
	-X $(GO_MODULE)/internal/version.GitCommit=$(GIT_COMMIT) \
	-X $(GO_MODULE)/internal/version.GoVersion=$(GO_VERSION) \
	-X $(GO_MODULE)/internal/version.GOOS=$(GOOS) \
	-X $(GO_MODULE)/internal/version.GOARCH=$(GOARCH)

.PHONY: all build web web-install web-check web-dev run dev fmt vet lint clean container up help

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
	@echo "  make up           rebuild and restart the compose stack with the git version"
	@echo "  make clean        remove build artifacts"

web-install:
	cd $(WEB_DIR) && $(NPM) ci

web-check: web-install
	cd $(WEB_DIR) && $(NPM) run check

web: web-install
	cd $(WEB_DIR) && $(NPM) run build

build: web
	mkdir -p $(BIN_DIR)
	CGO_ENABLED=0 $(GO) build -trimpath -ldflags "$(LDFLAGS)" -o $(BINARY) ./cmd/aigw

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

# Rebuild and restart the compose stack, stamping the binary with the git
# describe version (tag + hash + -dirty) and the rest of the build metadata.
up: export AIGW_VERSION := $(subst +,-,$(VERSION))
up: export AIGW_BUILD_DATE := $(BUILD_DATE)
up: export AIGW_GIT_COMMIT := $(GIT_COMMIT)
up: export AIGW_GO_VERSION := $(GO_VERSION)
up: export AIGW_GOARCH := $(GOARCH)
up:
	docker compose up -d --build aigw

container:
	docker build -f Containerfile.backend \
		--build-arg VERSION="$(subst +,-,$(VERSION))" \
		--build-arg BUILD_DATE="$(BUILD_DATE)" \
		--build-arg GIT_COMMIT="$(GIT_COMMIT)" \
		--build-arg GO_VERSION="$(GO_VERSION)" \
		--build-arg GOOS=linux \
		--build-arg GOARCH="$(GOARCH)" \
		-t aigw-backend:latest .
	docker build -f Containerfile.web -t aigw-web:latest .

clean:
	rm -rf $(BIN_DIR) $(WEB_DIR)/build $(WEB_DIR)/.svelte-kit $(WEB_DIR)/node_modules
