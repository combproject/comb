GO      := go
BINARY  := combd
CLI     := comb
OUT     := bin

.PHONY: all build build-daemon build-cli test lint clean tidy fmt conformance conformance-upstream

all: build

build: build-daemon build-cli

build-daemon:
	@mkdir -p $(OUT)
	$(GO) build -o $(OUT)/$(BINARY) ./cmd/combd

build-cli:
	@mkdir -p $(OUT)
	$(GO) build -o $(OUT)/$(CLI) ./cmd/comb

test:
	$(GO) test ./...

test-integration:
	$(GO) test -tags integration ./test/integration/...

# Tier 1 Docker API conformance suite + regression gate (gating).
conformance:
	./hack/conformance.sh

# Tier 2 upstream/compose conformance subset against a live combd (nightly).
conformance-upstream:
	$(GO) test -tags conformance ./test/conformance/...

lint:
	golangci-lint run ./...

fmt:
	$(GO) fmt ./...

tidy:
	$(GO) mod tidy

clean:
	rm -rf $(OUT)

install: build
	install -m755 $(OUT)/$(BINARY) /usr/local/bin/$(BINARY)
	install -m755 $(OUT)/$(CLI) /usr/local/bin/$(CLI)
