import { useEffect, useState } from "react";
import { RefreshCw } from "lucide-react";
import { request } from "./api";
import { Button } from "./ui";

export type InventoryItem = { assetId: string; name: string; kind: "weapon" | "knife" | "gloves"; weapon?: string; exterior?: string; rarity?: string; rarityColor?: string; statTrak?: boolean };
export type PlayerInventory = { status: "" | "public" | "private" | "unavailable"; items: InventoryItem[]; total: number; itemsAt: string | null; checkedAt: string | null };

const kindLabel = { knife: "Knife", gloves: "Gloves", weapon: "Weapon" };

// The skin name without the exterior suffix, which has its own column.
function skinName(item: InventoryItem): string {
  return item.exterior && item.name.endsWith(` (${item.exterior})`) ? item.name.slice(0, -item.exterior.length - 3) : item.name;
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
  return <section aria-label="Skins">
    <div className="heading-actions">
      <Button icon={RefreshCw} disabled={busy || !inventory} onClick={() => void refresh()}>{busy ? "Reading Steam inventory…" : inventory?.checkedAt ? "Refresh from Steam" : "Read Steam inventory"}</Button>
      {inventory?.checkedAt && <span className="small muted">Checked {when(inventory.checkedAt)}</span>}
    </div>
    {error && <p className="error" role="alert">{error}</p>}
    {!inventory ? !error && <p role="status">Loading inventory…</p> : <>
      {inventory.status === "" && <p className="muted">Your weapon, knife and glove skins are read from your public Steam inventory.</p>}
      {inventory.status === "private" && <p className="error" role="status">Your Steam inventory is private. Set Inventory to Public in your Steam privacy settings, then refresh.</p>}
      {inventory.status === "unavailable" && <p className="error" role="status">Steam did not return your inventory.{inventory.itemsAt ? ` Showing the copy read ${when(inventory.itemsAt)}.` : ""}</p>}
      {inventory.itemsAt && (inventory.items.length === 0 ? <p className="muted">No weapon, knife or glove skins in your inventory.</p> : <div className="fleet-table-wrap"><table className="fleet-table">
        <thead><tr><th>Skin</th><th>Type</th><th>Exterior</th><th>Rarity</th></tr></thead>
        <tbody>{inventory.items.map((item) => <tr key={item.assetId}>
          <td>{skinName(item)}</td>
          <td>{kindLabel[item.kind]}</td>
          <td>{item.exterior || "—"}</td>
          <td>{item.rarity ? <span className="status"><i aria-hidden="true" style={item.rarityColor ? { background: `#${item.rarityColor}` } : undefined} />{item.rarity}</span> : "—"}</td>
        </tr>)}</tbody>
      </table></div>)}
      {inventory.itemsAt && <p className="small muted">{inventory.items.length} skins from {inventory.total} inventory items. Servers do not apply skins yet.</p>}
    </>}
  </section>;
}
