BINARY  := contextgraph
BIN_DIR := bin
PKG     := ./...

.PHONY: all build test vet release clean verify

all: build

CG_VERSION ?= $(shell git describe --tags --always 2>/dev/null || echo dev)
LDFLAGS := -X main.version=$(CG_VERSION)

build:
	CGO_ENABLED=0 go build -ldflags "$(LDFLAGS)" -o $(BIN_DIR)/$(BINARY) ./cmd/contextgraph

test:
	go test $(PKG)

vet:
	go vet $(PKG)

release:
	go run github.com/goreleaser/goreleaser@latest release --snapshot --clean

verify: build
	bash scripts/verify-opencode.sh

clean:
	rm -rf $(BIN_DIR)
