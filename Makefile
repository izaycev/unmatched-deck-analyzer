GO ?= go
BIN := bin/unmatched-deck-analyzer
DATABASE_URL := postgres://umatch:umatch@127.0.0.1:5432/umatch?sslmode=disable
GOOSE := $(GO) run github.com/pressly/goose/v3/cmd/goose@v3.26.0

.PHONY: build test test-short lint fmt recon clean setup postgres-up postgres-down postgres-status postgres-migrate postgres-migrate-down serve stop-server

build:
	$(GO) build -o $(BIN) ./cmd/umatch

test:
	$(GO) test ./...

test-short:
	$(GO) test -short ./....

lint:
	golangci-lint run ./...

fmt:
	gofmt -w .

recon: build
	./$(BIN) recon

setup: postgres-migrate build

postgres-up:
	docker compose up -d postgres

postgres-down:
	docker compose down

postgres-status:
	docker compose ps postgres

postgres-migrate:
	docker compose up -d postgres
	$(GOOSE) -dir migrations postgres "$(DATABASE_URL)" up

postgres-migrate-down:
	$(GOOSE) -dir migrations postgres "$(DATABASE_URL)" down

serve: build
	./$(BIN) serve --addr $${UMATCH_HTTP_ADDR:-127.0.0.1:8080}

stop-server:
	@pids="$$(pgrep -f '(^|/)$(notdir $(BIN)) serve( |$$)' || true)"; \
	if [ -n "$$pids" ]; then \
		kill -TERM $$pids; \
		echo "REST API остановлен (PID: $$pids)"; \
	else \
		echo "REST API не запущен"; \
	fi

clean:
	rm -rf bin
