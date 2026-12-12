import type { ReactNode } from "react";
import { Check, Copy, Play } from "lucide-react";
import type { PlayerMatch, PlayerServer } from "./api";
import { connection, matchRoomStatus, steamConnect } from "./api";
import { mapLabel } from "./AdminServerFleet";
import { Button, LinkButton } from "./ui";
import "./AdminOperations.css";
import "./PlayerJoin.css";

type ServerTableProps = {
  servers: PlayerServer[];
  rooms: PlayerMatch[];
  live: boolean;
  onCopy: (server: PlayerServer) => void;
  onRoom: (id: string) => void;
};

// Servers shared with the player. The copy button is the whole join flow for casual play.
export function PlayerServerTable({ servers, rooms, live, onCopy, onRoom }: ServerTableProps) {
  return (
    <div className="fleet-table-wrap">
      <table className="fleet-table player-server-table">
        <thead>
          <tr><th>Server</th><th>Status</th><th>Map</th><th>Mode</th><th className="num">Players</th><th>Room</th><th className="fleet-actions"><span className="visually-hidden">Join</span></th></tr>
        </thead>
        <tbody>
          {servers.map((server) => {
            const room = rooms.find((match) => match.hostId === server.id && match.status === "open");
            const state = server.canJoin ? "running" : server.status;
            const notes = [
              !server.canJoin && server.joinBlocker,
              server.gameBuildStatus === "outdated" && `${live ? "" : "Last reported: "}CS2 server update available. Connections may fail until the host updates it.`,
              server.matchPhase === "paused" ? "Match paused" : server.matchPhase === "live" ? "Match live" : "",
            ].filter(Boolean) as string[];
            return (
              <tr key={server.id} className={!server.canJoin && server.joinBlocker ? "has-attention" : undefined}>
                <td>
                  <strong>{server.name}</strong>{server.simulated && <span className="tag">Simulated</span>}
                  <div className="fleet-address">{connection(server)}</div>
                  {server.status === "running" && !!server.playerNames?.length && <div className="small muted">In game: {server.playerNames.join(", ")}</div>}
                  {notes.map((note) => <div className="fleet-attention" key={note}>{note}</div>)}
                </td>
                <td><span className={`status status-${state}`}><i aria-hidden="true" />{!live ? "Last reported: " : ""}{server.canJoin ? "Ready to join" : server.status}</span></td>
                <td>{server.workshopMap ? `Workshop ${server.workshopMap}` : server.map ? mapLabel(server.map) : "—"}</td>
                <td>{server.mode || "—"}</td>
                <td className="num has-value">{server.status === "running" && server.players != null && server.maxPlayers != null ? `${server.players}/${server.maxPlayers}` : "—"}</td>
                <td>{room ? <button className="fleet-name" onClick={() => onRoom(room.id)}>{room.title}</button> : <span className="muted">—</span>}</td>
                <td className="fleet-actions">
                  {live && server.canJoin && <LinkButton variant="primary" size="sm" icon={Play} href={steamConnect(server)} aria-label={`Join ${server.name} in CS2`}>Join</LinkButton>}
                  <Button variant="secondary" size="sm" icon={Copy} disabled={!live || !server.canJoin} onClick={() => onCopy(server)}>Copy join command</Button>
                </td>
              </tr>
            );
          })}
        </tbody>
      </table>
    </div>
  );
}

// Rooms the player can see. Rooms they are in come first and show their side.
export function PlayerMatchTable({ matches, onSelect }: { matches: PlayerMatch[]; onSelect: (id: string) => void }) {
  const ordered = [...matches].sort((a, b) => Number(b.joined) - Number(a.joined));
  return (
    <div className="fleet-table-wrap">
      <table className="fleet-table">
        <thead>
          <tr><th>Room</th><th>Status</th><th>Server</th><th>Map</th><th className="num">CT</th><th className="num">T</th><th>You</th></tr>
        </thead>
        <tbody>
          {ordered.map((match) => {
            const status = matchRoomStatus(match);
            return (
              <tr key={match.id} id={`match-room-${match.id}`} className={match.joined && match.status === "open" ? "is-mine" : undefined}>
                <td><button className="fleet-name" aria-label={`Open ${match.title}`} onClick={() => onSelect(match.id)}>{match.title}</button></td>
                <td><span className={`status status-${status.state}`}><i aria-hidden="true" />{status.label}</span></td>
                <td className="fleet-machine">{match.hostName}</td>
                <td>{mapLabel(match.map)}</td>
                <td className="num">{match.ctPlayers}/{match.playersPerSide}</td>
                <td className="num">{match.tPlayers}/{match.playersPerSide}</td>
                <td>{match.joined ? `${match.mySide.toUpperCase()} · ${match.myReady ? "ready" : "not ready"}` : <span className="muted">—</span>}</td>
              </tr>
            );
          })}
        </tbody>
      </table>
    </div>
  );
}

type Step = { label: string; state: "done" | "current" | "todo" };

// The four steps every friend goes through, derived only from the room snapshot.
export function joinSteps(match: PlayerMatch, server: PlayerServer | undefined): Step[] {
  const loaded = match.loadStatus === "complete" && !match.setupUnloaded;
  const loading = match.loadStatus === "pending";
  const readyDone = match.myReady || loaded || loading;
  const steps: [string, boolean][] = [
    ["Pick a side", match.joined],
    ["Ready up", match.joined && readyDone],
    ["Load match", loaded],
    ["Connect", false],
  ];
  const current = steps.findIndex(([, done]) => !done);
  return steps.map(([label, done], index) => ({
    label,
    state: done ? "done" : index === current && (index < 3 || (match.joined && !!server?.canJoin)) ? "current" : "todo",
  }));
}

export function JoinSteps({ steps, nextStep, children }: { steps: Step[]; nextStep: string; children?: ReactNode }) {
  return (
    <section className="join-panel" aria-label="Your progress">
      <ol className="join-steps">
        {steps.map((step, index) => (
          <li key={step.label} className={`join-step join-step-${step.state}`} aria-current={step.state === "current" ? "step" : undefined}>
            <span className="join-step-mark" aria-hidden="true">{step.state === "done" ? <Check className="icon" /> : index + 1}</span>
            {step.label}
          </li>
        ))}
      </ol>
      <p className="join-next" role="status">{nextStep}</p>
      {children && <div className="join-actions">{children}</div>}
    </section>
  );
}
