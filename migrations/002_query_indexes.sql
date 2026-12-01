-- +goose Up
CREATE INDEX decks_likes ON decks(likes DESC);
CREATE INDEX decks_source_likes_name ON decks(source, likes DESC, name);
CREATE INDEX deck_metrics_deck ON deck_metrics(deck_id);
CREATE INDEX deck_scores_strength ON deck_scores(strength DESC NULLS LAST);
CREATE INDEX deck_scores_rating ON deck_scores(rating DESC NULLS LAST);
CREATE INDEX cards_deck_idx ON cards(deck_id, idx);
CREATE INDEX heroes_deck_slot ON heroes(deck_id, slot);
CREATE INDEX sidekicks_deck_slot ON sidekicks(deck_id, slot);

-- +goose Down
DROP INDEX sidekicks_deck_slot;
DROP INDEX heroes_deck_slot;
DROP INDEX cards_deck_idx;
DROP INDEX deck_scores_rating;
DROP INDEX deck_scores_strength;
DROP INDEX deck_metrics_deck;
DROP INDEX decks_source_likes_name;
DROP INDEX decks_likes;
