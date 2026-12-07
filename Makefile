GO ?= go
BIN := bin/unmatched-deck-analyzer
DATABASE_URL := postgres://umatch:umatch@127.0.0.1:5432/umatch?sslmode=disable
GOOSE := $(GO) run github.com/pressly/goose/v3/cmd/goose@v3.26.0
WEB_DIR := web
WEB_API_PROXY ?= http://127.0.0.1:8080
NPM ?= npm

# Проверяет наличие npm, при необходимости подхватывает nvm из неинтерактивного shell.
NPM_CHECK = \
	if ! command -v $(NPM) >/dev/null 2>&1; then \
		for nvm_sh in "$$HOME/.nvm/nvm.sh" "/usr/local/share/nvm/nvm.sh"; do \
			if [ -s "$$nvm_sh" ]; then set +u; . "$$nvm_sh" >/dev/null 2>&1; set -u; break; fi; \
		done; \
	fi; \
	if ! command -v $(NPM) >/dev/null 2>&1; then \
		echo "Ошибка: $(NPM) не найден. Установите Node.js 24 или активируйте nvm (node -v && npm -v)." >&2; \
		exit 1; \
	fi;

.PHONY: build test test-short lint fmt recon clean setup postgres-up postgres-down postgres-status postgres-migrate postgres-migrate-down serve stop-server dev dev-api dev-web web-install

build:
	$(GO) build -o $(BIN) ./cmd/umatch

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

web-install:
	@$(NPM_CHECK) \
	cd $(WEB_DIR) && $(NPM) ci

dev: build
	@set -eu; \
	$(NPM_CHECK) \
	if [ ! -d "$(WEB_DIR)/node_modules" ]; then \
		echo "Установка зависимостей фронтенда..."; \
		( cd $(WEB_DIR) && $(NPM) ci ); \
	fi; \
	echo "Запуск API и фронтенда. Остановка: Ctrl+C."; \
	./$(BIN) serve --addr "$${UMATCH_HTTP_ADDR:-127.0.0.1:8080}" & api_pid=$$!; \
	( cd $(WEB_DIR) && API_PROXY_TARGET="$${API_PROXY_TARGET:-$(WEB_API_PROXY)}" $(NPM) run dev ) & web_pid=$$!; \
	trap 'kill $$api_pid $$web_pid 2>/dev/null || true' INT TERM EXIT; \
	wait

dev-api: build
	./$(BIN) serve --addr "$${UMATCH_HTTP_ADDR:-127.0.0.1:8080}"

dev-web:
	@set -eu; \
	$(NPM_CHECK) \
	if [ ! -d "$(WEB_DIR)/node_modules" ]; then ( cd $(WEB_DIR) && $(NPM) ci ); fi; \
	cd $(WEB_DIR) && API_PROXY_TARGET="$${API_PROXY_TARGET:-$(WEB_API_PROXY)}" $(NPM) run dev

clean:
	rm -rf bin
