.PHONY: build test fmt check

build:
	go build -o navidap ./cmd/navidap

test:
	go test -race ./...

fmt:
	gofmt -w cmd internal

check:
	@test -z "$$(gofmt -l cmd internal)" || (echo "Run make fmt"; exit 1)
	go vet ./...
