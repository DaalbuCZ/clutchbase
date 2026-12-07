import { useState } from "react";
import type { Team } from "./api";
import "./AdminOperations.css";
import "./TeamDirectory.css";

export function TeamDirectory({ teams }: { teams: Team[] }) {
  const [search, setSearch] = useState("");
  const query = search.trim().toLocaleLowerCase();
  const shown = teams.filter((team) => !query || [team.name, ...team.members.flatMap((member) => [member.gameName, member.steamId])].some((value) => value.toLocaleLowerCase().includes(query)));
  const memberCount = teams.reduce((count, team) => count + team.members.length, 0);

  return <div className="team-directory">
    <div className="team-directory-tools">
      <label>Search teams or members<input type="search" value={search} onChange={(event) => setSearch(event.target.value)} placeholder="Team, player, or SteamID" /></label>
      <p className="small muted" role="status">{shown.length} of {teams.length} teams · {memberCount} {memberCount === 1 ? "member" : "members"}</p>
    </div>
    {teams.length === 0 ? <div className="empty"><p>No teams yet.</p><p className="small muted">Teams appear here when players create them.</p></div> : shown.length === 0 ? <div className="empty"><p>No teams or members match “{search.trim()}”.</p></div> : <div className="fleet-table-wrap"><table className="fleet-table team-table">
      <thead><tr><th>Team</th><th>Captain</th><th className="num">Players</th><th>Members</th></tr></thead>
      <tbody>{shown.map((team) => {
        const captain = team.members.find((member) => member.steamId === team.captainSteamId);
        const others = team.members.filter((member) => member.steamId !== team.captainSteamId);
        return <tr key={team.id}>
          <td><strong>{team.name}</strong></td>
          <td>{captain ? captain.gameName || "Unnamed player" : <span className="muted">—</span>}</td>
          <td className="num has-value">{team.members.length}/5</td>
          <td className="team-members-cell">{others.length ? others.map((member) => member.gameName || "Unnamed player").join(", ") : <span className="muted">—</span>}</td>
        </tr>;
      })}</tbody>
    </table></div>}
  </div>;
}
