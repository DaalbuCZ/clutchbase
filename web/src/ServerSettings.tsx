import { useState } from "react";
import type { GameMode, Host, ServerProfile, ServerSettings as Settings } from "./api";
import { sameSettings } from "./api";
import { Button } from "./ui";
import { KeyRound, Shuffle } from "lucide-react";

type Draft = Settings & { revision: number };

type Props = {
  host: Host;
  gameModes: GameMode[];
  profiles?: ServerProfile[];
  disabled: boolean;
  onSave: (settings: Settings, revision: number) => Promise<boolean>;
  onPassword: (body: { password?: string; generate?: boolean }, revision: number) => Promise<boolean>;
  onCreateProfile?: (body: { name: string; settings: Settings }) => Promise<boolean>;
};

// Accepts a bare published file ID or a Workshop page link and keeps only the ID.
function workshopID(value: string): string {
  const trimmed = value.trim();
  return trimmed.match(/[?&]id=(\d+)/)?.[1] ?? trimmed;
}

// Drafts remember the revision they were started from. When the server moves
// past it, the draft is discarded if untouched, or blocked from saving if edited.
export function ServerSettings({ host, gameModes, profiles = [], disabled, onSave, onPassword, onCreateProfile }: Props) {
  const [draft, setDraft] = useState<Draft | null>(null);
  const [password, setPassword] = useState<{ value: string; revision: number } | null>(null);
  const [saving, setSaving] = useState(false);
  const [profileName, setProfileName] = useState<string | null>(null);
  const shown = draft ?? { ...host.settings, revision: host.revision };
  const stale = draft !== null && draft.revision !== host.revision;
  const changed = draft !== null && (draft.gameMode !== host.settings.gameMode || draft.maxPlayers !== host.settings.maxPlayers || (draft.workshopMap || "") !== (host.settings.workshopMap || ""));
  const workshopInvalid = !!shown.workshopMap && !/^[1-9][0-9]{0,19}$/.test(shown.workshopMap);
  const workshopUnsupported = !!shown.workshopMap && !host.canWorkshop && (draft?.workshopMap || "") !== (host.settings?.workshopMap || "");
  const matchingProfile = profiles.find((profile) => sameSettings(profile.settings, shown));
  const canEdit = !!host.actions.changeSettings && !disabled && !saving;
  const canPassword = !!host.actions.changePassword && !disabled && !saving;
  const passwordStale = password !== null && password.revision !== host.revision;

  const edit = (patch: Partial<Settings>) => setDraft({ ...shown, ...patch, revision: draft?.revision ?? host.revision });
  const save = async () => {
    if (!draft) return;
    setSaving(true);
    if (await onSave({ gameMode: draft.gameMode, maxPlayers: draft.maxPlayers, ...(draft.workshopMap ? { workshopMap: draft.workshopMap } : {}) }, draft.revision)) setDraft(null);
    setSaving(false);
  };
  // Saves what the form shows, so an unsaved draft can become a profile without being applied.
  const saveProfile = async () => {
    if (!onCreateProfile || !profileName?.trim()) return;
    setSaving(true);
    const settings = { gameMode: shown.gameMode, maxPlayers: shown.maxPlayers, ...(shown.workshopMap ? { workshopMap: shown.workshopMap } : {}) };
    if (await onCreateProfile({ name: profileName.trim(), settings })) setProfileName(null);
    setSaving(false);
  };
  const submitPassword = async (body: { password?: string; generate?: boolean }) => {
    setSaving(true);
    if (await onPassword(body, password?.revision ?? host.revision)) setPassword(null);
    setSaving(false);
  };

  return (
    <div className="settings-form">
      {profiles.length > 0 && <label className="settings-profile">Profile
        <select aria-label={`Profile for ${host.name}`} value={matchingProfile?.id ?? ""} disabled={!canEdit} onChange={(event) => {
          const profile = profiles.find((item) => item.id === event.target.value);
          if (profile) edit({ gameMode: profile.settings.gameMode, maxPlayers: profile.settings.maxPlayers, workshopMap: profile.settings.workshopMap || "" });
        }}>
          {!matchingProfile && <option value="">Custom settings</option>}
          {profiles.map((profile) => <option key={profile.id} value={profile.id}>{profile.name}</option>)}
        </select>
      </label>}
      <div className="settings-row">
        <label>Game mode
          <select aria-label={`Game mode for ${host.name}`} value={shown.gameMode} disabled={!canEdit} onChange={(event) => {
            const mode = gameModes.find((item) => item.name === event.target.value);
            edit({ gameMode: event.target.value, ...(mode ? { maxPlayers: mode.maxPlayers } : {}) });
          }}>
            {gameModes.map((mode) => <option key={mode.name} value={mode.name}>{mode.label}</option>)}
          </select>
        </label>
        <label>Player slots
          <input aria-label={`Player slots for ${host.name}`} type="number" min={2} max={64} value={shown.maxPlayers} disabled={!canEdit} onChange={(event) => edit({ maxPlayers: Number(event.target.value) })} />
        </label>
      </div>
      {(host.canWorkshop || !!host.settings?.workshopMap) && <label className="settings-workshop">Workshop map
        <input aria-label={`Workshop map for ${host.name}`} type="text" inputMode="numeric" autoComplete="off" spellCheck={false} placeholder="File ID or steamcommunity.com link · empty for the startup map" value={shown.workshopMap || ""} disabled={!canEdit || !host.canWorkshop}
          onChange={(event) => edit({ workshopMap: workshopID(event.target.value) })} />
      </label>}
      {workshopUnsupported && <p className="small error" role="alert">This machine's agent cannot load Workshop maps. Update it or pick a profile without one.</p>}
      {workshopInvalid && <p className="small error" role="alert">Use the numeric file ID from the Workshop page link (…?id=123456).</p>}
      <div className="settings-actions settings-save">
        {onCreateProfile && profileName === null && !matchingProfile && <Button variant="ghost" disabled={disabled || saving || stale || workshopInvalid} onClick={() => setProfileName("")}>Save as profile</Button>}
        {onCreateProfile && profileName !== null && <>
          <input aria-label="New profile name" maxLength={64} placeholder="Profile name" value={profileName} autoFocus onChange={(event) => setProfileName(event.target.value)} />
          <Button variant="secondary" disabled={saving} onClick={() => setProfileName(null)}>Cancel</Button>
          <Button variant="secondary" disabled={disabled || saving || stale || workshopInvalid || !profileName.trim()} onClick={() => void saveProfile()}>Save profile</Button>
        </>}
        {draft && <Button variant="secondary" disabled={saving} onClick={() => setDraft(null)}>Discard</Button>}
        <Button variant="primary" disabled={!canEdit || !changed || stale || workshopInvalid || workshopUnsupported} onClick={() => void save()}>Save game settings</Button>
      </div>
      <p className="small muted" role="status">
        {saving ? "Saving…" : stale ? "The server changed while you were editing. Discard to see its current settings." :
          !host.settingsApplied ? "Waiting for the agent to apply these settings · Start is blocked" :
          !host.actions.changeSettings ? "Stop the server to change game settings." : "Applied on the agent; used from the next start."}
      </p>
      <div className="settings-row">
        <label>Join password
          <input aria-label={`New join password for ${host.name}`} type="text" autoComplete="off" spellCheck={false} placeholder="New password" value={password?.value ?? ""} disabled={!canPassword} onChange={(event) => setPassword({ value: event.target.value, revision: password?.revision ?? host.revision })} />
        </label>
        <div className="settings-actions">
          <Button variant="secondary" icon={Shuffle} disabled={!canPassword || passwordStale} onClick={() => void submitPassword({ generate: true })}>Generate</Button>
          <Button variant="secondary" disabled={!canPassword || passwordStale} onClick={() => void submitPassword({ password: "" })}>Remove password</Button>
          <Button variant="primary" icon={KeyRound} disabled={!canPassword || passwordStale || !password?.value} onClick={() => void submitPassword({ password: password?.value })}>Set password</Button>
        </div>
      </div>
      <p className="small muted" role="status">
        {passwordStale ? "The server changed while you were typing. Clear the field and try again." :
          host.passwordChangePending ? "New password waiting for the agent · Start is blocked" :
          !host.actions.changePassword ? "Stop the server to change its join password." : "Reveal the current password under Player access."}
      </p>
    </div>
  );
}
