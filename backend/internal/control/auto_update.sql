-- Opt-in automatic CS2 updates. empty_since records when a running server last
-- became empty; restart_after starts a server the update stopped once it is done.
ALTER TABLE hosts ADD COLUMN auto_update boolean NOT NULL DEFAULT false;
ALTER TABLE hosts ADD COLUMN empty_since timestamptz;
ALTER TABLE game_updates ADD COLUMN restart_after boolean NOT NULL DEFAULT false;
