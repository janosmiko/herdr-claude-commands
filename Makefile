.DEFAULT_GOAL := help

.PHONY: help build test lint check hooks

help: ## Show this help
	@grep -E '^[a-z-]+:.*## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*## "} {printf "  %-10s %s\n", $$1, $$2}'

build: ## Build bin/herdr-claude-commands
	CGO_ENABLED=0 go build -trimpath -o bin/herdr-claude-commands .

test: ## Run the tests
	go test -race ./...

lint: ## Check the Go code and the install script
	test -z "$$(gofumpt -l .)"
	go vet ./...
	shellcheck -s sh scripts/install.sh

check: lint test ## Run lint and tests

hooks: ## Use the repo git hooks (runs make check before each commit)
	git config core.hooksPath .githooks
