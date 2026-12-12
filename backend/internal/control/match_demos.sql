-- Demos MatchZy recorded for a finished match, stored under CLUTCHBASE_DEMO_DIR/<match ID>/.
CREATE TABLE match_demos (
    match_id text NOT NULL REFERENCES match_rooms(id) ON DELETE CASCADE,
    name text NOT NULL CHECK (name ~ '^[A-Za-z0-9][A-Za-z0-9_.-]{0,119}\.dem$'),
    size bigint NOT NULL CHECK (size > 0),
    uploaded_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (match_id, name)
);
CREATE TRIGGER match_demos_workspace_changed AFTER INSERT OR UPDATE OR DELETE ON match_demos
FOR EACH STATEMENT EXECUTE FUNCTION notify_workspace_change();
