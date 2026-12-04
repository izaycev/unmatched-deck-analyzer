## Unmatched Deck Analyzer

### CLI & Configuration
- Use `make build` to compile CLI; `./bin/unmatched-deck-analyzer --help` shows flags
- Configuration via `internal/config` and `.env.example` (priority over `UMATCH_*` env vars)
- `make test` runs full tests; `make test-short` skips PostgreSQL
- `make postgres-up` starts PostgreSQL via Docker Compose
- `make postgres-migrate` applies Goose migrations to `store.Open`

### Data Collection
- `internal/source` handles unmatched.cards API; `internal/robots` manages `robots.txt`
- Use `recon` subcommand for browser-based collection (requires Chrome/Chromium)
- `datauri` parses deck data; `store` persists to PostgreSQL
- `missing_since` tracks removed decks via `version_id` and `updated_on`

### Analysis & Reporting
- `internal/analysis` handles metrics/scoring via `configs/scoring.toml`
- `internal/report` generates HTML/XLSX/CSV reports (embedded resources via `go:embed`
- `internal/export` handles format conversions
- `internal/xlsx` manages Excel output

### API & Background Jobs
- `internal/api` serves REST endpoints; `internal/jobs` handles `crawl`/`analyze`
- `migrations/003_jobs.sql` manages job state
- `swagger.html` shows API docs from `openapi.yaml`

### Environment Setup
- PostgreSQL required; use `docker-compose` for local dev
- `gofmt` enforces formatting; `golangci-lint` for linting
- `opencode` tool manages sessions/worktrees; use `opencode_worktree_create` for new contexts

### Testing
- `testdata/fixtures/` contains mock data
- `internal/testutil` provides helpers
- Browser tests (via `recon`) require Chrome/Chromium
- `golangci-lint` enforces style rules

### Gotchas
- `recon` may overwrite `docs/recon.md` and fixtures
- Avoid committing `.env`, logs, or temporary files
- Use `opencode_session_move` for worktree switches
- `make lint` runs `golangci-lint` with `.golangci.yml` settings

### References
- `cmd/umatch` for CLI implementation
- `internal/cli` for flag handling
- `internal/api/openapi.yaml` for API specs
- `.github/workflows/` for CI config
- `docs/analysis.md` for scoring rules

Maintain this file with `opencode` tools; use `opencode_list_mcp_resources` for external config