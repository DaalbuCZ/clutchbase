import { useState } from "react";
import { connection, type Host } from "./api";
import { Button } from "./ui";

type Props = {
  host: Host;
  disabled: boolean;
  onSave: (address: string, revision: number) => Promise<boolean>;
};

// The address players connect to, such as a LAN, VPN or DNS name. The draft
// keeps the revision it started from and blocks saving once the server moves on.
export function ServerAddress({ host, disabled, onSave }: Props) {
  const [draft, setDraft] = useState<{ value: string; revision: number } | null>(null);
  const [saving, setSaving] = useState(false);
  const stale = draft !== null && draft.revision !== host.revision;
  const value = draft?.value ?? host.address;
  const changed = draft !== null && draft.value.trim() !== host.address;
  const canEdit = !host.removing && !disabled && !saving;
  const save = async () => {
    if (!draft) return;
    setSaving(true);
    if (await onSave(draft.value.trim(), draft.revision)) setDraft(null);
    setSaving(false);
  };
  return (
    <form className="settings-form server-name" onSubmit={(event) => { event.preventDefault(); void save(); }}>
      <div className="settings-row">
        <label>Connect address
          <input aria-label={`Connect address for ${host.name}`} maxLength={253} value={value} disabled={!canEdit} onChange={(event) => setDraft({ value: event.target.value, revision: draft?.revision ?? host.revision })} />
        </label>
        <div className="settings-actions">
          {draft && <Button variant="secondary" disabled={saving} onClick={() => setDraft(null)}>Discard</Button>}
          <Button variant="primary" type="submit" disabled={!canEdit || !changed || stale || !value.trim()}>Save address</Button>
        </div>
      </div>
      <p className="small muted" role="status">
        {stale ? "The server changed while you were editing. Discard to see its current address." : `Players see connect ${connection({ address: value.trim() || host.address, port: host.port })}. Use the address they can reach, such as a VPN or DNS name.`}
      </p>
    </form>
  );
}
