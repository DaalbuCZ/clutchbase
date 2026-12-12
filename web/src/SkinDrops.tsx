import { useEffect, useState } from "react";
import { APIError, request } from "./api";
import { Button } from "./ui";
import { ItemImage } from "./ItemImage";
import "./ServerDetail.css";

// Gun rarities, then the specials; the server rolls them in this order.
export const rarities = ["consumer", "industrial", "milspec", "restricted", "classified", "covert", "knife", "gloves", "agent"] as const;
type Rarity = (typeof rarities)[number];
export const rarityLabel: Record<Rarity, string> = { consumer: "Consumer Grade", industrial: "Industrial Grade", milspec: "Mil-Spec Grade", restricted: "Restricted", classified: "Classified", covert: "Covert", knife: "★ Knife", gloves: "★ Gloves", agent: "Agent" };
export const rarityColor: Record<Rarity, string> = { consumer: "b0c3d9", industrial: "5e98d9", milspec: "4b69ff", restricted: "8847ff", classified: "d32ce6", covert: "eb4b4b", knife: "e4ae39", gloves: "e4ae39", agent: "d32ce6" };
const gunRarities = rarities.slice(0, 6);

export type DropRules = { enabled: boolean; chance: number; guaranteeAfter: number; weeklyLimit: number; weights: Record<Rarity, number>; revision: number };
type SkinDrop = { id: string; steamId: string; player: string; name: string; rarity: Rarity; matchId: string | null; gifted?: boolean; droppedAt: string; image?: string };
type DropsSnapshot = { rules: DropRules; recent: SkinDrop[] };
type GiftKind = "knife" | "gloves" | "agent" | "weapon";
type Catalogue = Record<GiftKind, string[]>;
const giftKinds: [GiftKind, string][] = [["knife", "Knives"], ["gloves", "Gloves"], ["agent", "Agents"], ["weapon", "Gun skins"]];
const pickerLimit = 60;

const percent = (weight: number, total: number) => total > 0 ? `${(Math.round((weight / total) * 1000) / 10).toString()}%` : "—";

export function dropRulesSummary(rules: DropRules): string {
  if (!rules.enabled) return "Off. Finished matches are recorded without dropping skins.";
  const parts = [`Each player who finishes a match has a ${rules.chance}% chance at a drop: a 0.0 float skin for one of their three most used weapons that has no skin yet, or rarely a knife, gloves or agent of a type they do not have.`];
  if (rules.guaranteeAfter > 0) parts.push(`After ${rules.guaranteeAfter} match${rules.guaranteeAfter === 1 ? "" : "es"} without one, the next drops for certain.`);
  if (rules.weeklyLimit > 0) parts.push(`At most ${rules.weeklyLimit} per player in any 7 days.`);
  return parts.join(" ");
}

