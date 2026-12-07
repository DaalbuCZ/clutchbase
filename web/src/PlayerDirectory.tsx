import { useState } from "react";
import { Copy } from "lucide-react";
import { Button } from "./ui";
import "./AdminOperations.css";

type Player = { steamId: string; gameName: string };
type Server = { id: string; name: string; whitelist: string[] | null };

// Everyone who has signed in, with the servers whose whitelist already includes them.
export function PlayerDirectory({ players, servers = [] }: { players: Player[]; servers?: Server[] }) {
  const [search, setSearch] = useState("");
  const [notice, setNotice] = useState("");
  const query = search.trim().toLocaleLowerCase();
  const shown = players.filter((player) => `${player.gameName} ${player.steamId}`.toLocaleLowerCase().includes(query));
  const copy = (player: Player) => void Promise.resolve().then(() => navigator.clipboard.writeText(player.steamId))
    .then(() => setNotice(`Copied SteamID for ${player.gameName || player.steamId}.`))
    .catch(() => setNotice(`Copy failed. Select the displayed SteamID ${player.steamId}.`));
  return <>
    <div className="fleet-toolbar">
      <input type="search" aria-label="Search players" value={search} onChange={(event) => setSearch(event.target.value)} placeholder="Name or SteamID" />
      <span className="fleet-count" role="status">{shown.length} of {players.length} players</span>
    </div>
    {notice && <p role="status" className="small muted">{notice}</p>}
    {players.length === 0 ? <p className="muted">No players yet. Players appear here after signing in with Steam.</p> : shown.length === 0 ? <p className="muted">No players match your search.</p> : <div className="fleet-table-wrap"><table className="fleet-table">
      <thead><tr><th>Player</th><th>SteamID</th><th>Whitelisted on</th><th className="fleet-actions"><span className="visually-hidden">Copy</span></th></tr></thead>
      <tbody>{shown.map((player) => {
        const access = servers.filter((server) => server.whitelist?.includes(player.steamId)).map((server) => server.name);
        return <tr key={player.steamId}>
          <td><strong>{player.gameName || "Unnamed player"}</strong></td>
          <td className="fleet-address"><code>{player.steamId}</code></td>
          <td className="fleet-machine">{access.length ? access.join(", ") : "—"}</td>
          <td className="fleet-actions"><Button variant="ghost" size="sm" icon={Copy} aria-label={`Copy SteamID for ${player.gameName || player.steamId}`} onClick={() => copy(player)}>Copy</Button></td>
        </tr>;
      })}</tbody>
    </table></div>}
  </>;
}
