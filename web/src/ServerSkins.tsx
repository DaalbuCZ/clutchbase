import { useState } from "react";
import type { Host } from "./api";
import { Button } from "./ui";

type Props = {
  host: Host;
  disabled: boolean;
  onSave: (enabled: boolean, revision: number) => Promise<boolean>;
};

const statusText: Record<string, string> = {
  off: "Off.",
  unsupported: "On, but this machine's agent cannot deliver skins. Update the agent.",
  stopped: "On. Loadouts are delivered while the server runs.",
  waiting: "On. Waiting for the server plugin to load the current loadouts.",
  applied: "On. The server has the current loadouts.",
};

// Turning skins on needs an explicit confirmation of the GSLT risk, stamped
// with the revision it was opened on.
export function ServerSkins({ host, disabled, onSave }: Props) {
  const [confirm, setConfirm] = useState<number | null>(null);
  const skins = host.skins ?? { enabled: false, status: "off", error: "" };
  const canChange = !!host.actions.changeSkins && !disabled;
  const stale = confirm !== null && (confirm !== host.revision || !host.actions.changeSkins || skins.enabled);
  return <section className="settings-form" aria-label={`Skins for ${host.name}`}>
    <div className="settings-row">
      <label className="overtime-choice"><input type="checkbox" checked={skins.enabled} disabled={!canChange || confirm !== null}
        onChange={() => { if (skins.enabled) void onSave(false, host.revision); else setConfirm(host.revision); }} /> Apply player skins</label>
    </div>
    {confirm !== null && <div className="team-confirmation" role="group" aria-label={`Turn on skins for ${host.name}`}>
      <p>Valve's server rules forbid giving players items they do not own. Steam can ban this server's game server login token (GSLT) for it. Only use skins on a private server for friends.</p>
      {stale && <p className="error" role="alert">The server changed. Close this confirmation and review its current state.</p>}
      <div className="heading-actions">
        <Button variant="secondary" disabled={stale || disabled} onClick={async () => { if (await onSave(true, confirm)) setConfirm(null); }}>Turn on skins</Button>
        <Button variant="secondary" onClick={() => setConfirm(null)}>Cancel</Button>
      </div>
    </div>}
    <p className={`small ${skins.status === "error" ? "error" : "muted"}`} role="status">
      {skins.status === "error" ? `On, but the server plugin reported: ${skins.error}` : statusText[skins.status] ?? ""}
      {skins.enabled && " Each player's loadout applies while they play: gun and knife skins, gloves, and agents from the next map. New drops are announced in chat. CounterStrikeSharp must have FollowCS2ServerGuidelines set to false."}
    </p>
  </section>;
}
