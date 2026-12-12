-- A daily restart time in minutes after midnight UTC, and when the schedule
-- last started a restart.
ALTER TABLE hosts ADD COLUMN restart_daily_minute integer CHECK (restart_daily_minute BETWEEN 0 AND 1439);
ALTER TABLE hosts ADD COLUMN scheduled_restart_at timestamptz;
