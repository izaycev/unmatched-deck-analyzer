GO := /usr/local/go/bin/go
BIN := bin/unmatched-deck-analyzer
LEGACY_BIN := bin/umatch

.PHONY: build test test-short lint fmt recon clean postgres-up postgres-down postgres-migrate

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

postgres-up:
	docker compose up -d postgres

postgres-down:
	docker compose down

postgres-migrate:
	docker compose up -d postgres
	go run github.com/pressly/goose/v3/cmd/goose@v3.26.0 -dir migrations postgres "postgres://umatch:umatch@127.0.0.1:5432/umatch?sslmode=disable" up

clean:
	rm -rf bin
