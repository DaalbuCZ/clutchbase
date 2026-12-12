-- Named game settings an administrator applies to stopped servers. A profile
-- is only a template: applying it saves ordinary server settings.
CREATE TABLE server_profiles (
  id text PRIMARY KEY CHECK (id ~ '^[A-Z2-7]{26}$'),
  name text NOT NULL CHECK (length(name) BETWEEN 1 AND 64),
  game_mode text NOT NULL CHECK (game_mode IN ('competitive','casual','wingman','deathmatch','armsrace')),
  max_players integer NOT NULL CHECK (max_players BETWEEN 2 AND 64),
  workshop_map text NOT NULL DEFAULT '' CHECK (workshop_map = '' OR workshop_map ~ '^[1-9][0-9]{0,19}$'),
  revision bigint NOT NULL DEFAULT 1,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX server_profiles_name ON server_profiles (lower(name));
CREATE TRIGGER server_profiles_workspace_changed AFTER INSERT OR UPDATE OR DELETE ON server_profiles
FOR EACH STATEMENT EXECUTE FUNCTION notify_workspace_change();
