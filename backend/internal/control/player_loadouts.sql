-- A player's chosen skin per weapon slot and team. asset_id '' chooses the
-- default (unpainted) item; a missing row falls back to the first inventory skin.
CREATE TABLE player_loadouts (
    steam_id text NOT NULL REFERENCES players(steam_id) ON DELETE CASCADE,
    team text NOT NULL CHECK (team IN ('ct', 't')),
    slot text NOT NULL CHECK (slot ~ '^[a-z0-9_]{1,48}$'),
    asset_id text NOT NULL CHECK (asset_id = '' OR asset_id ~ '^[0-9]{1,20}$'),
    PRIMARY KEY (steam_id, team, slot)
);
ALTER TABLE player_inventories ADD COLUMN loadout_revision bigint NOT NULL DEFAULT 0;
