.PHONY: build test lint

build:
	go build -o bin/docker-dude ./cmd/docker-dude

test:
	go test ./...

lint:
	go vet ./...
	@test -z "$$(gofmt -l .)" || { echo "gofmt needed:"; gofmt -l .; exit 1; }
