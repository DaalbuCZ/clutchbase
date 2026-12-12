import { Fragment, useEffect, useState } from "react";
import { Copy, Package } from "lucide-react";
import { request } from "./api";
import { Button } from "./ui";
import { ItemGrid } from "./ItemImage";
import { itemTile, type InventoryItem } from "./PlayerSkins";
import "./AdminOperations.css";

type Player = { steamId: string; gameName: string };
type Server = { id: string; name: string; whitelist: string[] | null };

type PlayerItems = { status: "" | "public" | "private" | "unavailable"; items: InventoryItem[]; drops: InventoryItem[]; itemsAt: string | null };

// A player's drops and the Steam items they last read, loaded when opened.
function PlayerItemsPanel({ token, player }: { token: string; player: Player }) {
  const [items, setItems] = useState<PlayerItems | null>(null);
  const [error, setError] = useState("");
  useEffect(() => {
    let active = true;
    request<PlayerItems>(token, `/players/${player.steamId}/items`).then((value) => { if (active) setItems(value); }, (err) => { if (active) setError(err instanceof Error ? err.message : "Items unavailable"); });
    return () => { active = false; };
  }, [token, player.steamId]);
  if (error) return <p className="error" role="alert">{error}</p>;
  if (!items) return <p role="status">Loading items…</p>;
  const tiles = [...items.drops.map((item) => ({ ...itemTile(item), badges: ["Drop"] })), ...items.items.map((item) => itemTile(item))];
  return <>
    {tiles.length > 0 && <ItemGrid label={`Items of ${player.gameName || player.steamId}`} items={tiles} />}
    <p className="small muted">{items.drops.length} drop{items.drops.length === 1 ? "" : "s"} · {items.itemsAt ? `${items.items.length} Steam skins read ${new Date(items.itemsAt).toLocaleString()}` : items.status === "private" ? "Steam inventory is private" : "Steam inventory not read yet"}</p>
  </>;
}

// Everyone who has signed in, with the servers whose whitelist already includes them.
export function PlayerDirectory({ players, servers = [], token }: { players: Player[]; servers?: Server[]; token?: string }) {
  const [search, setSearch] = useState("");
  const [open, setOpen] = useState("");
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
      <thead><tr><th>Player</th><th>SteamID</th><th>Whitelisted on</th><th className="fleet-actions"><span className="visually-hidden">Actions</span></th></tr></thead>
      <tbody>{shown.map((player) => {
        const access = servers.filter((server) => server.whitelist?.includes(player.steamId)).map((server) => server.name);
        const name = player.gameName || player.steamId;
        return <Fragment key={player.steamId}>
          <tr>
            <td><strong>{player.gameName || "Unnamed player"}</strong></td>
            <td className="fleet-address"><code>{player.steamId}</code></td>
            <td className="fleet-machine">{access.length ? access.join(", ") : "—"}</td>
            <td className="fleet-actions">
              {token && <Button variant="ghost" size="sm" icon={Package} aria-expanded={open === player.steamId} aria-label={`Items of ${name}`} onClick={() => setOpen(open === player.steamId ? "" : player.steamId)}>Items</Button>}
              <Button variant="ghost" size="sm" icon={Copy} aria-label={`Copy SteamID for ${name}`} onClick={() => copy(player)}>Copy</Button>
            </td>
          </tr>
          {token && open === player.steamId && <tr><td colSpan={4}><PlayerItemsPanel token={token} player={player} /></td></tr>}
        </Fragment>;
      })}</tbody>
    </table></div>}
  </>;
}
