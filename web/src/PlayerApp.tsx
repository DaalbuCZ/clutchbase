import { useEffect, useRef, useState } from "react";
import { BrandMark, Check, Copy, ExternalLink, LogOut, Sequence } from "./ui";
import type { FormEvent } from "react";
import { connection, newerSnapshot, request, steamConnect, presetName, presetStatus, tournamentMatchProgress, matchRoomStatus } from "./api";
import type { PlayerMatch, PlayerServer, PlayerWorkspace, Tournament } from "./api";
import { connectLive } from "./live";
import { MatchHistory } from "./MatchHistory";
import { Statistics } from "./Statistics";
import { Leaderboard } from "./Leaderboard";
import { Reports } from "./Reports";
import { PublicTeam } from "./PublicTeam";
import { TournamentWithdrawal } from "./TournamentWithdrawal";
import { PlayerScore } from "./PlayerScore";
import { MatchLineups } from "./MatchLineups";
import { ShareRoom } from "./ShareRoom";
import { RoomReopen } from "./RoomReopen";
import { PlayerAccessRequests } from "./PlayerAccessRequests";
import { PlayerRoomSettings } from "./PlayerRoomSettings";
import { PlayerRoomShuffle } from "./PlayerRoomShuffle";
import { PlayerRoomRemove } from "./PlayerRoomRemove";
import { MatchMapVote } from "./MatchMapVote";
import { PauseVoting } from "./PauseVoting";
import { TournamentDispute } from "./TournamentDispute";
import { loadBlockerLabels } from "./LoadBlockers";
import { RoomLiveScore } from "./RoomLiveScore";
import { MatchFilter } from "./MatchFilter";
import { TournamentBracket } from "./TournamentBracket";
import { TournamentSchedule } from "./TournamentSchedule";
import { FixtureSchedule } from "./FixtureSchedule";
import { TournamentProgress } from "./TournamentProgress";
import { TournamentPicker } from "./TournamentPicker";
import { TournamentStandings } from "./TournamentStandings";
import { useView, viewHash } from "./view";
import { JoinSteps, PlayerMatchTable, PlayerServerTable, joinSteps } from "./PlayerJoin";
import { Button, LinkButton } from "./ui";
import { ArrowLeft, Play } from "lucide-react";
import { PlayerSkins } from "./PlayerSkins";
import { entryStatusLabel, formatLabel, tournamentStatusLabel, tournamentStatusState } from "./tournamentLabels";
import { TournamentTeams } from "./TournamentTeams";
import "./PlayerExperience.css";

const playerViews = ["servers", "matches", "tournaments", "schedule", "teams", "history", "profile", "stats", "leaderboard", "skins", "reports", "access"] as const;

type PlayerTournamentCardProps = {
  tournament: Tournament;
  live: boolean;
  busy: boolean;
  teamName?: string;
  onAction: (path: string, selection?: { map?: string; side?: "ct" | "t" }) => void;
  onWithdraw: (id: string, selection: { teamRevision: number; teamId: string; entryStatus: string; phase: string }) => Promise<boolean>;
  onViewMatches: (roomId: string) => void;
  onDispute: (tournamentID: string, matchID: string, reason: string) => Promise<boolean>;
};

function mapLabel(map: string) {
  return map.replace(/^de_/, "").replace(/^./, (letter) => letter.toUpperCase());
}

function matchNextStep(match: PlayerMatch, server: PlayerServer | undefined, live: boolean): string {
  if (!live) return "Reconnecting. Actions will return when the live connection is restored.";
  if (match.status === "closed") return "Room closed.";
  if (match.loadStatus === "pending") return "Match loading. Sides are locked until it finishes.";
  if (match.setupUnloaded) return "Match ended. The host can close the room.";
  if (match.loadStatus === "failed") return "Match load failed. Ask the host to retry.";
  if (match.loadStatus === "complete") return !match.joined ? "Match loaded. Its roster is locked." : server?.canJoin ? "Connect below, then join your assigned side in CS2." : "Match loaded. Waiting for the server to become ready.";
  if (!match.joined) return match.actions.joinCT || match.actions.joinT ? "Join an open CT or T slot below." : "Room full or server unavailable.";
  if (match.actions.ready) return "Ready up below, or switch sides first.";
  if (match.actions.load) return "Everyone is ready. You can load the match below.";
  if (match.actions.unready) return match.players > 0 && match.ready === match.players && match.ctPlayers > 0 && match.tPlayers > 0 ? "Everyone is ready. Waiting for the host to load the match when the server is ready." : "Ready. Waiting for the others.";
  if (match.actions.switchSide) return "Choose your side below, then ready up.";
  return "Waiting for the host to load the match.";
}

