import { useState } from "react";
import type { Host } from "./api";
import { Button } from "./ui";

type Props = {
  host: Host;
  disabled: boolean;
  onSave: (minute: number | null, revision: number) => Promise<boolean>;
};

const pad = (value: number) => String(value).padStart(2, "0");
const clock = (minute: number) => `${pad(Math.floor(minute / 60))}:${pad(minute % 60)}`;
// The API stores minutes after midnight UTC; the form uses this browser's time zone.
const offset = () => new Date().getTimezoneOffset();
const toLocal = (utc: number) => (((utc - offset()) % 1440) + 1440) % 1440;
const toUTC = (local: number) => (((local + offset()) % 1440) + 1440) % 1440;

// The draft keeps the revision it started from and blocks saving once the server moves on.
export function RestartSchedule({ host, disabled, onSave }: Props) {
  const [draft, setDraft] = useState<{ value: string; revision: number } | null>(null);
  const [saving, setSaving] = useState(false);
  const saved = host.restartDailyMinute ?? null;
  const stale = draft !== null && draft.revision !== host.revision;
  const value = draft?.value ?? (saved === null ? "" : clock(toLocal(saved)));
  const parsed = /^(\d{2}):(\d{2})$/.exec(value);
  const minute = parsed ? toUTC(Number(parsed[1]) * 60 + Number(parsed[2])) : null;
  const canEdit = !!host.actions.changeRestartSchedule && !disabled && !saving;

  const save = async (next: number | null) => {
    setSaving(true);
    if (await onSave(next, draft?.revision ?? host.revision)) setDraft(null);
    setSaving(false);
  };

  return (
    <form className="settings-form" onSubmit={(event) => { event.preventDefault(); if (minute !== null) void save(minute); }}>
      <div className="settings-row">
        <label>Daily restart
          <input type="time" aria-label={`Daily restart time for ${host.name}`} value={value} disabled={!canEdit} onChange={(event) => setDraft({ value: event.target.value, revision: draft?.revision ?? host.revision })} />
        </label>
        <div className="settings-actions">
          {draft && <Button variant="secondary" disabled={saving} onClick={() => setDraft(null)}>Discard</Button>}
          {saved !== null && !draft && <Button variant="secondary" disabled={!canEdit} onClick={() => void save(null)}>Turn off</Button>}
          <Button variant="primary" type="submit" disabled={!canEdit || !draft || stale || minute === null || minute === saved}>Save</Button>
        </div>
      </div>
      <p className="small muted" role="status">
        {stale ? "The server changed while you were editing. Discard to see its current schedule." :
          saved !== null ? `Restarts once a day after ${clock(toLocal(saved))} your time (${clock(saved)} UTC), when nobody has been on the server for 5 minutes and no match room is open. Skipped if that does not happen within 6 hours.` :
          host.actions.changeRestartSchedule ? "Off." : "Requires a restart-capable machine agent."}
      </p>
    </form>
  );
}
