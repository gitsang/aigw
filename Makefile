SHELL := /usr/bin/env bash

# version
# VERSION is the raw `git describe` output: tag + commit distance + short hash,
# with a -dirty suffix when the worktree has uncommitted changes. It is
# comparable by the migration upgrade-path check (which strips the commit
# distance / -dirty suffix).
VERSION    ?= $(shell git describe --tags --always --match "v*" --dirty 2>/dev/null || git describe --tags --always --dirty 2>/dev/null || echo dev)
BUILD_DATE ?= $(shell date -u --iso-8601=seconds)
GIT_COMMIT := $(shell git rev-parse HEAD 2>/dev/null || echo unknown)

# go
GO         := go
GO_MODULE  := $(shell $(GO) list -m -f '{{.Path}}' 2>/dev/null || echo github.com/gitsang/aigw)
GO_VERSION := $(shell $(GO) version | awk '{print $$3}')
GOOS       := $(if $(filter-out undefined,$(origin GOOS)),$(GOOS),$(shell $(GO) env GOOS))
GOARCH     := $(if $(filter-out undefined,$(origin GOARCH)),$(GOARCH),$(shell $(GO) env GOARCH))

# container
CONTAINER_CLI ?= docker

# aigw
AIGW    ?= aigw
BIN_DIR ?= bin
BINARY  ?= $(BIN_DIR)/$(AIGW)
# aigw:go
AIGW_LDFLAGS += -X "$(GO_MODULE)/internal/version.Version=$(VERSION)"
AIGW_LDFLAGS += -X "$(GO_MODULE)/internal/version.BuildDate=$(BUILD_DATE)"
AIGW_LDFLAGS += -X "$(GO_MODULE)/internal/version.GitCommit=$(GIT_COMMIT)"
AIGW_LDFLAGS += -X "$(GO_MODULE)/internal/version.GoVersion=$(GO_VERSION)"
AIGW_LDFLAGS += -X "$(GO_MODULE)/internal/version.GOOS=$(GOOS)"
AIGW_LDFLAGS += -X "$(GO_MODULE)/internal/version.GOARCH=$(GOARCH)"
# aigw:container
AIGW_CONTAINER_FILE    ?= Containerfile.backend
AIGW_CONTAINER_IMAGE   ?= aigw-backend:$(subst +,-,$(VERSION))
AIGW_CONTAINER_VERSION ?= $(subst +,-,$(VERSION))

# aigw-web
AIGW_WEB_DIR ?= web
# aigw-web:container
AIGW_WEB_CONTAINER_FILE  ?= Containerfile.web
AIGW_WEB_CONTAINER_IMAGE ?= aigw-web:$(subst +,-,$(VERSION))

# node tooling (uses the npm already on PATH)
NPM ?= npm


#------------------------------------------------------------------------------#
##@ Develop
#------------------------------------------------------------------------------#


.PHONY: web-install
## install frontend dependencies
web-install:
	cd $(AIGW_WEB_DIR) && $(NPM) ci

.PHONY: web-check
## run svelte-check on the frontend
web-check: web-install
	cd $(AIGW_WEB_DIR) && $(NPM) run check

.PHONY: fmt
## format go sources
fmt:
	$(GO) fmt ./...

.PHONY: vet
## vet the go packages
vet:
	$(GO) vet ./...

.PHONY: lint
## format and vet the go sources
lint: fmt vet

.PHONY: test-go
## run go tests
test-go:
	$(GO) test ./...

.PHONY: run
## run the gateway (expects config/aigw.yaml or AIGW_* env)
run:
	$(GO) run -ldflags '$(AIGW_LDFLAGS)' ./cmd/$(AIGW) -config $${AIGW_CONFIG:-config/aigw.yaml}

.PHONY: dev
## run backend and frontend dev servers in parallel (AIGW_DEV_BACKEND overrides proxy target)
dev:
	@trap 'kill 0' SIGINT; \
	($(GO) run -ldflags '$(AIGW_LDFLAGS)' ./cmd/$(AIGW) -config $${AIGW_CONFIG:-config/aigw.example.yaml}) & \
	(cd $(AIGW_WEB_DIR) && $(NPM) run dev -- --host 0.0.0.0); \
	wait

