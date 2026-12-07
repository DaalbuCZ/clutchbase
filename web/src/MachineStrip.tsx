import { useState } from "react";
import { Button } from "./ui";
import type { Host, Machine } from "./api";
import { MachineResources } from "./MachineResources";
import "./AdminOperations.css";

type Props = {
  machines: Machine[];
  hosts: Host[];
  live: boolean;
  unavailable: boolean;
  busy: string;
  onReplaceToken: (machineId: string) => void;
  onStopAll: (machineId: string, targets: Host[]) => Promise<void>;
  onRemove: (machineId: string) => Promise<boolean>;
};

function storageSize(bytes: number) {
  const unit = bytes >= 1024 ** 4 ? "TiB" : "GiB";
  return `${(bytes / (unit === "TiB" ? 1024 ** 4 : 1024 ** 3)).toFixed(1)} ${unit}`;
}

// Identifies the stoppable servers and their revisions at the moment a confirmation opened.
const stopKey = (hosts: Host[]) => hosts.map((host) => `${host.id}:${host.revision}`).sort().join(",");

// One row per machine. Confirmations remember what they were opened on and block once the snapshot moves past it.
export function MachineStrip({ machines, hosts, live, unavailable, busy, onReplaceToken, onStopAll, onRemove }: Props) {
  const [confirmStopAll, setConfirmStopAll] = useState<{ machineId: string; key: string } | null>(null);
  const [confirmRemoval, setConfirmRemoval] = useState("");

  return (
    <div className="machine-strip" aria-label="Machines">
      {machines.map((m) => {
        const targets = hosts.filter((host) => host.machineId === m.id && host.actions.stop);
        const key = stopKey(targets);
        const stopStale = confirmStopAll?.machineId === m.id && confirmStopAll.key !== key;
        return (
          <div key={m.id}>
            <span className={`status ${m.online ? "status-running" : m.lastSeen ? "status-offline" : ""}`}><i aria-hidden="true" /><strong>{m.name}</strong></span>
            <span className="machine-meta mono">{m.address}</span>
            <span className="machine-meta">{m.online ? (m.driver === "simulated" ? "Simulated agent" : "Agent connected") : m.lastSeen ? "Agent disconnected" : "Waiting for agent"}</span>
            {m.online && m.driver === "managed" && <span className="machine-meta">{m.storage ? `${storageSize(m.storage.availableBytes)} free of ${storageSize(m.storage.totalBytes)}` : "Storage unavailable"}</span>}
            <MachineResources machine={m} live={live} />
            <button className="text-button" disabled={unavailable || !!busy} onClick={() => onReplaceToken(m.id)}>Replace agent token</button>
            {confirmStopAll?.machineId !== m.id ? targets.length > 1 && <button className="text-button" disabled={unavailable || !!busy} onClick={() => setConfirmStopAll({ machineId: m.id, key })}>Stop all ({targets.length})</button> : (
              <div role="group" aria-label={`Stop all servers on ${m.name}`} className="machine-removal">
                {stopStale ? <p className="small error" role="alert">The servers on this machine changed. Cancel and review them.</p> : <p className="small muted">Stop {targets.map((host) => host.name).join(", ")}? Connected players are disconnected.</p>}
                <div className="heading-actions">
                  <Button variant="secondary" disabled={busy === `machine:${m.id}`} onClick={() => setConfirmStopAll(null)}>Cancel</Button>
                  <Button variant="secondary" disabled={unavailable || !!busy || stopStale || targets.length === 0} onClick={() => void onStopAll(m.id, targets).then(() => setConfirmStopAll(null))}>Confirm stop all</Button>
                </div>
              </div>
            )}
            {m.remove && confirmRemoval !== m.id && <button className="text-button" disabled={unavailable || !!busy} onClick={() => setConfirmRemoval(m.id)}>Remove machine</button>}
            {confirmRemoval === m.id && (
              <div role="group" aria-label={`Remove ${m.name}`} className="machine-removal">
                {m.remove ? <p className="small muted">Remove {m.name}? Its agent token stops working. Files on the machine are kept.</p> : <p className="small error" role="alert">This machine has servers again. Cancel and review it.</p>}
                <div className="heading-actions">
                  <Button variant="secondary" disabled={busy === `machine:${m.id}`} onClick={() => setConfirmRemoval("")}>Cancel</Button>
                  <Button variant="secondary" disabled={unavailable || !!busy || !m.remove} onClick={() => void onRemove(m.id).then((done) => { if (done) setConfirmRemoval(""); })}>Confirm removal</Button>
                </div>
              </div>
            )}
          </div>
        );
      })}
    </div>
  );
}
