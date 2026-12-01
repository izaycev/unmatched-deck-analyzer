-- +goose Up
CREATE TABLE meta (
    key TEXT PRIMARY KEY,
    value TEXT NOT NULL
);

CREATE TABLE decks (
    id TEXT PRIMARY KEY,
    source TEXT NOT NULL,
    is_official SMALLINT NOT NULL DEFAULT 0,
    url TEXT NOT NULL,
    version_id TEXT,
    version_name TEXT,
    name TEXT NOT NULL,
    author TEXT,
    language TEXT,
    created_at TEXT,
    updated_at TEXT,
    published_at TEXT,
    first_published_at TEXT,
    likes INTEGER NOT NULL DEFAULT 0,
    bgg_link TEXT,
    cardback_url TEXT,
    set_name TEXT,
    note TEXT,
    total_cards INTEGER NOT NULL DEFAULT 0,
    change_key TEXT NOT NULL,
    first_seen_at TEXT NOT NULL,
    fetched_at TEXT NOT NULL,
    missing_since TEXT,
    warnings TEXT NOT NULL DEFAULT '[]'
);

CREATE TABLE deck_tags (
    deck_id TEXT NOT NULL REFERENCES decks(id) ON DELETE CASCADE,
    slug TEXT NOT NULL,
    name TEXT,
    PRIMARY KEY (deck_id, slug)
);

CREATE TABLE heroes (
    deck_id TEXT NOT NULL REFERENCES decks(id) ON DELETE CASCADE,
    slot INTEGER NOT NULL,
    name TEXT NOT NULL,
    quantity INTEGER NOT NULL DEFAULT 1,
    hp INTEGER,
    move INTEGER,
    is_ranged SMALLINT NOT NULL DEFAULT 0,
    special_ability TEXT,
    quote TEXT,
    image_url TEXT,
    PRIMARY KEY (deck_id, slot)
);

CREATE TABLE sidekicks (
    deck_id TEXT NOT NULL REFERENCES decks(id) ON DELETE CASCADE,
    slot INTEGER NOT NULL,
    name TEXT NOT NULL,
    hp INTEGER,
    hp_assumed SMALLINT NOT NULL DEFAULT 0,
    quantity INTEGER NOT NULL,
    is_ranged SMALLINT NOT NULL DEFAULT 0,
    quote TEXT,
    PRIMARY KEY (deck_id, slot)
);

CREATE TABLE cards (
    deck_id TEXT NOT NULL REFERENCES decks(id) ON DELETE CASCADE,
    idx INTEGER NOT NULL,
    title TEXT NOT NULL,
    type TEXT NOT NULL,
    raw_type TEXT,
    value INTEGER,
    value_raw TEXT,
    boost INTEGER,
    quantity INTEGER NOT NULL,
    character_name TEXT,
    available_to TEXT NOT NULL,
    fighter TEXT,
    basic_text TEXT,
    immediate_text TEXT,
    during_text TEXT,
    after_text TEXT,
    image_url TEXT,
    is_extra SMALLINT NOT NULL DEFAULT 0,
    PRIMARY KEY (deck_id, idx)
);

CREATE TABLE rule_cards (
    deck_id TEXT NOT NULL REFERENCES decks(id) ON DELETE CASCADE,
    idx INTEGER NOT NULL,
    title TEXT,
    content TEXT,
    PRIMARY KEY (deck_id, idx)
);

CREATE TABLE deck_versions (
    version_id TEXT PRIMARY KEY,
    deck_id TEXT NOT NULL,
    version_name TEXT,
    created_at TEXT,
    updated_at TEXT,
    published SMALLINT
);

CREATE TABLE raw_decks (
    id BIGSERIAL PRIMARY KEY,
    deck_id TEXT NOT NULL,
    source TEXT NOT NULL,
    change_key TEXT NOT NULL,
    url TEXT NOT NULL,
    fetched_at TEXT NOT NULL,
    sha256 TEXT NOT NULL,
    encoding TEXT NOT NULL,
    body BYTEA NOT NULL,
    UNIQUE (deck_id, change_key)
);

CREATE TABLE crawl_runs (
    id BIGSERIAL PRIMARY KEY,
    kind TEXT NOT NULL,
    mode TEXT NOT NULL,
    status TEXT NOT NULL,
    started_at TEXT NOT NULL,
    finished_at TEXT,
    per_page INTEGER NOT NULL,
    next_offset INTEGER NOT NULL DEFAULT 0,
    pages INTEGER NOT NULL DEFAULT 0,
    total_reported INTEGER,
    seen INTEGER NOT NULL DEFAULT 0,
    new INTEGER NOT NULL DEFAULT 0,
    updated INTEGER NOT NULL DEFAULT 0,
    unchanged INTEGER NOT NULL DEFAULT 0,
    duplicates INTEGER NOT NULL DEFAULT 0,
    errors INTEGER NOT NULL DEFAULT 0,
    missing INTEGER NOT NULL DEFAULT 0,
    message TEXT
);

CREATE TABLE crawl_seen (
    run_id BIGINT NOT NULL REFERENCES crawl_runs(id) ON DELETE CASCADE,
    deck_id TEXT NOT NULL,
    PRIMARY KEY (run_id, deck_id)
);

CREATE TABLE crawl_pages (
    run_id BIGINT NOT NULL REFERENCES crawl_runs(id) ON DELETE CASCADE,
    start_at INTEGER NOT NULL,
    per_page INTEGER NOT NULL,
    items INTEGER NOT NULL,
    elapsed_ms INTEGER NOT NULL,
    fetched_at TEXT NOT NULL,
    PRIMARY KEY (run_id, start_at, per_page)
);

