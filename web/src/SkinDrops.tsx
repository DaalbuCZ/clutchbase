import { useEffect, useState } from "react";
import { APIError, request } from "./api";
import { Button } from "./ui";
import "./ServerDetail.css";

export const rarities = ["consumer", "industrial", "milspec", "restricted", "classified", "covert"] as const;
type Rarity = (typeof rarities)[number];
export const rarityLabel: Record<Rarity, string> = { consumer: "Consumer Grade", industrial: "Industrial Grade", milspec: "Mil-Spec Grade", restricted: "Restricted", classified: "Classified", covert: "Covert" };
export const rarityColor: Record<Rarity, string> = { consumer: "b0c3d9", industrial: "5e98d9", milspec: "4b69ff", restricted: "8847ff", classified: "d32ce6", covert: "eb4b4b" };

export type DropRules = { enabled: boolean; chance: number; guaranteeAfter: number; weeklyLimit: number; weights: Record<Rarity, number>; revision: number };
type SkinDrop = { id: string; steamId: string; player: string; name: string; rarity: Rarity; matchId: string | null; droppedAt: string };
type DropsSnapshot = { rules: DropRules; recent: SkinDrop[] };

const percent = (weight: number, total: number) => total > 0 ? `${(Math.round((weight / total) * 1000) / 10).toString()}%` : "—";

export function dropRulesSummary(rules: DropRules): string {
  if (!rules.enabled) return "Off. Finished matches are recorded without dropping skins.";
  const parts = [`Each player who finishes a match has a ${rules.chance}% chance at a 0.0 float skin for one of their three most used weapons that has no skin yet.`];
  if (rules.guaranteeAfter > 0) parts.push(`After ${rules.guaranteeAfter} match${rules.guaranteeAfter === 1 ? "" : "es"} without one, the next drops for certain.`);
  if (rules.weeklyLimit > 0) parts.push(`At most ${rules.weeklyLimit} per player in any 7 days.`);
  return parts.join(" ");
}

// The draft keeps the revision it started from; a 409 marks it stale.
export function SkinDrops({ token }: { token: string }) {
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
            <Button variant="primary" type="submit" disabled={busy || !draft || stale || total === 0}>Save</Button>
          </div>
        </div>
        <p className="small muted" role="status">{stale ? "The rules changed while you were editing. Discard to see the current rules." : total === 0 ? "Give at least one rarity a weight." : dropRulesSummary(rules)} A weight of 0 turns a rarity off. A weapon without the rolled rarity gets the nearest one it has.</p>
      </form>
      {snapshot.recent.length === 0 ? <p className="muted">No skins have dropped yet.</p> : <div className="fleet-table-wrap"><table className="fleet-table">
        <thead><tr><th>Player</th><th>Skin</th><th>Rarity</th><th>Dropped</th></tr></thead>
        <tbody>{snapshot.recent.map((drop) => <tr key={drop.id}>
          <td>{drop.player}</td>
          <td>{drop.name}</td>
          <td><span className="status"><i aria-hidden="true" style={{ background: `#${rarityColor[drop.rarity]}` }} />{rarityLabel[drop.rarity]}</span></td>
          <td><time dateTime={drop.droppedAt}>{new Date(drop.droppedAt).toLocaleString()}</time></td>
        </tr>)}</tbody>
      </table></div>}
    </>}
  </section>;
}
