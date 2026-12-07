import type { MatchRoom } from "./api";
import { matchRoomStatus } from "./api";
import { mapLabel } from "./AdminServerFleet";
import "./AdminOperations.css";

// A compact list of rooms; all controls live on the selected room's page.
export function MatchTable({ matches, onSelect }: { matches: MatchRoom[]; onSelect: (id: string) => void }) {
  return (
    <div className="fleet-table-wrap">
      <table className="fleet-table">
        <thead>
          <tr><th>Room</th><th>Status</th><th>Server</th><th>Map</th><th className="num">Size</th><th className="num">Joined</th><th className="num">Ready</th></tr>
        </thead>
        <tbody>
          {matches.map((match) => {
            const status = matchRoomStatus(match);
            const attention = match.loadStatus === "failed" || match.cancelStatus === "failed";
            return (
              <tr key={match.id} id={`match-room-${match.id}`} className={attention || match.canLoad ? "has-attention" : undefined}>
                <td>
                  <button className="fleet-name" aria-label={`Manage ${match.title}`} onClick={() => onSelect(match.id)}>{match.title}</button>
                  {match.canLoad && <div className="fleet-attention">Ready to load</div>}
                </td>
                <td><span className={`status status-${status.state}`}><i aria-hidden="true" />{status.label}</span></td>
                <td className="fleet-machine">{match.hostName}</td>
                <td>{mapLabel(match.map)}</td>
                <td className="num">{match.playersPerSide}v{match.playersPerSide}</td>
                <td className="num has-value">{match.players}/{match.playersPerSide * 2}</td>
                <td className="num has-value">{match.ready}</td>
              </tr>
            );
          })}
        </tbody>
      </table>
    </div>
  );
}