CREATE TABLE crawl_errors (
    id BIGSERIAL PRIMARY KEY,
    run_id BIGINT NOT NULL REFERENCES crawl_runs(id) ON DELETE CASCADE,
    deck_id TEXT,
    stage TEXT NOT NULL,
    message TEXT NOT NULL,
    at TEXT NOT NULL,
    body BYTEA
);

CREATE TABLE official_matchups (
    hero_slug TEXT NOT NULL,
    opponent_slug TEXT NOT NULL,
    games INTEGER NOT NULL,
    wins INTEGER NOT NULL,
    fetched_at TEXT NOT NULL,
    PRIMARY KEY (hero_slug, opponent_slug)
);

CREATE VIEW official_results AS
SELECT hero_slug, SUM(games) AS games, SUM(wins) AS wins,
       CASE WHEN SUM(games) > 0 THEN 1.0 * SUM(wins) / SUM(games) END AS win_rate
FROM official_matchups GROUP BY hero_slug;

CREATE TABLE analysis_runs (
    id BIGSERIAL PRIMARY KEY,
    created_at TEXT NOT NULL,
    decks INTEGER NOT NULL,
    baseline INTEGER NOT NULL,
    prior_rate DOUBLE PRECISION,
    strength_pearson DOUBLE PRECISION,
    strength_spearman DOUBLE PRECISION,
    strength_n INTEGER,
    config_sources TEXT
);

CREATE TABLE metric_defs (
    key TEXT PRIMARY KEY,
    label TEXT NOT NULL,
    grp TEXT NOT NULL,
    baseline_n INTEGER,
    baseline_mean DOUBLE PRECISION,
    baseline_sd DOUBLE PRECISION,
    baseline_min DOUBLE PRECISION,
    baseline_max DOUBLE PRECISION,
    weight DOUBLE PRECISION,
    win_pearson DOUBLE PRECISION,
    win_spearman DOUBLE PRECISION,
    win_n INTEGER
);

CREATE TABLE deck_metrics (
    deck_id TEXT NOT NULL,
    metric TEXT NOT NULL,
    value DOUBLE PRECISION NOT NULL,
    z DOUBLE PRECISION,
    pct DOUBLE PRECISION,
    PRIMARY KEY (deck_id, metric)
);

CREATE TABLE deck_scores (
    deck_id TEXT PRIMARY KEY,
    is_baseline SMALLINT NOT NULL,
    strength DOUBLE PRECISION,
    strength_pct DOUBLE PRECISION,
    strength_rank INTEGER,
    strength_n INTEGER,
    likes INTEGER,
    exposure_years DOUBLE PRECISION,
    likes_per_year DOUBLE PRECISION,
    rating DOUBLE PRECISION,
    rating_rank INTEGER,
    nearest_id TEXT,
    nearest_name TEXT,
    nearest_dist DOUBLE PRECISION,
    group_key TEXT,
    outliers INTEGER NOT NULL DEFAULT 0,
    issues INTEGER NOT NULL DEFAULT 0,
    games INTEGER,
    wins INTEGER,
    win_rate DOUBLE PRECISION
);

CREATE TABLE outliers (
    deck_id TEXT NOT NULL,
    metric TEXT NOT NULL,
    value DOUBLE PRECISION NOT NULL,
    z DOUBLE PRECISION NOT NULL,
    pct DOUBLE PRECISION,
    reason TEXT NOT NULL,
    PRIMARY KEY (deck_id, metric)
);

CREATE TABLE quality_issues (
    deck_id TEXT NOT NULL,
    kind TEXT NOT NULL,
    detail TEXT
);

CREATE TABLE hero_groups (
    group_key TEXT NOT NULL,
    group_name TEXT NOT NULL,
    deck_id TEXT NOT NULL,
    is_official SMALLINT NOT NULL,
    PRIMARY KEY (group_key, deck_id)
);

CREATE INDEX decks_source ON decks(source);
CREATE INDEX decks_updated ON decks(updated_at);
CREATE INDEX deck_tags_slug ON deck_tags(slug);
CREATE INDEX cards_type ON cards(type);
CREATE INDEX deck_versions_deck ON deck_versions(deck_id);
CREATE INDEX quality_issues_deck ON quality_issues(deck_id);
CREATE INDEX quality_issues_kind ON quality_issues(kind);
CREATE INDEX crawl_runs_kind_status_id ON crawl_runs(kind, status, id DESC);
CREATE INDEX decks_missing_fan ON decks(source, missing_since) WHERE missing_since IS NULL;
CREATE INDEX raw_decks_deck_fetched ON raw_decks(deck_id, fetched_at DESC, id DESC);
CREATE INDEX crawl_errors_run ON crawl_errors(run_id);

-- +goose Down
DROP TABLE hero_groups;
DROP TABLE quality_issues;
DROP TABLE outliers;
DROP TABLE deck_scores;
DROP TABLE deck_metrics;
DROP TABLE metric_defs;
DROP TABLE analysis_runs;
DROP VIEW official_results;
DROP TABLE official_matchups;
DROP TABLE crawl_errors;
DROP TABLE crawl_pages;
DROP TABLE crawl_seen;
DROP TABLE crawl_runs;
DROP TABLE raw_decks;
DROP TABLE deck_versions;
DROP TABLE rule_cards;
DROP TABLE cards;
DROP TABLE sidekicks;
DROP TABLE heroes;
DROP TABLE deck_tags;
DROP TABLE decks;
DROP TABLE meta;
