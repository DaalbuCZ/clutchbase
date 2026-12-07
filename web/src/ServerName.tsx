import { useState } from "react";
import type { Host } from "./api";
import { Button } from "./ui";

type Props = {
  host: Host;
  disabled: boolean;
  onRename: (name: string, revision: number) => Promise<boolean>;
};

// The draft keeps the revision it started from and blocks saving once the server moves on.
export function ServerName({ host, disabled, onRename }: Props) {
  const [draft, setDraft] = useState<{ value: string; revision: number } | null>(null);
  const [saving, setSaving] = useState(false);
  const stale = draft !== null && draft.revision !== host.revision;
  const value = draft?.value ?? host.name;
  const changed = draft !== null && draft.value.trim() !== host.name;
  const canEdit = !host.removing && !disabled && !saving;

  const save = async () => {
    if (!draft) return;
    setSaving(true);
    if (await onRename(draft.value.trim(), draft.revision)) setDraft(null);
    setSaving(false);
  };

  return (
    <form className="settings-form server-name" onSubmit={(event) => { event.preventDefault(); void save(); }}>
      <div className="settings-row">
        <label>Server name
          <input aria-label={`Name for ${host.name}`} maxLength={80} value={value} disabled={!canEdit} onChange={(event) => setDraft({ value: event.target.value, revision: draft?.revision ?? host.revision })} />
        </label>
        <div className="settings-actions">
          {draft && <Button variant="secondary" disabled={saving} onClick={() => setDraft(null)}>Discard</Button>}
          <Button variant="primary" type="submit" disabled={!canEdit || !changed || stale || !value.trim()}>Rename</Button>
        </div>
      </div>
      <p className="small muted" role="status">
        {stale ? "The server changed while you were editing. Discard to see its current name." : host.machineId ? "Also the in-game server name, applied on the next start." : ""}
      </p>
    </form>
  );
}
