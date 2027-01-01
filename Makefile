.DEFAULT_GOAL := help

ROOT := $(dir $(abspath $(lastword $(MAKEFILE_LIST))))
LINT_VERSION := v2.16.0
LINT_DIR := $(ROOT).tools/golangci-lint/$(LINT_VERSION)
LINT := $(LINT_DIR)/golangci-lint
GO ?= go

.PHONY: help lint-install lint fmt fix test check

help:
	@printf '%s\n' 'make lint-install  Install the pinned golangci-lint locally' 'make lint          Check Go code and formatting' 'make fmt           Format Go code and imports' 'make fix           Apply automatic lint fixes and formatting' 'make test          Run Go tests' 'make check         Run lint and tests'

$(LINT):
	mkdir -p "$(LINT_DIR)"
	curl --fail --silent --show-error --location https://golangci-lint.run/install.sh --output "$(LINT_DIR)/install.sh"
	sh "$(LINT_DIR)/install.sh" -b "$(LINT_DIR)" $(LINT_VERSION)

lint-install: $(LINT)
	"$(LINT)" version

lint: $(LINT)
	cd "$(ROOT)backend" && "$(LINT)" run --config "$(ROOT).golangci.yml" ./...

fmt: $(LINT)
	cd "$(ROOT)backend" && "$(LINT)" fmt --config "$(ROOT).golangci.yml" ./...

fix: $(LINT)
	cd "$(ROOT)backend" && "$(LINT)" run --fix --config "$(ROOT).golangci.yml" ./...

test:
	cd "$(ROOT)backend" && $(GO) test ./...

check: lint test
