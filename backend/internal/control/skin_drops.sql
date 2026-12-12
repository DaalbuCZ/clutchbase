-- Kills and damage per weapon from automatically reported results.
CREATE TABLE match_player_weapons (
    match_id text NOT NULL,
    steam_id text NOT NULL,
    weapon text NOT NULL CHECK (weapon ~ '^[a-z0-9_]{1,40}$'),
    kills integer NOT NULL CHECK (kills BETWEEN 0 AND 999),
    damage integer NOT NULL CHECK (damage BETWEEN 0 AND 99999),
    PRIMARY KEY (match_id, steam_id, weapon),
    FOREIGN KEY (match_id, steam_id) REFERENCES match_room_players(match_id, steam_id) ON DELETE CASCADE
);
CREATE INDEX match_player_weapons_by_player ON match_player_weapons(steam_id);

-- The one set of drop rules. Rarity weights are relative; 0 turns a rarity off.
CREATE TABLE skin_drop_rules (
    id boolean PRIMARY KEY DEFAULT true CHECK (id),
    enabled boolean NOT NULL DEFAULT true,
    chance smallint NOT NULL DEFAULT 35 CHECK (chance BETWEEN 0 AND 100),
    guarantee_after smallint NOT NULL DEFAULT 4 CHECK (guarantee_after BETWEEN 0 AND 50),
    weekly_limit smallint NOT NULL DEFAULT 3 CHECK (weekly_limit BETWEEN 0 AND 50),
    weight_consumer integer NOT NULL DEFAULT 0 CHECK (weight_consumer BETWEEN 0 AND 10000),
    weight_industrial integer NOT NULL DEFAULT 0 CHECK (weight_industrial BETWEEN 0 AND 10000),
    weight_milspec integer NOT NULL DEFAULT 6000 CHECK (weight_milspec BETWEEN 0 AND 10000),
    weight_restricted integer NOT NULL DEFAULT 2500 CHECK (weight_restricted BETWEEN 0 AND 10000),
    weight_classified integer NOT NULL DEFAULT 1100 CHECK (weight_classified BETWEEN 0 AND 10000),
    weight_covert integer NOT NULL DEFAULT 400 CHECK (weight_covert BETWEEN 0 AND 10000),
    revision bigint NOT NULL DEFAULT 0,
    CHECK (weight_consumer + weight_industrial + weight_milspec + weight_restricted + weight_classified + weight_covert > 0)
);
INSERT INTO skin_drop_rules DEFAULT VALUES;

-- One decision per player per completed match, so a result is never rolled twice.
CREATE TABLE skin_drop_rolls (
    match_id text NOT NULL REFERENCES match_rooms(id) ON DELETE CASCADE,
    steam_id text NOT NULL REFERENCES players(steam_id) ON DELETE CASCADE,
    outcome text NOT NULL CHECK (outcome IN ('dropped', 'unlucky', 'limit', 'complete', 'disabled')),
    rolled_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (match_id, steam_id)
);
CREATE INDEX skin_drop_rolls_by_player ON skin_drop_rolls(steam_id, rolled_at);

-- Clutchbase skins: always 0.0 float, one per weapon per player.
CREATE TABLE player_skin_drops (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    steam_id text NOT NULL REFERENCES players(steam_id) ON DELETE CASCADE,
    match_id text REFERENCES match_rooms(id) ON DELETE SET NULL,
    weapon text NOT NULL CHECK (weapon ~ '^[a-z0-9_]{1,48}$'),
    def_index integer NOT NULL CHECK (def_index BETWEEN 1 AND 65535),
    paint integer NOT NULL CHECK (paint BETWEEN 1 AND 99999),
    name text NOT NULL CHECK (length(name) BETWEEN 1 AND 120),
    rarity text NOT NULL CHECK (rarity IN ('consumer', 'industrial', 'milspec', 'restricted', 'classified', 'covert')),
    seed integer NOT NULL CHECK (seed BETWEEN 0 AND 1000),
    dropped_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (steam_id, weapon)
);
CREATE INDEX player_skin_drops_recent ON player_skin_drops(dropped_at DESC);

ALTER TABLE player_loadouts DROP CONSTRAINT player_loadouts_asset_id_check;
ALTER TABLE player_loadouts ADD CONSTRAINT player_loadouts_asset_id_check
    CHECK (asset_id = '' OR asset_id ~ '^[0-9]{1,20}$' OR asset_id ~ '^d[0-9]{1,18}$');