function PlayerTournamentCard({ tournament, live, busy, teamName, onAction, onWithdraw, onViewMatches, onDispute }: PlayerTournamentCardProps) {
  return <article className="server-card match-card tournament-card" id={`tournament-${tournament.id}`} tabIndex={-1}>
    <div className="server-body public-tournament-body">
      <div className="room-head">
        <div><h2>{tournament.name}</h2><p className="server-meta">{formatLabel(tournament.format)} · Best of {tournament.bestOf} · {tournament.playersPerSide}v{tournament.playersPerSide} · {tournament.entries.length} {tournament.entries.length === 1 ? "team" : "teams"}</p></div>
        <span className={`status status-${tournamentStatusState(tournament.status)}`}><i aria-hidden="true" />{tournamentStatusLabel(tournament.status)}</span>
      </div>
      <TournamentProgress tournament={tournament} />
      <div className="public-tournament-actions">
      {tournament.canRegisterTeam && <Button variant="primary" disabled={!live || busy} onClick={() => onAction(`/player/tournaments/${tournament.id}/register`)}>Register {teamName}</Button>}
      {tournament.canCheckInTeam && <Button variant="primary" disabled={!live || busy} onClick={() => onAction(`/player/tournaments/${tournament.id}/checkin`)}>Check in {teamName}</Button>}
      <TournamentWithdrawal tournament={tournament} teamName={teamName} live={live} busy={busy} onWithdraw={onWithdraw} />
      {tournament.myEntryStatus && <p className="small muted">{tournament.status === "cancelled" ? "Archived team entry" : "Your team"}: {entryStatusLabel(tournament.myEntryStatus)}</p>}
      </div>
      <TournamentStandings tournament={tournament} />
      {tournament.matches.length > 0 && <TournamentBracket format={tournament.format} matches={tournament.matches} label={`${tournament.name} ${tournament.format === "round_robin" ? "fixtures" : "bracket"}`} renderMatch={(match) => {
        const active = !!match.teamA && !!match.teamB && match.status === "pending";
        const progress = tournamentMatchProgress(match);
        const remainingMaps = tournament.mapPool.filter((map) => !match.vetoBans.includes(map) && !match.vetoMaps.includes(map));
        const picking = (tournament.bestOf === 3 && match.vetoStep >= 2 && match.vetoStep <= 3) || (tournament.bestOf === 5 && match.vetoStep >= 2 && match.vetoStep <= 5);
        return <div className={`bracket-match bracket-match-${progress.key}`} key={match.id}>
          <div className="bracket-match-head"><span className="small muted">Match {match.number}</span><span className={`bracket-state bracket-state-${progress.key}`}>{progress.label}</span></div>
          <div className={`bracket-team ${match.winnerTeamId && match.winnerTeamId === match.teamA?.teamId ? "bracket-team-winner" : ""}`}>{match.teamA?.teamName || (match.status === "skipped" ? "Not needed" : match.status === "bye" ? "Bye" : "Waiting")}{match.winnerTeamId === match.teamA?.teamId && <Check aria-label="Winner" className="icon" />}</div>
          <div className={`bracket-team ${match.winnerTeamId && match.winnerTeamId === match.teamB?.teamId ? "bracket-team-winner" : ""}`}>{match.teamB?.teamName || (match.status === "skipped" ? "Not needed" : match.status === "bye" ? "Bye" : "Waiting")}{match.winnerTeamId === match.teamB?.teamId && <Check aria-label="Winner" className="icon" />}</div>
          {match.winnerCorrected && <p className="small muted" role="status">Winner corrected by management; recorded scores remain unchanged.</p>}
          <TournamentSchedule match={match} connected={live} />
          {match.reportedCT != null && match.reportedT != null && <p className="small muted" role="status">{tournament.bestOf === 1 ? `MatchZy final · started CT ${match.reportedCT} – ${match.reportedT} started T` : `Final map · CT ${match.reportedCT} – ${match.reportedT} T`}</p>}
          {match.teamAScore != null && match.teamBScore != null && <p className="small muted" role="status">Series · {match.teamA?.teamName} {match.teamAScore}–{match.teamBScore} {match.teamB?.teamName} maps</p>}
          {match.status === "pending" && tournament.bestOf === 1 && match.reportedCT != null && match.reportedCT === match.reportedT && <p className="small muted" role="status">The reported score is tied. Management must choose which team advances.</p>}
          {match.resultCT != null && match.resultT != null && <p className="small muted" role="status">Manual score · started CT {match.resultCT} – {match.resultT} started T</p>}
          <TournamentDispute dispute={match.dispute} canDispute={!!match.canDispute} connected={live} busy={busy} onSubmit={(reason) => onDispute(tournament.id, match.id, reason)} />
          {active && <section className="veto-panel" aria-label={`Map veto for round ${match.round} match ${match.number}`}>
            <div className="veto-heading"><strong>Map veto</strong><span className="small muted">{match.vetoStep < 6 ? `${match.vetoBans.length} bans · ${match.vetoMaps.length} picks` : match.vetoStep === 6 ? "Choose starting side" : "Complete"}</span></div>
            {match.vetoBans.length > 0 && <p className="small muted">Banned: <Sequence items={match.vetoBans.map(mapLabel)} /></p>}
            {match.vetoMaps.length > 0 && <p className="small muted">Picked: <Sequence items={match.vetoMaps.map(mapLabel)} /></p>}
            {match.vetoStep < 7 && <p className="small muted">{match.vetoTurnTeam ? `${match.vetoTurnTeam} to ${match.vetoStep < 6 ? `${picking ? "pick" : "ban"} a map` : "choose their starting side"}` : "Waiting for the next team"}</p>}
            {match.canVeto && match.vetoStep < 6 && <div className="veto-map-grid">{remainingMaps.map((map) => <Button key={map} variant="secondary" disabled={!live || busy} onClick={() => onAction(`/player/tournaments/${tournament.id}/matches/${match.id}/veto`, { map })}>{picking ? "Pick" : "Ban"} {mapLabel(map)}</Button>)}</div>}
            {match.canVeto && match.vetoStep === 6 && <div className="veto-map-grid"><Button variant="secondary" disabled={!live || busy} onClick={() => onAction(`/player/tournaments/${tournament.id}/matches/${match.id}/veto`, { side: "ct" })}>Start CT</Button><Button variant="secondary" disabled={!live || busy} onClick={() => onAction(`/player/tournaments/${tournament.id}/matches/${match.id}/veto`, { side: "t" })}>Start T</Button></div>}
            {match.vetoStep === 7 && <p className="small" role="status"><Sequence items={match.mapSequence.map(mapLabel)} /> · Team B starts {match.teamBSide?.toUpperCase()}. Waiting for the host to open the server room.</p>}
          </section>}
          {match.roomId && <><p className="small muted">Match room · {match.roomStatus || "pending"}{match.map && ` · ${mapLabel(match.map)}`}</p><Button variant="secondary" onClick={() => onViewMatches(match.roomId!)}>View match room</Button></>}
        </div>;
      }} />}
      <TournamentTeams tournament={tournament} />
      {tournament.winnerTeamId && <p role="status">Champion: {tournament.entries.find((entry) => entry.teamId === tournament.winnerTeamId)?.teamName || "Champion decided"}</p>}
    </div>
  </article>;
}

