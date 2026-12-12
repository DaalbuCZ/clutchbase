import { useEffect, useState } from "react";
import { Button, Confirmation } from "./ui";
import type { Tournament } from "./api";

export function TournamentCancellation({ tournament, connected, busy, onCancel }: { tournament: Tournament; connected: boolean; busy: boolean; onCancel: (phase: string) => Promise<boolean> }) {
  const [phase, setPhase] = useState("");
  const [submitted, setSubmitted] = useState(false);
  useEffect(() => { if (tournament.status === "cancelled") { setPhase(""); setSubmitted(false); } }, [tournament.status]);
  if (!phase && !tournament.canCancel) return null;
  if (!phase) return <Button variant="ghost" disabled={!connected || busy} onClick={() => { setPhase(tournament.status); setSubmitted(false); }}>Cancel tournament</Button>;
  const stale = phase !== tournament.status || !tournament.canCancel;
  return <Confirmation label={`Cancel ${tournament.name}`} as="section" stale={stale && "The tournament changed. Close this confirmation and review its current stage."} status={submitted && "Cancellation accepted. Waiting for the updated tournament."} actions={<><Button variant="secondary" disabled={!connected || busy || stale || submitted} onClick={async () => { if (await onCancel(phase)) setSubmitted(true); }}>Confirm cancellation</Button><Button variant="secondary" disabled={busy} onClick={() => setPhase("")}>Keep tournament</Button></>}>
    <p>Cancel {tournament.name}? Its registrations remain in history, and this tournament releases its roster locks. This cannot be undone.</p>
  </Confirmation>;
}
