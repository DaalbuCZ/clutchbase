-- Skins are off until an administrator accepts the GSLT risk for a server.
ALTER TABLE hosts ADD COLUMN skins_enabled boolean NOT NULL DEFAULT false,
    ADD COLUMN skins_desired_hash text NOT NULL DEFAULT '' CHECK (skins_desired_hash ~ '^([0-9a-f]{64})?$'),
    ADD COLUMN skins_loaded_hash text NOT NULL DEFAULT '' CHECK (skins_loaded_hash ~ '^([0-9a-f]{64})?$'),
    ADD COLUMN skins_error text NOT NULL DEFAULT '' CHECK (length(skins_error) <= 200);
ALTER TABLE machines ADD COLUMN supports_skins boolean NOT NULL DEFAULT false;
