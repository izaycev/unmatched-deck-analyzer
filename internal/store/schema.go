package store

// migrations — схема базы по версиям. Номер версии хранится в PRAGMA user_version.
// Новые изменения добавляются новым элементом в конец, старые не редактируются.
var migrations = []string{
	// v1: колоды, бойцы, карты, сырые ответы, состояние сбора.
	`
CREATE TABLE meta (
	key   TEXT PRIMARY KEY,
	value TEXT NOT NULL
);

CREATE TABLE decks (
	id                 TEXT PRIMARY KEY,           -- family_id на сайте или slug официальной колоды
	source             TEXT NOT NULL,              -- fan | official
	is_official        INTEGER NOT NULL DEFAULT 0,
	url                TEXT NOT NULL,
	version_id         TEXT,
	version_name       TEXT,
	name               TEXT NOT NULL,
	author             TEXT,
	language           TEXT,
	created_at         TEXT,                       -- даты в RFC 3339, UTC
	updated_at         TEXT,
	published_at       TEXT,
	first_published_at TEXT,
	likes              INTEGER NOT NULL DEFAULT 0,
	bgg_link           TEXT,
	cardback_url       TEXT,
	set_name           TEXT,
	note               TEXT,
	total_cards        INTEGER NOT NULL DEFAULT 0,
	change_key         TEXT NOT NULL,              -- version_id|updated_at: признак изменения
	first_seen_at      TEXT NOT NULL,
	fetched_at         TEXT NOT NULL,
	missing_since      TEXT,                       -- колода пропала из списка на сайте
	warnings           TEXT NOT NULL DEFAULT '[]'  -- JSON-массив замечаний разбора
);
CREATE INDEX decks_source ON decks(source);
CREATE INDEX decks_updated ON decks(updated_at);

CREATE TABLE deck_tags (
	deck_id TEXT NOT NULL REFERENCES decks(id) ON DELETE CASCADE,
	slug    TEXT NOT NULL,
	name    TEXT,
	PRIMARY KEY (deck_id, slug)
);
CREATE INDEX deck_tags_slug ON deck_tags(slug);

CREATE TABLE heroes (
	deck_id         TEXT NOT NULL REFERENCES decks(id) ON DELETE CASCADE,
	slot            INTEGER NOT NULL,              -- 0 — основной герой
	name            TEXT NOT NULL,
	hp              INTEGER,
	move            INTEGER,
	is_ranged       INTEGER NOT NULL DEFAULT 0,
	special_ability TEXT,
	quote           TEXT,
	image_url       TEXT,
	PRIMARY KEY (deck_id, slot)
);

CREATE TABLE sidekicks (
	deck_id    TEXT NOT NULL REFERENCES decks(id) ON DELETE CASCADE,
	slot       INTEGER NOT NULL,
	name       TEXT NOT NULL,
	hp         INTEGER,                            -- здоровье одного помощника
	hp_assumed INTEGER NOT NULL DEFAULT 0,         -- 1: на сайте не указано, принято 1
	quantity   INTEGER NOT NULL,
	is_ranged  INTEGER NOT NULL DEFAULT 0,
	quote      TEXT,
	PRIMARY KEY (deck_id, slot)
);

CREATE TABLE cards (
	deck_id        TEXT NOT NULL REFERENCES decks(id) ON DELETE CASCADE,
	idx            INTEGER NOT NULL,
	title          TEXT NOT NULL,
	type           TEXT NOT NULL,                  -- attack | defense | versatile | scheme | unknown
	raw_type       TEXT,
	value          INTEGER,
	value_raw      TEXT,
	boost          INTEGER,
	quantity       INTEGER NOT NULL,
	character_name TEXT,                           -- как на сайте
	available_to   TEXT NOT NULL,                  -- any | hero | sidekick | unknown
	fighter        TEXT,
	basic_text     TEXT,
	immediate_text TEXT,                           -- «сразу»
	during_text    TEXT,                           -- «во время боя»
	after_text     TEXT,                           -- «после боя»
	image_url      TEXT,
	is_extra       INTEGER NOT NULL DEFAULT 0,     -- карта вне колоды
	PRIMARY KEY (deck_id, idx)
);
CREATE INDEX cards_type ON cards(type);

CREATE TABLE rule_cards (
	deck_id TEXT NOT NULL REFERENCES decks(id) ON DELETE CASCADE,
	idx     INTEGER NOT NULL,
	title   TEXT,
	content TEXT,
	PRIMARY KEY (deck_id, idx)
);

-- Версии фанатских колод: нужны, чтобы сопоставлять ссылки вида /decks/<version_id>.
CREATE TABLE deck_versions (
	version_id   TEXT PRIMARY KEY,
	deck_id      TEXT NOT NULL,
	version_name TEXT,
	created_at   TEXT,
	updated_at   TEXT,
	published    INTEGER
);
CREATE INDEX deck_versions_deck ON deck_versions(deck_id);

-- Сырые ответы сайта как есть (gzip). Новая строка — при новой версии колоды,
-- при прочих изменениях (например, лайков) строка текущей версии перезаписывается.
CREATE TABLE raw_decks (
	id         INTEGER PRIMARY KEY,
	deck_id    TEXT NOT NULL,
	source     TEXT NOT NULL,                      -- list | deck | umdb | file
	change_key TEXT NOT NULL,
	url        TEXT NOT NULL,
	fetched_at TEXT NOT NULL,
	sha256     TEXT NOT NULL,
	encoding   TEXT NOT NULL,                      -- gzip
	body       BLOB NOT NULL,
	UNIQUE (deck_id, change_key)
);

CREATE TABLE crawl_runs (
	id             INTEGER PRIMARY KEY,
	kind           TEXT NOT NULL,                  -- decks | ids
	mode           TEXT NOT NULL,                  -- full | incremental | ids
	status         TEXT NOT NULL,                  -- running | done | limited | failed
	started_at     TEXT NOT NULL,
	finished_at    TEXT,
	per_page       INTEGER NOT NULL,
	next_offset    INTEGER NOT NULL DEFAULT 0,     -- с какой позиции списка продолжать
	pages          INTEGER NOT NULL DEFAULT 0,
	total_reported INTEGER,
	seen           INTEGER NOT NULL DEFAULT 0,
	new            INTEGER NOT NULL DEFAULT 0,
	updated        INTEGER NOT NULL DEFAULT 0,
	unchanged      INTEGER NOT NULL DEFAULT 0,
	duplicates     INTEGER NOT NULL DEFAULT 0,
	errors         INTEGER NOT NULL DEFAULT 0,
	missing        INTEGER NOT NULL DEFAULT 0,
	message        TEXT
);

-- Какие колоды уже встретились в текущем запуске (для дедупликации и поиска пропавших).
CREATE TABLE crawl_seen (
	run_id  INTEGER NOT NULL,
	deck_id TEXT NOT NULL,
	PRIMARY KEY (run_id, deck_id)
);

CREATE TABLE crawl_pages (
	run_id     INTEGER NOT NULL,
	start_at   INTEGER NOT NULL,                  -- позиция в списке
	per_page   INTEGER NOT NULL,
	items      INTEGER NOT NULL,
	elapsed_ms INTEGER NOT NULL,
	fetched_at TEXT NOT NULL,
	PRIMARY KEY (run_id, start_at, per_page)
);

CREATE TABLE crawl_errors (
	id      INTEGER PRIMARY KEY,
	run_id  INTEGER NOT NULL,
	deck_id TEXT,
	stage   TEXT NOT NULL,
	message TEXT NOT NULL,
	at      TEXT NOT NULL,
	body    BLOB                                   -- сырой ответ (gzip), если есть
);
`,
	// v2: число фигурок героя (официальные колоды), статистика партий официальных героев.
	`
ALTER TABLE heroes ADD COLUMN quantity INTEGER NOT NULL DEFAULT 1;

-- Партии между официальными героями по данным /api/games/grid (записи игроков на сайте).
-- games/wins — с точки зрения героя hero_slug против opponent_slug; зеркальные матчи не хранятся.
CREATE TABLE official_matchups (
	hero_slug     TEXT NOT NULL,
	opponent_slug TEXT NOT NULL,
	games         INTEGER NOT NULL,
	wins          INTEGER NOT NULL,
	fetched_at    TEXT NOT NULL,
	PRIMARY KEY (hero_slug, opponent_slug)
);

-- Итоги по официальным героям (сумма по всем соперникам, без зеркальных матчей).
CREATE VIEW official_results AS
SELECT hero_slug, SUM(games) AS games, SUM(wins) AS wins,
	CASE WHEN SUM(games) > 0 THEN 1.0 * SUM(wins) / SUM(games) END AS win_rate
FROM official_matchups GROUP BY hero_slug;
`,
}
