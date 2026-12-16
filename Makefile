BINARY  := contextgraph
BIN_DIR := bin
PKG     := ./...

.PHONY: all build test vet cover release clean verify

all: build

# Piso do gate de cobertura (statements). Sobrescreva: make cover COVER_MIN=65
COVER_MIN ?= 60

CG_VERSION ?= $(shell git describe --tags --always 2>/dev/null || echo dev)
LDFLAGS := -X main.version=$(CG_VERSION)

build:
	CGO_ENABLED=0 go build -ldflags "$(LDFLAGS)" -o $(BIN_DIR)/$(BINARY) ./cmd/contextgraph

test:
	go test -timeout 120s $(PKG)

vet:
	go vet $(PKG)

cover:
	@echo "Piso do gate: $(COVER_MIN)%"
	COVER_MIN=$(COVER_MIN) bash scripts/coverage-gate.sh

release:
	go run github.com/goreleaser/goreleaser@latest release --snapshot --clean

verify: build
	bash scripts/verify-opencode.sh

clean:
	rm -rf $(BIN_DIR)