// A close confirmation is only valid for the room state it was opened on.
const roomKey = (match: PlayerMatch) => `${match.settingsRevision ?? ""}:${match.rosterFingerprint ?? ""}:${match.loadStatus ?? ""}`;

export function PlayerApp() {
  const fragmentInvite = window.location.hash.startsWith("#teams?") ? new URLSearchParams(window.location.hash.split("?", 2)[1]).get("invite") || "" : "";
  const initialInvite = fragmentInvite || (window.location.hash === "#teams" ? sessionStorage.getItem("clutchbase-pending-invite") || "" : "");
  const [identity, setIdentity] = useState<{ steamId: string | null; steamEnabled: boolean; gameName: string } | null>(null);
  const [sessionAttempt, setSessionAttempt] = useState(0);
  const [profileName, setProfileName] = useState("");
  const [savingName, setSavingName] = useState(false);
  const [profileNotice, setProfileNotice] = useState("");
  const [snapshot, setSnapshot] = useState<PlayerWorkspace | null>(null);
  const [live, setLive] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [busyMatch, setBusyMatch] = useState("");
  const [confirmPlayerClose, setConfirmPlayerClose] = useState<{ id: string; key: string } | null>(null);
  const [creatingRoom, setCreatingRoom] = useState(false);
  const [busyTeam, setBusyTeam] = useState(false);
  const [teamInvite, setTeamInvite] = useState("");
  const teamVersion = useRef("");
  teamVersion.current = `${identity?.steamId || ""}:${snapshot?.team?.id || ""}:${snapshot?.team?.revision ?? ""}`;
  const [matchFilter, setMatchFilter] = useState<"open" | "closed" | "all">("open");
  const [matchSearch, setMatchSearch] = useState("");
  const [serverSearch, setServerSearch] = useState("");
  const [joinableOnly, setJoinableOnly] = useState(false);
  const [view, setView, selectedEntityID] = useView(playerViews, "servers");
  const selectedRoomID = view === "matches" ? selectedEntityID : "";
  const selectedTournamentID = view === "tournaments" ? selectedEntityID : "";
  const selectedTournament = snapshot?.tournaments?.find((tournament) => tournament.id === selectedTournamentID);
  useEffect(() => {
    if (view === "tournaments" && selectedTournament) {
      const card = document.getElementById(`tournament-${selectedTournamentID}`);
      card?.focus(); card?.scrollIntoView?.({ block: "start" });
    }
  }, [view, selectedTournamentID, !!selectedTournament]);
  const playerMatches = snapshot?.matches || [];
  const visibleServers = (snapshot?.servers || []).filter((server) =>
    (!joinableOnly || server.canJoin) && `${server.name} ${server.map || ""} ${connection(server)}`.toLocaleLowerCase().includes(serverSearch.trim().toLocaleLowerCase())
  );
  const selectedRoom = playerMatches.find((match) => match.id === selectedRoomID);
  const openMatches = playerMatches.filter((match) => match.status === "open");
  const closedMatches = playerMatches.filter((match) => match.status === "closed");
  const filteredMatches = matchFilter === "open" ? openMatches : matchFilter === "closed" ? closedMatches : playerMatches;
  const visibleMatches = (selectedRoomID ? playerMatches.filter((match) => match.id === selectedRoomID || filteredMatches.includes(match)) : filteredMatches).filter((match) => match.id === selectedRoomID || `${match.title} ${match.hostName} ${match.map} ${(match.participants || []).map((p) => p.gameName).join(" ")}`.toLocaleLowerCase().includes(matchSearch.trim().toLocaleLowerCase()));
  useEffect(() => {
    let cancelled = false;
    void request<{ steamId: string | null; steamEnabled: boolean; gameName: string }>("", "/player/session")
      .then((value) => { if (!cancelled) { setIdentity(value); setProfileName(value.gameName); } })
      .catch(() => { if (!cancelled) setError("The API is unavailable."); });
    return () => { cancelled = true; };
  }, [sessionAttempt]);
  // Drops arrive when a match closes, so the count is read again then.
  const [newDrops, setNewDrops] = useState(0);
  const closedRooms = (snapshot?.matches || []).filter((match) => match.status === "closed").length;
  useEffect(() => {
    if (!identity?.steamId) { setNewDrops(0); return; }
    let cancelled = false;
    request<{ count: number }>("", "/player/drops/new").then((value) => { if (!cancelled) setNewDrops(value.count); }, () => { /* The badge is optional. */ });
    return () => { cancelled = true; };
  }, [identity?.steamId, closedRooms]);
  useEffect(() => {
    if (!identity?.steamId) return;
    return connectLive<PlayerWorkspace>("player", undefined,
      (next) => {
        setSnapshot((previous) => newerSnapshot(previous, next));
        setError("");
      },
      (online) => {
        setLive(online);
        if (!online) setError("Live connection lost. Reconnecting…");
      },
      () => {
        setIdentity((previous) => ({ steamId: null, steamEnabled: previous?.steamEnabled ?? true, gameName: "" }));
        setProfileName("");
        setSnapshot(null);
        setView("servers");
        setError("Your session expired. Sign in with Steam again.");
      },
    );
  }, [identity?.steamId]);
  async function signOut() {
    try {
      await request("", "/player/logout", { method: "POST" });
      setIdentity((previous) => ({ steamId: null, steamEnabled: previous?.steamEnabled ?? true, gameName: "" }));
      setSnapshot(null);
      setProfileName("");
      setLive(false);
      setView("servers");
      setError("");
    } catch { setError("Sign out failed. Try again."); }
  }
  async function copy(text: string) {
    try {
      await navigator.clipboard.writeText(text);
      setNotice("Connection command copied. Use the join password shared by the host.");
    } catch { setError("Clipboard unavailable. Select and copy the displayed address."); }
  }
  async function saveProfile(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setSavingName(true); setError(""); setProfileNotice("");
    try {
      const result = await request<{ gameName: string }>("", "/player/profile", {
        method: "PATCH", body: JSON.stringify({ gameName: profileName }),
      });
      setIdentity((previous) => previous ? { ...previous, gameName: result.gameName } : previous);
      setProfileName(result.gameName); setProfileNotice("In-game name saved");
    } catch (err) { setError(err instanceof Error ? err.message : "Could not save your name"); }
    finally { setSavingName(false); }
  }
  async function createRoom(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const form = event.currentTarget;
    const data = new FormData(form);
    setCreatingRoom(true); setError("");
    try {
      await request("", "/player/matches", { method: "POST", body: JSON.stringify({ hostId: data.get("hostId"), title: data.get("title"), map: data.get("map") || "", playersPerSide: Number(data.get("playersPerSide")), side: data.get("side"), overtime: data.get("overtime") !== null, manualReady: data.get("manualReady") !== null }) });
      form.reset(); setNotice("Room opened. It will appear when the live view updates.");
    } catch (err) { setError(err instanceof Error ? err.message : "Could not open match room"); }
    finally { setCreatingRoom(false); }
  }
  async function matchAction(match: PlayerMatch, action: "join" | "leave" | "ready" | "side", joinSide?: "ct" | "t") {
    setBusyMatch(match.id); setError("");
    const side = action === "side" ? (match.mySide === "ct" ? "t" : "ct") : "";
    const route = action === "side" ? "side" : action;
    try {
      await request("", `/player/matches/${match.id}/${route}`, action === "ready"
        ? { method: "PATCH", body: JSON.stringify({ ready: !match.myReady }) }
        : action === "side" ? { method: "PATCH", body: JSON.stringify({ side }) }
        : { method: "POST", ...(action === "join" ? { body: JSON.stringify({ side: joinSide }) } : {}) });
    } catch (err) { setError(err instanceof Error ? err.message : "Match action failed"); }
    finally { setBusyMatch(""); }
  }
  async function manageOwnRoom(match: PlayerMatch, action: "load" | "close") {
    setBusyMatch(match.id); setError("");
    try { await request("", `/player/matches/${match.id}/${action}`, { method: "POST" }); setConfirmPlayerClose(null); }
    catch (err) { setError(err instanceof Error ? err.message : "Could not update match room"); }
    finally { setBusyMatch(""); }
  }
  async function voteMap(match: PlayerMatch, map: string) {
    setBusyMatch(match.id); setError("");
    try { await request("", `/player/matches/${match.id}/map-vote`, map ? { method: "PUT", body: JSON.stringify({ map }) } : { method: "DELETE" }); }
    catch (err) { setError(err instanceof Error ? err.message : "Could not save map vote"); }
    finally { setBusyMatch(""); }
  }
  async function chooseVotedMap(match: PlayerMatch, map: string) {
    if (!match.actions.edit || !match.settingsRevision) return;
    setBusyMatch(match.id); setError("");
    try {
      const result = await request<{ readinessReset: boolean }>("", `/player/matches/${match.id}/settings`, { method: "PATCH", body: JSON.stringify({ title: match.title, map, playersPerSide: match.playersPerSide, overtime: match.overtime, manualReady: !!match.manualReady, settingsRevision: match.settingsRevision }) });
      setNotice(result.readinessReset ? "Map selected. Everyone must ready up again." : "Map selected.");
    } catch (err) { setError(err instanceof Error ? err.message : "Could not select map"); }
    finally { setBusyMatch(""); }
  }
  async function submitReport(event: FormEvent<HTMLFormElement>, match: PlayerMatch) {
    event.preventDefault();
    const form = event.currentTarget;
    const description = String(new FormData(form).get("description") || "");
    setBusyMatch(match.id); setError("");
    try { await request("", `/player/matches/${match.id}/report`, { method: "POST", body: JSON.stringify({ description }) }); form.reset(); setNotice("Report submitted. You can follow it in My reports."); }
    catch (err) { setError(err instanceof Error ? err.message : "Could not submit report"); }
    finally { setBusyMatch(""); }
  }
  async function controlMatch(match: PlayerMatch, action: "pause" | "resume") {
    setBusyMatch(match.id); setError("");
    try {
      await request("", `/player/matches/${match.id}/control`, { method: "POST", body: JSON.stringify({ action, revision: match.controlRevision }) });
    } catch (err) { setError(err instanceof Error ? err.message : "Match control failed"); }
    finally { setBusyMatch(""); }
  }
  async function teamAction(path: string, options: RequestInit): Promise<boolean> {
    const requestedTeamVersion = teamVersion.current;
    setBusyTeam(true); setError("");
    try {
      const result = await request<{ code?: string }>("", path, options);
      if (result?.code && requestedTeamVersion === teamVersion.current) {
        setTeamInvite(result.code);
        try { await navigator.clipboard.writeText(result.code); setNotice("Invite generated and copied. It expires in 24 hours."); }
        catch { setNotice("Invite generated. Copy the displayed code; it expires in 24 hours."); }
      }
      return true;
    } catch (err) { setError(err instanceof Error ? err.message : "Team action failed"); return false; }
    finally { setBusyTeam(false); }
  }
  useEffect(() => { setTeamInvite(""); }, [snapshot?.team?.id, snapshot?.team?.revision, identity?.steamId]);
  async function submitTeam(event: FormEvent<HTMLFormElement>, joining: boolean) {
    event.preventDefault(); const form = new FormData(event.currentTarget);
    const success = await teamAction(joining ? "/player/teams/join" : "/player/teams", { method: "POST", body: JSON.stringify(joining ? { code: form.get("code") } : { name: form.get("name") }) });
    if (joining && success) { sessionStorage.removeItem("clutchbase-pending-invite"); if (window.location.hash.startsWith("#teams?")) window.history.replaceState(null, "", "#teams"); }
  }
  async function publicTournamentAction(path: string) { await teamAction(path, { method: "POST" }); }
  async function submitVeto(path: string, selection?: { map?: string; side?: "ct" | "t" }) {
    await teamAction(path, { method: "POST", ...(selection ? { body: JSON.stringify(selection) } : {}) });
  }
  async function submitTournamentDispute(tournamentID: string, matchID: string, reason: string) {
    return teamAction(`/player/tournaments/${tournamentID}/matches/${matchID}/dispute`, { method: "POST", body: JSON.stringify({ reason }) });
  }
  const shownView = identity?.steamId || view === "access" ? view : "servers";
  useEffect(() => {
    if (shownView === "matches" && selectedRoom) setMatchFilter(selectedRoom.status);
  }, [shownView, selectedRoomID, selectedRoom?.status]);
  useEffect(() => {
    if (shownView !== "matches" || !selectedRoomID || !selectedRoom) return;
    const card = document.getElementById(`match-room-${selectedRoomID}`);
    card?.focus();
    card?.scrollIntoView?.({ block: "center" });
  }, [shownView, selectedRoomID, matchFilter, !!selectedRoom]);
  return (
    <div className="app-shell public-shell">
      <aside className="sidebar">
        <a className="brand" href="/play"><BrandMark /><span>clutchbase.</span></a>
        <nav aria-label="Public pages">
          <button className={`nav-item nav-button ${shownView === "servers" ? "selected" : ""}`} aria-current={shownView === "servers" ? "page" : undefined} onClick={() => setView("servers")}>Servers {snapshot && <span className="count">{snapshot.servers.length}</span>}</button>
          {identity?.steamId && <>
            <button className={`nav-item nav-button ${shownView === "matches" ? "selected" : ""}`} aria-current={shownView === "matches" ? "page" : undefined} onClick={() => setView("matches")}>Matches {snapshot && <span className="count">{snapshot.matches.length}</span>}</button>
            <button className={`nav-item nav-button ${shownView === "tournaments" ? "selected" : ""}`} aria-current={shownView === "tournaments" ? "page" : undefined} onClick={() => setView("tournaments")}>Tournaments {snapshot && <span className="count">{snapshot.tournaments?.length || 0}</span>}</button>
            <button className={`nav-item nav-button ${shownView === "teams" ? "selected" : ""}`} aria-current={shownView === "teams" ? "page" : undefined} onClick={() => setView("teams")}>My team {snapshot?.team && <span className="count">{snapshot.team.members.length}</span>}</button>
            <button className={`nav-item nav-button ${shownView === "history" ? "selected" : ""}`} aria-current={shownView === "history" ? "page" : undefined} onClick={() => setView("history")}>Match history</button>
            <button className={`nav-item nav-button ${shownView === "schedule" ? "selected" : ""}`} aria-current={shownView === "schedule" ? "page" : undefined} onClick={() => setView("schedule")}>Schedule</button>
            <button className={`nav-item nav-button ${shownView === "stats" ? "selected" : ""}`} aria-current={shownView === "stats" ? "page" : undefined} onClick={() => setView("stats")}>My statistics</button>
            <button className={`nav-item nav-button ${shownView === "leaderboard" ? "selected" : ""}`} aria-current={shownView === "leaderboard" ? "page" : undefined} onClick={() => setView("leaderboard")}>Leaderboard</button>
            <button className={`nav-item nav-button ${shownView === "skins" ? "selected" : ""}`} aria-current={shownView === "skins" ? "page" : undefined} onClick={() => setView("skins")}>Skins{newDrops > 0 && <span className="nav-badge">{newDrops} new</span>}</button>
            <button className={`nav-item nav-button ${shownView === "reports" ? "selected" : ""}`} aria-current={shownView === "reports" ? "page" : undefined} onClick={() => setView("reports")}>My reports</button>
            <button className={`nav-item nav-button ${shownView === "access" ? "selected" : ""}`} aria-current={shownView === "access" ? "page" : undefined} onClick={() => setView("access")}>Access requests</button>
            <button className={`nav-item nav-button ${shownView === "profile" ? "selected" : ""}`} aria-current={shownView === "profile" ? "page" : undefined} onClick={() => setView("profile")}>Profile</button>
          </>}
        </nav>
        <a className="nav-item" href="/manage">Manage</a>
        {identity?.steamId && <Button variant="ghost" className="logout" onClick={() => void signOut()}><LogOut aria-hidden="true" className="icon" />Sign out</Button>}
      </aside>
      <div className="workspace">
        <main className="content" id="play">
          <div className="page-heading"><h1>{shownView === "servers" ? "Servers" : shownView === "matches" ? "Matches" : shownView === "tournaments" ? "Tournaments" : shownView === "schedule" ? "Schedule" : shownView === "teams" ? "My team" : shownView === "history" ? "Match history" : shownView === "stats" ? "My statistics" : shownView === "leaderboard" ? "Leaderboard" : shownView === "skins" ? "Skins" : shownView === "reports" ? "My reports" : shownView === "access" ? "Access requests" : "Profile"}</h1>{identity?.steamId && <span className="small muted">SteamID {identity.steamId}</span>}</div>
          {error && <p className="error banner" role="alert">{error}</p>}
          {notice && <p className="small muted" role="status">{notice}</p>}
          {profileNotice && <p className="small muted" role="status">{profileNotice}</p>}
          {identity?.steamId && shownView === "profile" && <form id="profile" className="profile-form" onSubmit={(event) => void saveProfile(event)}>
            <label>In-game name<input value={profileName} onChange={(event) => setProfileName(event.target.value)} required minLength={1} maxLength={32} placeholder="Name friends see in room rosters" /></label>
            <Button variant="secondary" type="submit" disabled={savingName || !live}>{savingName ? "Saving…" : "Save in-game name"}</Button>
            <p className="small muted">This name appears in match room rosters. It is not fetched from Steam.</p>
          </form>}
          {identity?.steamId && shownView === "teams" && <section className="match-rooms" aria-label="Team management">
            {!snapshot ? <p role="status">Loading your team…</p> : !snapshot.team ? <div className="empty"><p>You are not on a team yet.</p><div className="server-grid"><article className="server-card"><div className="server-body"><form onSubmit={(event) => void submitTeam(event, false)}><label>Team name<input name="name" required maxLength={48} placeholder="Raven Five" /></label><Button variant="primary" type="submit" disabled={!live || busyTeam}>{busyTeam ? "Saving…" : "Create team"}</Button></form></div></article><article className="server-card"><div className="server-body"><form onSubmit={(event) => void submitTeam(event, true)}><label>Invite code<input name="code" defaultValue={initialInvite} required minLength={20} autoComplete="off" placeholder="Paste an invite code" /></label><Button variant="secondary" type="submit" disabled={!live || busyTeam}>{busyTeam ? "Joining…" : "Join team"}</Button></form></div></article></div></div> : <PublicTeam key={snapshot.team.id} team={snapshot.team} steamId={identity.steamId} live={live} busy={busyTeam} invite={teamInvite} onAction={teamAction} />}
          </section>}
          {identity?.steamId && shownView === "tournaments" && <section className="match-rooms" aria-label="Tournaments">
            <TournamentPicker tournaments={snapshot?.tournaments || []} loading={!snapshot} selectedID={selectedTournamentID} onSelect={(id) => setView("tournaments", id)} onBack={() => setView("tournaments")} />
            {snapshot && <div className="server-grid">{(selectedTournament ? [selectedTournament] : []).map((tournament) => <PlayerTournamentCard key={tournament.id} tournament={tournament} live={live} busy={busyTeam} teamName={snapshot.team?.name} onAction={(path, selection) => void submitVeto(path, selection)} onWithdraw={(id, selection) => teamAction(`/player/tournaments/${id}/registration`, { method: "DELETE", body: JSON.stringify(selection) })} onViewMatches={(roomId) => setView("matches", roomId)} onDispute={submitTournamentDispute} />)}</div>}
          </section>}
          {shownView === "servers" && (!identity ? <div className="empty">{error ? <><p>Unable to load your session.</p><Button variant="secondary" onClick={() => { setError(""); setSessionAttempt((attempt) => attempt + 1); }}>Try again</Button></> : <p role="status">Loading your session…</p>}</div> : !identity.steamId ? (
            <div className="empty">
              <p>Sign in to see the servers you have access to.</p>
              {identity.steamEnabled ? <a className="btn btn-primary steam-sign-in" href={`/api/auth/steam?returnTo=${encodeURIComponent(initialInvite ? "#teams" : viewHash(view, selectedEntityID))}`} onClick={() => { if (fragmentInvite) sessionStorage.setItem("clutchbase-pending-invite", fragmentInvite); }}>Sign in with Steam <ExternalLink aria-hidden="true" className="icon" /></a> : <p className="muted">Steam sign-in is not configured on this instance.</p>}
              <p className="small muted">Server administrators can use <a href="/manage">Manage</a>.</p>
            </div>
          ) : !snapshot ? <div className="empty" role="status">Connecting to your servers…</div> : snapshot.servers.length === 0 ? (
            <div className="empty"><p>No servers have been shared with your SteamID yet.</p><p className="small muted">Ask the host to add your SteamID to a server’s whitelist.</p></div>
          ) : <><div className="fleet-filters" role="search" aria-label="Filter servers">
            <label>Search servers<input type="search" value={serverSearch} onChange={(event) => setServerSearch(event.target.value)} placeholder="Name, map or address" /></label>
            <label>Availability<select value={joinableOnly ? "joinable" : "all"} onChange={(event) => setJoinableOnly(event.target.value === "joinable")}><option value="all">All servers</option><option value="joinable">Ready to join</option></select></label>
            <span className="small muted" role="status">{visibleServers.length} of {snapshot.servers.length} servers</span>
          </div>{visibleServers.length === 0 && <p role="status">No servers match these filters.</p>}<PlayerServerTable servers={visibleServers} rooms={snapshot.matches} live={live} onCopy={(server) => void copy(`connect ${connection(server)}`)} onRoom={(id) => setView("matches", id)} /></>)}
          {identity?.steamId && shownView === "matches" && <section className="match-rooms" id="player-matches" aria-labelledby="player-matches-heading">
            <h2 id="player-matches-heading" className="visually-hidden">Matches</h2>
            {!!snapshot?.servers.some((server) => server.canOpenMatch) && <details><summary>Open a match</summary><form className="match-create-form" onSubmit={(event) => void createRoom(event)}>
              <label>Server<select name="hostId" required defaultValue=""><option value="">Choose a server…</option>{snapshot.servers.filter((server) => server.canOpenMatch).map((server) => <option key={server.id} value={server.id}>{server.name}</option>)}</select></label>
              <label>Match name<input name="title" required maxLength={80} /></label>
              <label>Map<select name="map" defaultValue=""><option value="">Current server map</option>{(snapshot.maps || []).map((map) => <option key={map} value={map}>{mapLabel(map)}</option>)}</select></label>
              <label>Room size<select name="playersPerSide" defaultValue="5">{[1, 2, 3, 4, 5].map((size) => <option key={size} value={size}>{size}v{size}</option>)}</select></label>
              <label>Your side<select name="side" defaultValue="ct"><option value="ct">CT</option><option value="t">T</option></select></label>
              <label className="overtime-choice"><input type="checkbox" name="overtime" /> Enable overtime</label>
              <label className="overtime-choice"><input type="checkbox" name="manualReady" /> Require in-game ready</label>
              <p className="small muted">Players use .ready in CS2 before starting. This requires an updated host agent and reporter; uneven teams always use in-game ready.</p>
              <p className="small muted">You join this room automatically. You can load the match when both sides are ready.</p>
              <Button variant="primary" type="submit" disabled={!live || creatingRoom}>{creatingRoom ? "Opening…" : "Open match room"}</Button>
            </form></details>}
            {!snapshot && <p role="status">Connecting to your matches…</p>}
            {snapshot && snapshot.matches.length >= 50 && <p className="small muted">Showing active and unresolved rooms and up to 50 recent closed rooms.</p>}
            {snapshot && snapshot.matches.length === 0 && !selectedRoomID && <p className="small muted">No matches available.</p>}
            {snapshot && selectedRoomID && !selectedRoom && <div className="empty" role="status"><p>This match room is not available to your account. If it was completed, check Match history.</p><Button variant="secondary" onClick={() => setView("history")}>View match history</Button></div>}
            {snapshot && !selectedRoomID && snapshot.matches.length > 0 && <><MatchFilter value={matchFilter} onChange={(filter) => { setMatchFilter(filter); if (selectedRoomID) setView("matches"); }} openCount={openMatches.length} closedCount={closedMatches.length} label="Filter match rooms" /><label>Search match rooms<input aria-label="Search match rooms" type="search" value={matchSearch} onChange={(event) => setMatchSearch(event.target.value)} /></label>{matchSearch && <Button type="button" variant="secondary" onClick={() => setMatchSearch("")}>Clear search</Button>}</>}
            {snapshot && !selectedRoomID && snapshot.matches.length > 0 && visibleMatches.length === 0 && <p className="small muted" role="status">{matchSearch ? "No match rooms match your search." : `No ${matchFilter} match rooms.`} Use Match history to browse recorded results.</p>}
            {selectedRoomID && <Button variant="ghost" size="sm" icon={ArrowLeft} className="back-link" onClick={() => setView("matches")}>Back to matches</Button>}
            {!selectedRoomID && visibleMatches.length > 0 && <PlayerMatchTable matches={visibleMatches} onSelect={(id) => setView("matches", id)} />}
            <div className="server-grid match-grid">{(selectedRoom ? [selectedRoom] : []).map((match) => {
              const matchServer = snapshot?.servers.find((server) => server.id === match.hostId);
              const roomStatus = matchRoomStatus(match);
              return <article className="server-card match-card public-room-card" id={`match-room-${match.id}`} tabIndex={-1} key={match.id}>
              <div className="server-body"><div className="room-head"><div><h2>{match.title}</h2><p className="server-meta">{match.hostName} · {mapLabel(match.map)} · {match.overtime ? "Overtime on" : "Overtime off"}{match.manualReady && " · In-game ready required"} · {match.players} joined · {match.ready} ready</p></div><span className={`status status-${roomStatus.state}`}><i aria-hidden="true" />{roomStatus.label}</span></div>
                                {match.status === "open" ? <JoinSteps steps={joinSteps(match, matchServer)} nextStep={matchNextStep(match, matchServer, live)}>
                  {match.actions.load && <Button variant="primary" disabled={!live || busyMatch === match.id} onClick={() => void manageOwnRoom(match, "load")}>Load match</Button>}
                  {(match.actions.ready || match.actions.unready) && <Button variant={match.myReady ? "secondary" : "primary"} disabled={!live || busyMatch === match.id} onClick={() => void matchAction(match, "ready")}>{busyMatch === match.id ? "Saving…" : match.myReady ? "Unready" : "Ready up"}</Button>}
                  {match.actions.switchSide && <Button disabled={!live || busyMatch === match.id} onClick={() => void matchAction(match, "side")}>Switch sides</Button>}
                  {match.joined && match.loadStatus === "complete" && !match.setupUnloaded && matchServer?.canJoin && <><code>connect {connection(matchServer)}</code>{live && <LinkButton variant="primary" icon={Play} href={steamConnect(matchServer)}>Join in CS2</LinkButton>}<Button variant="secondary" icon={Copy} disabled={!live} onClick={() => void copy(`connect ${connection(matchServer)}`)}>Copy connect command</Button></>}
                  {match.actions.leave && <Button variant="ghost" disabled={!live || busyMatch === match.id} onClick={() => void matchAction(match, "leave")}>Leave room</Button>}
                </JoinSteps> : <p className="small muted" role="status">{matchNextStep(match, matchServer, live)}</p>}
                {match.joined && match.loadBlockers && match.loadBlockers.length > 0 && <div className="match-preflight"><strong>Before loading</strong><ul>{loadBlockerLabels(match.loadBlockers).map((blocker, index) => <li key={index}>{blocker}</li>)}</ul></div>}
                {match.manualReady && match.loadStatus === "" && matchServer && !matchServer.supportsManualReady && <p className="small error" role="status">The host must update the agent and reporter before loading this match with in-game ready.</p>}
                {matchServer?.gameBuildStatus === "outdated" && <p className="small error" role="status">{!live && "Last reported: "}CS2 server update available. Connections may fail until the host updates it.</p>}
                <RoomLiveScore score={match.liveScore} connected={live} active={match.matchPhase === "live" || match.matchPhase === "paused"} />
                {match.actions.close && (confirmPlayerClose?.id !== match.id ? <Button variant="secondary" disabled={!live || busyMatch === match.id} onClick={() => setConfirmPlayerClose({ id: match.id, key: roomKey(match) })}>Close room</Button> : <div className="team-confirmation">{confirmPlayerClose.key !== roomKey(match) ? <p className="error" role="alert">The room changed. Keep it and review before closing.</p> : <p>Close this unstarted room?</p>}<Button variant="secondary" disabled={!live || busyMatch === match.id || confirmPlayerClose.key !== roomKey(match)} onClick={() => void manageOwnRoom(match, "close")}>Confirm close room</Button><Button variant="secondary" disabled={busyMatch === match.id} onClick={() => setConfirmPlayerClose(null)}>Keep room</Button></div>)}

                <MatchLineups participants={match.participants} playersPerSide={match.playersPerSide} ctPlayers={match.ctPlayers} tPlayers={match.tPlayers}
                  renderPlayer={(participant, index) => <div className="match-player" key={`${participant.side}-${index}`}><PlayerScore participant={participant} matchId={match.id} online={live} showReady={match.status === "open"} compact /><PlayerRoomRemove match={match} participant={participant} connected={live} /></div>}
                  renderSideActions={(side) => {
                    if (!match.joined && match.status === "open") {
                      const canJoin = side === "ct" ? match.actions.joinCT : match.actions.joinT;
                      const sideCount = side === "ct" ? match.ctPlayers : match.tPlayers;
                      return <button type="button" className={`match-side-join match-side-join-${side}`} aria-label={canJoin ? `Join ${side.toUpperCase()} side in ${match.title}` : `${side.toUpperCase()} side ${sideCount >= match.playersPerSide ? "full" : "unavailable"}`} disabled={!live || !canJoin || busyMatch === match.id} onClick={() => void matchAction(match, "join", side)}>
                        {canJoin ? `Join ${side.toUpperCase()}` : sideCount >= match.playersPerSide ? `${side.toUpperCase()} full` : `${side.toUpperCase()} unavailable`}
                      </button>;
                    }
                    return null;
                  }} />
                <MatchMapVote votes={match.mapVotes || []} maps={snapshot?.maps || []} current={match.map} mine={match.myMapVote} canVote={match.actions.voteMap} canChoose={!!match.actions.edit && !!match.settingsRevision} connected={live} busy={busyMatch === match.id} onVote={(map) => void voteMap(match, map)} onChoose={(map) => void chooseVotedMap(match, map)} />
                {match.loadStatus === "pending" && <p className="small muted" role="status">Loading the MatchZy setup…</p>}
                {match.loadStatus === "complete" && !match.setupUnloaded && <p className="small muted" role="status">MatchZy confirmed the setup was loaded · {match.joined ? "your side is locked" : "the roster is locked"}</p>}
                {match.joined && match.loadStatus === "complete" && match.status === "open" && !match.setupUnloaded && matchServer?.canJoin && <p className="small muted">Use the join password shared by the host.</p>}
                {match.joined && match.loadStatus === "complete" && match.status === "open" && !match.setupUnloaded && !matchServer?.canJoin && <p className="small muted" role="status">Waiting for the server to be ready before showing the connect command.</p>}
                {match.setupUnloaded && <p role="status">No match setup is currently loaded on the server. The host can close this room.</p>}
                {match.loadStatus === "complete" && match.status === "open" && !match.setupUnloaded && (!match.manualReady && match.ctPlayers === match.tPlayers
                  ? <p className="small muted">Balanced rosters auto-ready in MatchZy when players join their assigned sides.</p>
                  : <p className="small muted">{match.ctPlayers === match.tPlayers ? "Players use MatchZy’s in-game .ready command before starting." : "Uneven rosters use MatchZy’s in-game .ready command. Wait until everyone on the larger side has joined first."}</p>)}
                {match.endedAt && <p className="small muted" role="status">MatchZy ended the match without recording a winner</p>}
                {match.resultCT != null && match.resultT != null && <p role="status">Manual result · started CT {match.resultCT} – {match.resultT} started T</p>}
                {match.reportedCT != null && match.reportedT != null && <p role="status">{match.seriesMatch ? `Reported final map · CT ${match.reportedCT} – ${match.reportedT} T` : `Reported final score · started CT ${match.reportedCT} – ${match.reportedT} started T`}</p>}
                {match.loadStatus === "failed" && <p className="small error" role="status">Match setup failed: {match.loadError || "ask the host to retry"}</p>}
                {(match.actions.pause || match.actions.resume || match.controlStatus === "pending" || match.controlStatus === "failed" || match.matchPhase === "live" || match.matchPhase === "paused") && <section className="match-admin-controls" aria-label={`Match controls for ${match.title}`}>
                  <div><strong>{match.matchPhase === "paused" ? "Match paused or pause requested" : match.matchPhase === "live" ? "Match live" : "Match controls"}</strong>
                    <p className="small muted" role="status">{match.controlStatus === "pending" ? `${match.controlAction === "pause" ? "Pause" : match.controlAction === "resume" ? "Resume" : "End"} requested. Waiting for MatchZy.` : match.controlStatus === "failed" ? match.controlError || "Match control failed. Wait for fresh server state before retrying." : "Pause and resume requests are applied by MatchZy."}</p>
                  </div>
                  {match.matchPhase === "live" && <PauseVoting threshold={match.pauseVoteThreshold} votes={match.pauseVotes} voted={match.myPauseVote} canVote={match.actions.pause} connected={live} busy={busyMatch === match.id} onVote={() => void controlMatch(match, "pause")} />}
                  <div className="heading-actions">
                    {match.actions.resume && <Button variant="secondary" disabled={!live || busyMatch === match.id} onClick={() => void controlMatch(match, "resume")}>Request resume</Button>}
                  </div>
                </section>}
                <div className="public-room-tools"><ShareRoom id={match.id} title={match.title} /><RoomReopen id={match.id} title={match.title} revision={match.settingsRevision} allowed={!!match.actions.reopen} connected={live} /><PlayerRoomSettings match={match} maps={snapshot?.maps || []} connected={live} /><PlayerRoomShuffle match={match} connected={live} /></div>
                {match.actions.report && <details><summary>Report a problem</summary><form className="match-report-form" onSubmit={(event) => void submitReport(event, match)}><label>Describe the problem<textarea name="description" required maxLength={1000} rows={3} /></label><p className="small muted">Only you and administrators can see this report. One report per match.</p><Button variant="secondary" type="submit" disabled={!live || busyMatch === match.id}>Submit report</Button></form></details>}
                {match.joined && <p className="small muted">Your side: {match.mySide.toUpperCase() || "not selected"} · {match.myReady ? "ready" : "not ready"}</p>}
              </div>
              </article>;
            })}</div>
          </section>}
          {identity?.steamId && shownView === "history" && <MatchHistory player />}
          {identity?.steamId && shownView === "stats" && <Statistics player />}
          {identity?.steamId && shownView === "leaderboard" && <Leaderboard player />}
          {identity?.steamId && shownView === "skins" && <PlayerSkins key={identity.steamId} onDropsSeen={() => setNewDrops(0)} />}
          {identity?.steamId && shownView === "reports" && <Reports player />}
          {shownView === "access" && <PlayerAccessRequests key={`${identity?.steamId || "anonymous"}:${selectedEntityID}`} identity={identity} hostId={selectedEntityID} />}
          {identity?.steamId && shownView === "schedule" && <FixtureSchedule tournaments={snapshot?.tournaments || []} connected={live} loading={!snapshot} onOpen={(id) => setView("tournaments", id)} />}
        </main>
      </div>
    </div>
  );
}
