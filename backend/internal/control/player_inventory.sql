-- A player's public CS2 inventory as last read from Steam. items holds only
-- weapon, knife and glove skins; private or failed reads keep the status.
CREATE TABLE player_inventories (
    steam_id text PRIMARY KEY REFERENCES players(steam_id) ON DELETE CASCADE,
    status text NOT NULL DEFAULT '' CHECK (status IN ('', 'public', 'private', 'unavailable')),
    items jsonb NOT NULL DEFAULT '[]',
    total integer NOT NULL DEFAULT 0 CHECK (total >= 0),
    items_at timestamptz,
    checked_at timestamptz,
    refresh_started_at timestamptz NOT NULL DEFAULT now()
);
