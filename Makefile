GO ?= go
GOLANGCILINT ?= golangci-lint
TYPOS ?= typos

json-src-files = $(shell find . -name "*.go" -exec grep -l "^//easyjson:json" {} \;)
test-filter := $(if $(strip $(filter)),-run '$(filter)')

.DEFAULT_GOAL := help

.PHONY: help
help: ## Print help for targets with comments.
	@echo "Usage: make [target...] [VAR=foo VAR2=bar...]"
	@echo ""
	@grep -Eh '^[a-zA-Z0-9._-]+:.*?## .*$$' $(MAKEFILE_LIST) | sort | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-12s\033[0m %s\n", $$1, $$2}'

.PHONY: deps
deps: ## Install dependencies.
	$(GO) mod download

.PHONY: outdated
outdated: ## List outdated dependencies.
	$(GO) list -m -u -f '{{if and .Update (not .Indirect)}}{{.}}{{end}}' all

.PHONY: upgrade
upgrade: ## Upgrade dependencies.
	$(GO) get -u -t ./...
	$(GO) mod tidy

.PHONY: generate
generate: ## Generate all code.
	$(GO) tool github.com/mailru/easyjson/easyjson $(json-src-files)

.PHONY: format
format: ## Apply lint and code style fixes.
	$(GOLANGCILINT) run --fix
	$(GOLANGCILINT) fmt

.PHONY: check
check: ## Check all code.
	$(GO) mod tidy -diff
	$(GOLANGCILINT) run
	$(GOLANGCILINT) fmt --diff
	$(TYPOS)

.PHONY: test
test: ## Run tests. [filter=<pattern>] [REDIS_VERSION=<image tag>] [REDIS_HOST=<host>] [REDIS_PORT=<port>] [REDIS_DB=<number>]
	$(GO) test -count=1 -race $(test-filter) ./...