# Rebuild and restart the compose stack, stamping the binary with the git
# describe version (tag + hash + -dirty) and the rest of the build metadata.
.PHONY: up
## rebuild and restart the compose stack with the git version
up: export AIGW_VERSION := $(AIGW_CONTAINER_VERSION)
up: export AIGW_BUILD_DATE := $(BUILD_DATE)
up: export AIGW_GIT_COMMIT := $(GIT_COMMIT)
up: export AIGW_GO_VERSION := $(GO_VERSION)
up: export AIGW_GOARCH := $(GOARCH)
up:
	$(CONTAINER_CLI) compose up -d --build aigw


#------------------------------------------------------------------------------#
##@ Build
#------------------------------------------------------------------------------#


.PHONY: web
## build the SvelteKit frontend into web/build
web: web-install
	cd $(AIGW_WEB_DIR) && $(NPM) run build

.PHONY: build-aigw
## build the aigw binary
build-aigw:
	mkdir -p $(BIN_DIR)
	CGO_ENABLED=0 GOOS=$(GOOS) GOARCH=$(GOARCH) \
		$(GO) build \
			-trimpath -ldflags '-s -w $(AIGW_LDFLAGS)' \
			-o $(BINARY) \
			./cmd/$(AIGW)

.PHONY: build-artifacts
## build all local artifacts
build-artifacts: web build-aigw

.PHONY: build
## build the Go binary and frontend
build: build-artifacts

.PHONY: all
## build everything
all: build

.PHONY: build-aigw-container
## build the aigw container image
build-aigw-container:
	$(CONTAINER_CLI) build \
		-f "$(AIGW_CONTAINER_FILE)" \
		--build-arg VERSION="$(AIGW_CONTAINER_VERSION)" \
		--build-arg BUILD_DATE="$(BUILD_DATE)" \
		--build-arg GIT_COMMIT="$(GIT_COMMIT)" \
		--build-arg GO_VERSION="$(GO_VERSION)" \
		--build-arg GOOS=linux \
		--build-arg GOARCH="$(GOARCH)" \
		-t "$(AIGW_CONTAINER_IMAGE)" .

.PHONY: build-web-container
## build the webui container image
build-web-container:
	$(CONTAINER_CLI) build \
		-f "$(AIGW_WEB_CONTAINER_FILE)" \
		-t "$(AIGW_WEB_CONTAINER_IMAGE)" .

.PHONY: container
## build all container images
container: build-aigw-container build-web-container


#------------------------------------------------------------------------------#
##@ Clean
#------------------------------------------------------------------------------#


.PHONY: clean
## remove build artifacts
clean:
	rm -rf $(BIN_DIR) $(AIGW_WEB_DIR)/build $(AIGW_WEB_DIR)/.svelte-kit $(AIGW_WEB_DIR)/node_modules


#------------------------------------------------------------------------------#
##@ Help
#------------------------------------------------------------------------------#

HELP_TAB_LEN := 36
## display help
help:
	@awk 'BEGIN \
	{ \
		FS = ":.*##"; \
		printf "\nUsage:\n  make \033[36m<target>\033[0m\n" \
	} \
	/^[0-9a-zA-Z\_\-\/]+:/ \
	{ \
		helpMessage = match(lastLine, /^## (.*)/); \
		if (helpMessage) { \
			helpCommand = substr($$1, 0, index($$1, ":")-1); \
			helpMessage = substr(lastLine, RSTART + 2, RLENGTH); \
			printf "  \033[36m%-$(HELP_TAB_LEN)s\033[0m %s\n", helpCommand,helpMessage; \
		} \
	} { lastLine = $$0 } \
	/^##@/ \
	{ \
		printf "\n\033[1m%s\033[0m\n", substr($$0, 5) \
	} ' $(MAKEFILE_LIST)

.DEFAULT_GOAL := help
