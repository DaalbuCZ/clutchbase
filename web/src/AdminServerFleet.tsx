import type { Host, Machine } from "./api";
import { connection } from "./api";
import "./AdminOperations.css";
import { Button } from "./ui";
import { Play, Square } from "lucide-react";

export const statusNames: Record<string, string> = {
  uninstalled: "Not installed", installing: "Installing", starting: "Starting",
  running: "Online", stopping: "Stopping", stopped: "Stopped", offline: "Agent offline",
  error: "Error", removing: "Removing",
};

export function mapLabel(map: string): string {
  return map ? map.replace(/^(de|cs|ar)_/, "").replace(/^./, (letter) => letter.toUpperCase()) : "—";
}

// The map the server reports while it runs, otherwise its saved startup map.
// A configured Workshop map replaces the startup map; CS2 does not report it as an official name.
export function serverMapLabel(host: Host): string {
  const map = shownMap(host);
  const workshop = host.settings?.workshopMap;
  return workshop && (!map || map === host.map) ? `Workshop ${workshop}` : mapLabel(map);
}

export function shownMap(host: Host): string {
  const observing = host.online && host.desiredState === "running" && (host.observedState === "running" || host.observedState === "starting");
  return observing ? (host.canObserveMap || host.driver === "simulated" ? host.activeMap : "") : host.map;
}

export function attentionReasons(host: Host): string[] {
  return [
    !host.online ? "Agent disconnected" : "",
    host.error || host.status === "error" ? "Server error" : "",
    host.gameUpdateStatus === "failed" ? "CS2 update failed" : host.gameBuildStatus === "outdated" ? "CS2 update available" : "",
    host.reporterUpdateStatus === "failed" ? "Plugin update failed" : host.reporterUpdateAvailable ? "Plugin update available" : "",
    host.restartPhase === "failed" ? "Restart failed" : "",
    host.accessStatus === "blocked" ? "Access verification blocked" : "",
    host.preset != null && !host.presetApplied ? "Preset awaiting agent" : "",
    host.whitelist != null && !host.whitelistApplied ? "Roster awaiting agent" : "",
  ].filter(Boolean);
}

type Props = {
  hosts: Host[];
  machines: Machine[];
  disabled: boolean;
  busy: string;
  onSelect: (id: string) => void;
  onToggle: (host: Host) => void;
};

// Rows render the canonical snapshot only; Start/Stop appear when the server offers them.
export function AdminServerFleet({ hosts, machines, disabled, busy, onSelect, onToggle }: Props) {
  const machineNames = new Map(machines.map((machine) => [machine.id, machine.name]));
  return (
    <div className="fleet-table-wrap">
      <table className="fleet-table">
        <thead>
          <tr><th>Server</th><th>Status</th><th>Map</th><th>Mode</th><th className="num">Players</th><th>Address</th><th>Machine</th><th aria-label="Actions" /></tr>
        </thead>
        <tbody>
          {hosts.map((host) => {
            const attention = attentionReasons(host);
            const toggle = host.actions.stop ? "Stop" : host.actions.start ? (host.status === "uninstalled" ? "Install & start" : "Start") : "";
            return (
              <tr key={host.id} className={attention.length ? "has-attention" : undefined}>
                <td>
                  <button className="fleet-name" id={`view-server-${host.id}`} aria-label={`Manage ${host.name}`} onClick={() => onSelect(host.id)}>{host.name}</button>
                  {host.driver === "simulated" && <span className="tag">Simulated</span>}
                  {attention.length > 0 && <div className="fleet-attention">{attention.join(" · ")}</div>}
                </td>
                <td><span className={`status status-${host.status}`}><i aria-hidden="true" />{statusNames[host.status] || host.status}</span></td>
                <td>{serverMapLabel(host)}</td>
                <td>{host.mode || "—"}</td>
                {(() => { const count = host.status === "running" && host.players != null && host.maxPlayers != null ? `${host.players}/${host.maxPlayers}` : ""; return <td className={count ? "num has-value" : "num"}>{count || "—"}</td>; })()}
                <td className="mono fleet-address">{connection(host)}</td>
                <td className="fleet-machine">{machineNames.get(host.machineId) || "—"}</td>
                <td className="fleet-actions">
                  {toggle && <Button size="sm" variant={host.actions.stop ? "secondary" : "primary"} icon={host.actions.stop ? Square : Play} disabled={disabled || busy === host.id} onClick={() => onToggle(host)}>{busy === host.id ? "Saving…" : toggle}</Button>}
                </td>
              </tr>
            );
          })}
        </tbody>
      </table>
    </div>
  );
}
