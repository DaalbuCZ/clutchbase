import { useEffect, useState } from "react";
import { RefreshCw } from "lucide-react";
import { APIError, request } from "./api";
import { Button } from "./ui";

export type InventoryItem = { assetId: string; name: string; kind: "weapon" | "knife" | "gloves" | "agent"; weapon?: string; team?: "ct" | "t"; exterior?: string; rarity?: string; rarityColor?: string; statTrak?: boolean; drop?: boolean; seed?: number };
export type LoadoutEntry = { slot: string; label: string; team: "ct" | "t"; assetId: string; chosen: boolean };
export type PlayerInventory = { status: "" | "public" | "private" | "unavailable"; items: InventoryItem[]; drops?: InventoryItem[]; skinServers?: string[]; total: number; itemsAt: string | null; checkedAt: string | null; loadout: LoadoutEntry[]; loadoutRevision: number };

const kindLabel = { knife: "Knife", gloves: "Gloves", agent: "Agent", weapon: "Weapon" };

// The skin name without the exterior suffix, which has its own column.
function skinName(item: InventoryItem): string {
  return item.exterior && item.name.endsWith(` (${item.exterior})`) ? item.name.slice(0, -item.exterior.length - 3) : item.name;
}

function slotOf(item: InventoryItem): string {
  return item.kind === "weapon" ? item.weapon || "" : item.kind;
}

function itemLabel(item: InventoryItem): string {
  return `${skinName(item).replace(/^★ /, "")}${item.drop ? item.kind === "agent" ? " · drop" : " · 0.0 float drop" : item.exterior ? ` · ${item.exterior}` : ""}`;
}

const kindRank = { knife: 0, gloves: 1, agent: 2, weapon: 3 };
// Agents belong to one side; everything else fits both.
function fitsTeam(item: InventoryItem, team: "ct" | "t"): boolean {
  return item.kind !== "agent" || item.team === team;
}

// The order the server picks the automatic skin in: kind, name, then ID.
function byLoadoutOrder(a: InventoryItem, b: InventoryItem): number {
  return kindRank[a.kind] - kindRank[b.kind] || (a.name < b.name ? -1 : a.name > b.name ? 1 : 0) || (a.assetId < b.assetId ? -1 : a.assetId > b.assetId ? 1 : 0);
}

function when(value: string | null): string {
  return value ? new Date(value).toLocaleString() : "";
}

