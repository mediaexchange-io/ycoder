# Name of the project
NAME=$(shell basename $(CURDIR))

.PHONY: help
help: ## Display valid Makefile targets.
	@echo "Project ${NAME} targets:"
	@echo
	@grep -E '^[a-zA-Z_-]+:\s*##\s*.*$$' $(MAKEFILE_LIST) | sed -H 's/:\s*##\s*/#/' | column -s '#' -t
	@echo

.PHONY: build
build: ## Build ydecode and yencode
	@go build -o ydecode ./cmd/ydecode
	@go build -o yencode ./cmd/yencode

.PHONY: clean
clean: ## Clean up build artifacts
	@rm -f coverage.out coverage.html ydecode yencode

.PHONY: update
update: ## Updates go module dependencies
	@go get -u
	@go mod tidy

.PHONY: test
test: ## Run unit tests
	@go test ./...

.PHONY: coverage
coverage: ## Run unit tests with coverage analysis
	@go test -covermode=atomic -coverprofile=coverage.out ./...
	@go tool cover -html=coverage.out -o coverage.html
	@echo 'open coverage.html for coverage heat map'
