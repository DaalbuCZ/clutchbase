import { Tabs } from "./ui";

export type MatchFilterValue = "open" | "closed" | "all";

export function MatchFilter({ value, onChange, openCount, closedCount, label }: {
  value: MatchFilterValue;
  onChange: (value: MatchFilterValue) => void;
  openCount: number;
  closedCount: number;
  label: string;
}) {
  return <Tabs label={label} value={value} onChange={onChange} options={[
    { value: "open", label: "Open", count: openCount },
    { value: "closed", label: "Closed", count: closedCount },
    { value: "all", label: "All", count: openCount + closedCount },
  ]} />;
}
