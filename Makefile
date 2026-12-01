GO := /usr/local/go/bin/go
BIN := bin/unmatched-deck-analyzer
LEGACY_BIN := bin/umatch

.PHONY: build test test-short lint fmt recon clean

build:
	$(GO) build -o $(BIN) ./cmd/umatch
	ln -sf unmatched-deck-analyzer $(LEGACY_BIN)

test:
	$(GO) test ./...

test-short:
	$(GO) test -short ./...

lint:
	golangci-lint run ./...

fmt:
	gofmt -w .

recon: build
	./$(BIN) recon

clean:
	rm -rf bin
