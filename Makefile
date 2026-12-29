.PHONY: build test run dev fmt generate proto-lint web-install web-build web-dev

build:
	go build ./...

test:
	go test ./...

run:
	go run ./cmd serve --config configs/config.toml

dev:
	go tool gowatch

fmt:
	gofmt -w cmd internal pkg/gen

generate:
	buf generate

proto-lint:
	buf lint

web-install:
	npm --prefix web install

web-build:
	npm --prefix web run build

web-dev:
	npm --prefix web run dev
