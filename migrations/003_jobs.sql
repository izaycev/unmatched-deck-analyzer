-- +goose Up
CREATE TABLE jobs (
    id UUID PRIMARY KEY,
    type TEXT NOT NULL,
    status TEXT NOT NULL,
    progress INTEGER NOT NULL DEFAULT 0,
    attempts INTEGER NOT NULL DEFAULT 0,
    max_attempts INTEGER NOT NULL DEFAULT 3,
    error TEXT,
    payload JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    started_at TIMESTAMPTZ,
    finished_at TIMESTAMPTZ,
    available_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    lease_owner TEXT,
    lease_until TIMESTAMPTZ
);

CREATE INDEX jobs_claim_idx ON jobs(status, available_at, lease_until);
CREATE UNIQUE INDEX jobs_active_analyze ON jobs(type) WHERE type='analyze' AND status IN ('queued','running');
CREATE UNIQUE INDEX jobs_active_crawl ON jobs(type) WHERE type='crawl' AND status IN ('queued','running');

ALTER TABLE analysis_runs
    ADD COLUMN is_current BOOLEAN NOT NULL DEFAULT false;

UPDATE analysis_runs
SET is_current = true
WHERE id = (SELECT id FROM analysis_runs ORDER BY id DESC LIMIT 1);

-- +goose Down
ALTER TABLE analysis_runs DROP COLUMN is_current;
DROP TABLE jobs;
