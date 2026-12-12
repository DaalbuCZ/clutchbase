ALTER TABLE hosts ADD COLUMN game_mode text NOT NULL DEFAULT 'competitive' CHECK (game_mode IN ('competitive','casual','wingman','deathmatch','armsrace'));
ALTER TABLE hosts ADD COLUMN max_players_setting integer NOT NULL DEFAULT 10 CHECK (max_players_setting BETWEEN 2 AND 64);
ALTER TABLE hosts ADD COLUMN applied_settings_hash text NOT NULL DEFAULT '' CHECK (applied_settings_hash = '' OR applied_settings_hash ~ '^[0-9a-f]{64}$');
ALTER TABLE machines ADD COLUMN supports_settings boolean NOT NULL DEFAULT false;
-- A pending join password exists only until the agent acknowledges it.
CREATE TABLE server_password_changes (
  host_id text PRIMARY KEY REFERENCES hosts(id) ON DELETE CASCADE,
  id text NOT NULL CHECK (id ~ '^[A-Z2-7]{26}$'),
  password text NOT NULL CHECK (length(password) <= 64),
  requested_at timestamptz NOT NULL DEFAULT now()
);
CREATE TRIGGER server_password_changes_workspace_changed AFTER INSERT OR UPDATE OR DELETE ON server_password_changes
FOR EACH STATEMENT EXECUTE FUNCTION notify_workspace_change();
