GO ?= go
GOIMPORTS ?= goimports
GOLANGCI_LINT ?= golangci-lint

GO_FILES := $(shell find . -name '*.go' -not -path './vendor/*')

.PHONY: help fmt fmt-check vet lint test test-unit test-race test-integration test-e2e test-all tidy

help:
	@echo "Available targets:"
	@echo "  make fmt              format Go files with goimports"
	@echo "  make fmt-check        check Go formatting"
	@echo "  make vet              run go vet"
	@echo "  make lint             run golangci-lint"
	@echo "  make test             run fast unit/default tests"
	@echo "  make test-unit        run fast unit/default tests"
	@echo "  make test-race        run usecase tests with race detector"
	@echo "  make test-integration run integration tests with testcontainers"
	@echo "  make test-e2e         run e2e tests with testcontainers"
	@echo "  make test-all         run unit, integration, and e2e tests"
	@echo "  make tidy             run go mod tidy"

fmt:
	$(GOIMPORTS) -w $(GO_FILES)

fmt-check:
	@files="$$($(GOIMPORTS) -l $(GO_FILES))"; \
	if [ -n "$$files" ]; then \
		echo "Go files need formatting:"; \
		echo "$$files"; \
		exit 1; \
	fi

vet:
	$(GO) vet ./...

lint:
	$(GOLANGCI_LINT) run ./...

test: test-unit

test-unit:
	$(GO) test ./...

test-race:
	$(GO) test -race ./internal/usecase

test-integration:
	$(GO) test -tags=integration ./integration-test -count=1 -v

test-e2e:
	$(GO) test -tags=e2e ./e2e-test -count=1 -v

test-all: test-unit test-integration test-e2e

tidy:
	$(GO) mod tidy
