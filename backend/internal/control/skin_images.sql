-- Item pictures fetched from Steam once and served by Clutchbase.
CREATE TABLE skin_images (
    hash text PRIMARY KEY CHECK (length(hash) BETWEEN 20 AND 512 AND hash ~ '^[A-Za-z0-9_-]+$'),
    content_type text NOT NULL CHECK (content_type IN ('image/png', 'image/jpeg', 'image/webp')),
    data bytea NOT NULL CHECK (octet_length(data) BETWEEN 1 AND 524288),
    fetched_at timestamptz NOT NULL DEFAULT now()
);

-- Drops after this time are new to the player.
ALTER TABLE player_inventories ADD COLUMN drops_seen_at timestamptz NOT NULL DEFAULT now();