// The draft keeps the revision it started from; a 409 marks it stale.
export function SkinDrops({ token, players }: { token: string; players: { steamId: string; gameName: string }[] }) {
  const [snapshot, setSnapshot] = useState<DropsSnapshot | null>(null);
  const [draft, setDraft] = useState<DropRules | null>(null);
  const [stale, setStale] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  async function load() {
    try { setSnapshot(await request<DropsSnapshot>(token, "/skin-drops")); }
    catch (err) { setError(err instanceof Error ? err.message : "Skin drops unavailable"); }
  }
  useEffect(() => { void load(); }, [token]);
  const rules = draft ?? snapshot?.rules;
  const total = rules ? rarities.reduce((sum, rarity) => sum + rules.weights[rarity], 0) : 0;
  const gunTotal = rules ? gunRarities.reduce((sum, rarity) => sum + rules.weights[rarity], 0) : 0;
  const edit = (change: Partial<DropRules>) => { if (rules) setDraft({ ...rules, ...change }); };
  const number = (value: string, max: number) => Math.max(0, Math.min(max, Math.trunc(Number(value) || 0)));
  async function save() {
    if (!draft) return;
    setBusy(true); setError("");
    try { setSnapshot(await request<DropsSnapshot>(token, "/skin-drops/rules", { method: "PUT", body: JSON.stringify(draft) })); setDraft(null); setStale(false); }
    catch (err) {
      setError(err instanceof Error ? err.message : "Saving the drop rules failed");
      if (err instanceof APIError && err.status === 409) { setStale(true); await load(); }
    } finally { setBusy(false); }
  }
  return <section className="match-rooms" aria-label="Skin drops">
    <div className="page-heading"><h1>Skin drops</h1></div>
    {error && <p className="error" role="alert">{error}</p>}
    {!rules || !snapshot ? !error && <p role="status">Loading skin drops…</p> : <>
      <form className="settings-form" onSubmit={(event) => { event.preventDefault(); void save(); }}>
        <div className="settings-row">
          <label className="overtime-choice"><input type="checkbox" checked={rules.enabled} disabled={busy} onChange={(event) => edit({ enabled: event.target.checked })} /> Drop skins after matches</label>
        </div>
        <div className="settings-row">
          <label>Chance per match (%)<input type="number" min={0} max={100} value={rules.chance} disabled={busy} onChange={(event) => edit({ chance: number(event.target.value, 100) })} /></label>
          <label>Guaranteed after matches without a drop<input type="number" min={0} max={50} value={rules.guaranteeAfter} disabled={busy} onChange={(event) => edit({ guaranteeAfter: number(event.target.value, 50) })} /></label>
          <label>Weekly limit per player<input type="number" min={0} max={50} value={rules.weeklyLimit} disabled={busy} onChange={(event) => edit({ weeklyLimit: number(event.target.value, 50) })} /></label>
        </div>
        <div className="fleet-table-wrap"><table className="fleet-table">
          <thead><tr><th>Rarity</th><th>Weight</th><th>Odds</th></tr></thead>
          <tbody>{rarities.map((rarity) => <tr key={rarity}>
            <td><span className="status"><i aria-hidden="true" style={{ background: `#${rarityColor[rarity]}` }} />{rarityLabel[rarity]}</span></td>
            <td><input type="number" aria-label={`${rarityLabel[rarity]} weight`} min={0} max={10000} value={rules.weights[rarity]} disabled={busy} onChange={(event) => edit({ weights: { ...rules.weights, [rarity]: number(event.target.value, 10000) } })} /></td>
            <td>{percent(rules.weights[rarity], total)}</td>
          </tr>)}</tbody>
        </table></div>
        <div className="settings-row">
          <div className="settings-actions">
            {draft && <Button variant="secondary" disabled={busy} onClick={() => { setDraft(null); setStale(false); }}>Discard</Button>}
            <Button variant="primary" type="submit" disabled={busy || !draft || stale || gunTotal === 0}>Save</Button>
          </div>
        </div>
        <p className="small muted" role="status">{stale ? "The rules changed while you were editing. Discard to see the current rules." : gunTotal === 0 ? "Give at least one gun rarity a weight." : dropRulesSummary(rules)} A weight of 0 turns a row off. Odds apply to a player who can still receive everything; what they already have is left out of the roll. A weapon without the rolled rarity gets the nearest one it has.</p>
      </form>
      <GiveSkin token={token} players={players} onGiven={setSnapshot} />
      {snapshot.recent.length === 0 ? <p className="muted">No skins have dropped yet.</p> : <div className="fleet-table-wrap"><table className="fleet-table">
        <thead><tr><th>Player</th><th>Skin</th><th>Rarity</th><th>Received</th></tr></thead>
        <tbody>{snapshot.recent.map((drop) => <tr key={drop.id}>
          <td>{drop.player}</td>
          <td><span className="item-cell"><ItemImage item={drop} size="sm" /><span>{drop.name}{drop.gifted && <span className="muted"> · gift</span>}</span></span></td>
          <td><span className="status"><i aria-hidden="true" style={{ background: `#${rarityColor[drop.rarity]}` }} />{rarityLabel[drop.rarity]}</span></td>
          <td><time dateTime={drop.droppedAt}>{new Date(drop.droppedAt).toLocaleString()}</time></td>
        </tr>)}</tbody>
      </table></div>}
    </>}
  </section>;
}

