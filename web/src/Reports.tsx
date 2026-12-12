import { useEffect, useState } from "react";
import { connectLive } from "./live";
import { request } from "./api";
import { Button } from "./ui";
import "./AdminOperations.css";
import "./MatchHistory.css";

type Report = { id: string; matchId: string; matchTitle: string; hostName: string; reporterSteamId?: string; reporterName?: string; description: string; status: "open" | "resolved"; revision: number; createdAt: string };
type ReportsSnapshot = { capturedAt: string; reports: Report[]; truncated: boolean };

export function Reports({ token, player = false }: { token?: string; player?: boolean }) {
  const [snapshot, setSnapshot] = useState<ReportsSnapshot | null>(null);
  const [online, setOnline] = useState(false);
  const [expired, setExpired] = useState(false);
  const [busy, setBusy] = useState("");
  const [error, setError] = useState("");
  useEffect(() => connectLive<ReportsSnapshot>(player ? "player-reports" : "reports", token,
    (next) => setSnapshot((old) => !old || next.capturedAt >= old.capturedAt ? next : old), setOnline, () => setExpired(true)), [player, token]);
  async function review(report: Report) {
    setBusy(report.id); setError("");
    try { await request(token || "", `/reports/${report.id}`, { method: "PATCH", body: JSON.stringify({ status: report.status === "open" ? "resolved" : "open", revision: report.revision }) }); }
    catch (err) { setError(err instanceof Error ? err.message : "Could not update report"); }
    finally { setBusy(""); }
  }
  return <section className="match-rooms" aria-label={player ? "My reports" : "Reports"}>
    {!player && <div className="page-heading"><h1>Match reports</h1></div>}
    {expired ? <p className="error" role="alert">Session expired. Sign in again.</p> : !snapshot ? <p role="status">Connecting to reports…</p> : <>
      {!online && <p role="status">Reconnecting… Showing the last received reports.</p>}
      {error && <p className="error" role="alert">{error}</p>}
      {snapshot.reports.length === 0 && <p className="muted">No reports yet.</p>}
      {snapshot.reports.length > 0 && <div className="history-cards">{snapshot.reports.map((report) => <article className="history-card report-row" key={report.id}>
        <header className="history-card-heading">
          <h3>{report.matchTitle}</h3>
          <p className="small muted">{report.hostName} · <time dateTime={report.createdAt}>{new Date(report.createdAt).toLocaleString()}</time>{!player && ` · ${report.reporterName} (${report.reporterSteamId})`}</p>
        </header>
        <div className="report-state">
          <span className={`status status-${report.status}`}><i aria-hidden="true" />{report.status === "open" ? "Open" : "Resolved"}</span>
          {!player && <Button size="sm" disabled={!online || !!busy} onClick={() => void review(report)}>{busy === report.id ? "Saving…" : report.status === "open" ? "Mark resolved" : "Reopen"}</Button>}
        </div>
        <p className="report-description">{report.description}</p>
      </article>)}</div>}
      {snapshot.truncated && <p className="small muted">Showing the first 100 reports, with open reports first.</p>}
      <p className="small muted">Reports are visible to their author and administrators. Resolving a report does not change the match or penalize a player.</p>
    </>}
  </section>;
}
