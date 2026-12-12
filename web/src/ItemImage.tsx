import { useState, type CSSProperties } from "react";
import "./ItemImage.css";

export type ItemKind = "weapon" | "knife" | "gloves" | "agent";
export type ItemTile = { key: string; name: string; kind: ItemKind; image?: string; rarityColor?: string; detail?: string; badges?: string[] };

// Pictures come from Clutchbase, which fetches them from Steam once. Items
// without a Steam image path are looked up by catalogue name.
export function itemImageSource(item: { image?: string; name: string }): string {
  return item.image ? `/api/skin-images/${encodeURIComponent(item.image)}` : `/api/skin-images?name=${encodeURIComponent(item.name)}`;
}

export function ItemImage({ item, size = "md" }: { item: { image?: string; name: string }; size?: "sm" | "md" }) {
  const [failed, setFailed] = useState(false);
  if (failed) return <span className={`item-image item-image-${size} item-image-missing`} aria-hidden="true" />;
  return <img className={`item-image item-image-${size}`} src={itemImageSource(item)} alt="" loading="lazy" decoding="async" onError={() => setFailed(true)} />;
}

const tabs: [ItemKind | "all", string][] = [["all", "All"], ["knife", "Knives"], ["gloves", "Gloves"], ["agent", "Agents"], ["weapon", "Guns"]];

// A picture grid with a tab per item type; tabs without items are hidden.
export function ItemGrid({ items, label }: { items: ItemTile[]; label: string }) {
  const [tab, setTab] = useState<ItemKind | "all">("all");
  const count = (kind: ItemKind | "all") => kind === "all" ? items.length : items.filter((item) => item.kind === kind).length;
  const shown = tab === "all" ? items : items.filter((item) => item.kind === tab);
  return <div className="item-grid-wrap">
    {tabs.filter(([kind]) => kind === "all" || count(kind) > 0).length > 2 && <div className="match-filter" role="group" aria-label={`${label} type`}>
      {tabs.filter(([kind]) => kind === "all" || count(kind) > 0).map(([kind, name]) => <button key={kind} type="button" aria-pressed={tab === kind} onClick={() => setTab(kind)}>{name}<span>{count(kind)}</span></button>)}
    </div>}
    <ul className="item-grid" aria-label={label}>
      {shown.map((item) => <li key={item.key} className="item-tile" style={item.rarityColor ? { "--rarity": `#${item.rarityColor}` } as CSSProperties : undefined}>
        <ItemImage item={item} />
        <span className="item-name">{item.name}</span>
        {item.detail && <span className="item-detail">{item.detail}</span>}
        {item.badges && item.badges.length > 0 && <span className="item-badges">{item.badges.map((badge) => <span key={badge} className={`item-badge item-badge-${badge.toLowerCase()}`}>{badge}</span>)}</span>}
      </li>)}
    </ul>
  </div>;
}
