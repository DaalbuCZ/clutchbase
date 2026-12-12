import type { Tournament } from "./api";
import { entryStatusLabel } from "./tournamentLabels";

// Entered teams, collapsed under the bracket; their state is already in the bracket and progress.
export function TournamentTeams({ tournament }: { tournament: Tournament }) {
  if (tournament.entries.length === 0) return null;
  return <details className="tournament-teams">
    <summary>{tournament.entries.length} {tournament.entries.length === 1 ? "team" : "teams"}</summary>
    <ul>{tournament.entries.map((entry) => <li key={entry.teamId}>
      <strong>{entry.teamName}</strong>
      <span>{entryStatusLabel(entry.status)}{entry.members != null ? ` · ${entry.members}/${tournament.playersPerSide} players` : ""}</span>
    </li>)}</ul>
  </details>;
}
