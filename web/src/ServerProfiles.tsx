import { Fragment, useState } from "react";
import { Pencil, Plus, Trash2 } from "lucide-react";
import type { GameMode, ServerProfile, ServerSettings } from "./api";
import { Button } from "./ui";
import "./AdminOperations.css";

type Draft = { id: string | null; revision: number; name: string; settings: ServerSettings };

type Props = {
  profiles: ServerProfile[];
  gameModes: GameMode[];
  disabled: boolean;
  onCreate: (body: { name: string; settings: ServerSettings }) => Promise<boolean>;
  onUpdate: (id: string, body: { name: string; settings: ServerSettings; revision: number }) => Promise<boolean>;
  onDelete: (id: string, revision: number) => Promise<boolean>;
};

const workshopPattern = /^[1-9][0-9]{0,19}$/;

export function modeLabel(gameModes: GameMode[], name: string) {
  return gameModes.find((mode) => mode.name === name)?.label ?? name;
}

// Profiles are templates. Edits and deletes carry the revision they were opened
// on and are blocked once the snapshot shows a newer one.
export function ServerProfiles({ profiles, gameModes, disabled, onCreate, onUpdate, onDelete }: Props) {
  const [draft, setDraft] = useState<Draft | null>(null);
  const [confirmDelete, setConfirmDelete] = useState<{ id: string; revision: number } | null>(null);
  const [saving, setSaving] = useState(false);
  const editing = draft?.id ? profiles.find((profile) => profile.id === draft.id) : undefined;
  const stale = !!draft?.id && (!editing || editing.revision !== draft.revision);
  const invalid = !draft || !draft.name.trim() || draft.settings.maxPlayers < 2 || draft.settings.maxPlayers > 64 || (!!draft.settings.workshopMap && !workshopPattern.test(draft.settings.workshopMap));

  const run = async (action: () => Promise<boolean>, done: () => void) => {
    setSaving(true);
    if (await action()) done();
    setSaving(false);
  };
  const save = () => {
    if (!draft) return;
    const settings = { gameMode: draft.settings.gameMode, maxPlayers: draft.settings.maxPlayers, ...(draft.settings.workshopMap ? { workshopMap: draft.settings.workshopMap } : {}) };
    const body = { name: draft.name.trim(), settings };
    void run(() => draft.id ? onUpdate(draft.id, { ...body, revision: draft.revision }) : onCreate(body), () => setDraft(null));
  };
  const change = (patch: Partial<ServerSettings>) => draft && setDraft({ ...draft, settings: { ...draft.settings, ...patch } });
  const busy = disabled || saving;

  const form = draft && (
    <tr className="profile-edit">
      <td><input aria-label="Profile name" maxLength={64} value={draft.name} autoFocus onChange={(event) => setDraft({ ...draft, name: event.target.value })} /></td>
      <td>
        <select aria-label="Profile game mode" value={draft.settings.gameMode} onChange={(event) => {
          const mode = gameModes.find((item) => item.name === event.target.value);
          change({ gameMode: event.target.value, ...(mode ? { maxPlayers: mode.maxPlayers } : {}) });
        }}>
          {gameModes.map((mode) => <option key={mode.name} value={mode.name}>{mode.label}</option>)}
        </select>
      </td>
      <td className="num"><input aria-label="Profile player slots" type="number" min={2} max={64} value={draft.settings.maxPlayers} onChange={(event) => change({ maxPlayers: Number(event.target.value) })} /></td>
      <td><input aria-label="Profile Workshop map" inputMode="numeric" placeholder="Optional file ID" value={draft.settings.workshopMap || ""} onChange={(event) => change({ workshopMap: event.target.value.trim().match(/[?&]id=(\d+)/)?.[1] ?? event.target.value.trim() })} /></td>
      <td className="fleet-actions">
        <Button variant="ghost" size="sm" disabled={saving} onClick={() => setDraft(null)}>Cancel</Button>
        <Button variant="primary" size="sm" disabled={busy || invalid || stale} onClick={save}>{draft.id ? "Save profile" : "Add profile"}</Button>
        {stale && <div className="fleet-attention" role="alert">{editing ? "This profile changed. Cancel to see the current version." : "This profile was removed."}</div>}
      </td>
    </tr>
  );

  return (
    <section className="server-profiles" aria-labelledby="profiles-heading">
      <div className="profiles-head">
        <h2 id="profiles-heading">Server profiles</h2>
        <Button size="sm" icon={Plus} disabled={busy || !!draft || gameModes.length === 0} onClick={() => setDraft({ id: null, revision: 0, name: "", settings: { gameMode: gameModes[0].name, maxPlayers: gameModes[0].maxPlayers } })}>New profile</Button>
      </div>
      {profiles.length === 0 && !draft ? <p className="small muted">Save game mode, slots and a Workshop map under a name, then apply it to any stopped server.</p> : (
        <div className="fleet-table-wrap">
          <table className="fleet-table">
            <thead><tr><th>Profile</th><th>Game mode</th><th className="num">Slots</th><th>Workshop map</th><th className="fleet-actions"><span className="visually-hidden">Actions</span></th></tr></thead>
            <tbody>
              {profiles.map((profile) => draft?.id === profile.id ? <Fragment key={profile.id}>{form}</Fragment> : (
                <tr key={profile.id}>
                  <td><strong>{profile.name}</strong></td>
                  <td>{modeLabel(gameModes, profile.settings.gameMode)}</td>
                  <td className="num">{profile.settings.maxPlayers}</td>
                  <td>{profile.settings.workshopMap || <span className="muted">—</span>}</td>
                  <td className="fleet-actions">
                    {confirmDelete?.id === profile.id ? <>
                      <span className={confirmDelete.revision !== profile.revision ? "small error" : "small"} role={confirmDelete.revision !== profile.revision ? "alert" : undefined}>{confirmDelete.revision !== profile.revision ? "Changed since you asked." : "Delete?"}</span>
                      <Button variant="ghost" size="sm" disabled={saving} onClick={() => setConfirmDelete(null)}>Keep</Button>
                      <Button variant="danger" size="sm" disabled={busy || confirmDelete.revision !== profile.revision} onClick={() => void run(() => onDelete(profile.id, confirmDelete.revision), () => setConfirmDelete(null))}>Confirm delete</Button>
                    </> : <>
                      <Button variant="ghost" size="sm" icon={Pencil} aria-label={`Edit ${profile.name}`} disabled={busy || !!draft} onClick={() => setDraft({ id: profile.id, revision: profile.revision, name: profile.name, settings: profile.settings })}>Edit</Button>
                      <Button variant="ghost" size="sm" icon={Trash2} aria-label={`Delete ${profile.name}`} disabled={busy} onClick={() => setConfirmDelete({ id: profile.id, revision: profile.revision })}>Delete</Button>
                    </>}
                  </td>
                </tr>
              ))}
              {draft && !draft.id && form}
              {draft?.id && !editing && form}
            </tbody>
          </table>
        </div>
      )}
    </section>
  );
}
