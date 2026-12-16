MAKEFLAGS += --no-print-directory

.DEFAULT_GOAL := help

.PHONY: build clean deb docker-build docker-down docker-logs docker-up fmt help install lint package quality radtest test uninstall

BINARY_NAME := ispman

export BINARY_NAME

help: ## Show available targets
	@echo "ispman - Available targets"
	@echo ""
	@grep -hE '^[a-zA-Z_-]+:.*## ' $(MAKEFILE_LIST) \
		| sort \
		| awk 'BEGIN {FS = ":.*## "} {printf "  %-15s %s\n", $$1, $$2}'

build: ## Build the binary
	@./.make/build.sh

test: ## Run tests
	@./.make/test.sh

lint: ## Run linter
	@go vet ./...

fmt: ## Format code
	@go fmt ./...

quality: fmt lint ## Run all quality checks

clean: ## Remove build artifacts
	@go clean
	@rm -rf bin/ispman dist/

install: ## Install to ~/.local/bin (requires prior make build)
	@./.make/install.sh

uninstall: ## Remove from ~/.local/bin (sudo only if needed)
	@./.make/uninstall.sh

package: ## Build a .deb into dist/ (requires prior make build)
	@./.make/package.sh

deb: package ## Alias for package

docker-build: ## Build Docker images
	@docker compose build

docker-up: ## Start PostgreSQL, ISPMan, and FreeRADIUS stack
	@docker compose up -d --build

docker-down: ## Stop Docker stack
	@docker compose down

docker-logs: ## Follow Docker stack logs
	@docker compose logs -f

radtest: ## Run FreeRADIUS test query (USER= PASS= [SECRET=testing123])
	@docker compose exec freeradius radtest "$(USER)" "$(PASS)" 127.0.0.1 0 "$(or $(SECRET),testing123)"