export function PlayerSkins() {
  const [inventory, setInventory] = useState<PlayerInventory | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  useEffect(() => {
    let active = true;
    request<PlayerInventory>("", "/player/inventory").then((value) => { if (active) setInventory(value); }, (err) => { if (active) setError(err instanceof Error ? err.message : "Inventory unavailable"); });
    return () => { active = false; };
  }, []);
  async function refresh() {
    setBusy(true); setError("");
    try { setInventory(await request<PlayerInventory>("", "/player/inventory/refresh", { method: "POST" })); }
    catch (err) { setError(err instanceof Error ? err.message : "Refresh failed"); }
    finally { setBusy(false); }
  }
  // The select shows the server's loadout; a failed or stale change keeps it.
  async function choose(entry: LoadoutEntry, value: string) {
    if (!inventory) return;
    setBusy(true); setError("");
    try {
      setInventory(await request<PlayerInventory>("", "/player/loadout", { method: "PUT", body: JSON.stringify({ revision: inventory.loadoutRevision, team: entry.team, slot: entry.slot, assetId: value === "auto" ? null : value }) }));
    } catch (err) {
      setError(err instanceof Error ? err.message : "Saving the loadout failed");
      if (err instanceof APIError && err.status === 409) {
        try { setInventory(await request<PlayerInventory>("", "/player/inventory")); } catch { /* Keep the original error. */ }
      }
    } finally { setBusy(false); }
  }
  const slots = inventory ? [...new Set(inventory.loadout.map((entry) => entry.slot))] : [];
  const drops = inventory?.drops ?? [];
  const choices = inventory ? [...inventory.items, ...drops].sort(byLoadoutOrder) : [];
  return <section aria-label="Skins">
    <div className="heading-actions">
      <Button icon={RefreshCw} disabled={busy || !inventory} onClick={() => void refresh()}>{busy ? "Reading Steam inventory…" : inventory?.checkedAt ? "Refresh from Steam" : "Read Steam inventory"}</Button>
      {inventory?.checkedAt && <span className="small muted">Checked {when(inventory.checkedAt)}</span>}
    </div>
    {error && <p className="error" role="alert">{error}</p>}
    {!inventory ? !error && <p role="status">Loading inventory…</p> : <>
      {inventory.status === "" && <p className="muted">Your weapon, knife and glove skins and agents are read from your public Steam inventory.</p>}
      {inventory.status === "private" && <p className="error" role="status">Your Steam inventory is private. Set Inventory to Public in your Steam privacy settings, then refresh.</p>}
      {inventory.status === "unavailable" && <p className="error" role="status">Steam did not return your inventory.{inventory.itemsAt ? ` Showing the copy read ${when(inventory.itemsAt)}.` : ""}</p>}
      {slots.length > 0 && <div className="fleet-table-wrap"><table className="fleet-table">
        <thead><tr><th>Slot</th><th>CT</th><th>T</th></tr></thead>
        <tbody>{slots.map((slot) => {
          return <tr key={slot}>
            <td>{inventory.loadout.find((entry) => entry.slot === slot)?.label}</td>
            {(["ct", "t"] as const).map((team) => {
              const entry = inventory.loadout.find((value) => value.slot === slot && value.team === team);
              const owned = choices.filter((item) => slotOf(item) === slot && fitsTeam(item, team));
              return <td key={team}>{entry && <select aria-label={`${entry.label} skin for ${team.toUpperCase()}`} value={entry.chosen ? entry.assetId : "auto"} disabled={busy} onChange={(event) => void choose(entry, event.target.value)}>
                <option value="auto">Automatic · {owned[0] ? itemLabel(owned[0]) : "default"}</option>
                <option value="">Default skin</option>
                {owned.map((item) => <option key={item.assetId} value={item.assetId}>{item.statTrak ? "StatTrak · " : ""}{itemLabel(item)}</option>)}
              </select>}</td>;
            })}
          </tr>;
        })}</tbody>
      </table></div>}
      {drops.length > 0 && <details><summary>Drops · {drops.length} skins</summary><div className="fleet-table-wrap"><table className="fleet-table">
        <thead><tr><th>Skin</th><th>Float</th><th>Pattern</th><th>Rarity</th></tr></thead>
        <tbody>{drops.map((item) => <tr key={item.assetId}>
          <td>{item.name}</td>
          <td>{item.kind === "agent" ? "—" : "0.0"}</td>
          <td>{item.seed ?? "—"}</td>
          <td><span className="status"><i aria-hidden="true" style={item.rarityColor ? { background: `#${item.rarityColor}` } : undefined} />{item.rarity}</span></td>
        </tr>)}</tbody>
      </table></div></details>}
      {inventory.itemsAt && (inventory.items.length === 0 ? <p className="muted">No skins or agents in your inventory.</p> : <details><summary>Inventory · {inventory.items.length} skins</summary><div className="fleet-table-wrap"><table className="fleet-table">
        <thead><tr><th>Skin</th><th>Type</th><th>Exterior</th><th>Rarity</th></tr></thead>
        <tbody>{inventory.items.map((item) => <tr key={item.assetId}>
          <td>{skinName(item)}</td>
          <td>{kindLabel[item.kind]}</td>
          <td>{item.exterior || "—"}</td>
          <td>{item.rarity ? <span className="status"><i aria-hidden="true" style={item.rarityColor ? { background: `#${item.rarityColor}` } : undefined} />{item.rarity}</span> : "—"}</td>
        </tr>)}</tbody>
      </table></div></details>)}
      {inventory.itemsAt && <p className="small muted">{inventory.items.length} skins from {inventory.total} inventory items.</p>}
      {slots.length > 0 && <p className="small muted">{inventory.skinServers?.length ? `Your loadout is applied on ${inventory.skinServers.join(", ")}. A new agent shows from the next map.` : "No server you can join applies skins."}</p>}
    </>}
  </section>;
}
