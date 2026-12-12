import type { Tournament } from "./api";

const formats: Record<NonNullable<Tournament["format"]>, string> = { single_elimination: "Single elimination", double_elimination: "Double elimination", round_robin: "Round robin" };
const statuses: Record<string, string> = { open: "Registration open", checkin: "Team check-in", active: "Active", complete: "Completed", cancelled: "Cancelled" };
const entries: Record<string, string> = { registered: "Registered", checked_in: "Checked in", eliminated: "Eliminated", winner: "Winner", withdrawn: "Withdrawn" };

export const formatLabel = (format?: string) => formats[(format || "single_elimination") as keyof typeof formats] || format || "";
export const tournamentStatusLabel = (status: string) => statuses[status] || status;
export const entryStatusLabel = (status: string) => entries[status] || status.replace(/_/g, " ");
export const tournamentStatusState = (status: string) => status === "active" || status === "checkin" ? "running" : status === "open" ? "starting" : "stopped";