// Administrators can give any knife, gloves, agent or gun skin from the
// catalogue, picked by type and search from pictures.
function GiveSkin({ token, players, onGiven }: { token: string; players: { steamId: string; gameName: string }[]; onGiven: (snapshot: DropsSnapshot) => void }) {
  const [catalogue, setCatalogue] = useState<Catalogue | null>(null);
  const [player, setPlayer] = useState("");
  const [kind, setKind] = useState<GiftKind>("knife");
  const [search, setSearch] = useState("");
  const [name, setName] = useState("");
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState<{ error: boolean; text: string } | null>(null);
  useEffect(() => {
    let active = true;
    request<Catalogue>(token, "/skin-drops/catalogue").then((value) => { if (active) setCatalogue(value); }, (err) => { if (active) setMessage({ error: true, text: err instanceof Error ? err.message : "The skin list is unavailable" }); });
    return () => { active = false; };
  }, [token]);
  const words = search.trim().toLocaleLowerCase().split(/\s+/).filter(Boolean);
  const matches = (catalogue?.[kind] ?? []).filter((option) => words.every((word) => option.toLocaleLowerCase().includes(word)));
  async function give() {
    setBusy(true); setMessage(null);
    try {
      onGiven(await request<DropsSnapshot>(token, "/skin-drops/gifts", { method: "POST", body: JSON.stringify({ steamId: player, kind, name }) }));
      const who = players.find((p) => p.steamId === player);
      setMessage({ error: false, text: `Gave ${name} to ${who?.gameName || player}.` });
      setName("");
    } catch (err) { setMessage({ error: true, text: err instanceof Error ? err.message : "Giving the skin failed" }); }
    finally { setBusy(false); }
  }
  return <form className="settings-form" aria-label="Give a skin" onSubmit={(event) => { event.preventDefault(); void give(); }}>
    <div className="settings-row">
      <label>Player<select value={player} disabled={busy} onChange={(event) => setPlayer(event.target.value)}>
        <option value="">Choose a player</option>
        {players.map((p) => <option key={p.steamId} value={p.steamId}>{p.gameName || p.steamId}</option>)}
      </select></label>
      <label>Search<input type="search" value={search} disabled={busy || !catalogue} placeholder={catalogue ? "Name or finish" : "Loading…"} onChange={(event) => setSearch(event.target.value)} /></label>
      <div className="settings-actions"><Button variant="primary" type="submit" disabled={busy || !player || !name}>{name ? `Give ${name}` : "Give"}</Button></div>
    </div>
    <div className="match-filter" role="group" aria-label="Item type">
      {giftKinds.map(([value, label]) => <button key={value} type="button" aria-pressed={kind === value} disabled={busy} onClick={() => { setKind(value); setName(""); }}>{label}<span>{catalogue?.[value]?.length ?? 0}</span></button>)}
    </div>
    {catalogue && (matches.length === 0 ? <p className="muted">No items match the search.</p> : <ul className="item-picker" aria-label="Items">
      {matches.slice(0, pickerLimit).map((option) => <li key={option}><button type="button" aria-pressed={name === option} disabled={busy} onClick={() => setName(option)}>
        <ItemImage item={{ name: option }} />{option}
      </button></li>)}
    </ul>)}
    {message ? <p className={message.error ? "error" : "small muted"} role={message.error ? "alert" : "status"}>{message.text}</p>
      : <p className="small muted">{matches.length > pickerLimit ? `Showing ${pickerLimit} of ${matches.length}; search to narrow the list. ` : ""}Gifts are 0.0 float, do not count towards the weekly limit, and replace the player's earlier drop of the same weapon, knife or glove type, or agent.</p>}
  </form>;
}
