.PHONY: build test coverage

build:
	go build -o yenc ./cmd/main.go

test:
	go test ./...

coverage:
	go test -cover -coverprofile=coverage.out ./...
	go tool cover -html=coverage.out
	rm -f coverage.out
