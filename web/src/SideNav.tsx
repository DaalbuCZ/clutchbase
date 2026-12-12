export type NavItem<V extends string> = { id: V; label: string; count?: number; badge?: string };
export type NavGroup<V extends string> = { label: string; items: NavItem<V>[] };

// The page title is the menu label, so the two never disagree.
export function navLabel<V extends string>(groups: NavGroup<V>[], view: V): string {
  return groups.flatMap((group) => group.items).find((item) => item.id === view)?.label ?? "";
}

// Menu items grouped by what they are for; empty groups are left out.
export function SideNav<V extends string>({ label, groups, current, onSelect }: { label: string; groups: NavGroup<V>[]; current: V; onSelect: (view: V) => void }) {
  return <nav aria-label={label}>
    {groups.filter((group) => group.items.length > 0).map((group) => <div key={group.label} className="nav-group" role="group" aria-label={group.label}>
      <span className="nav-group-label" aria-hidden="true">{group.label}</span>
      {group.items.map((item) => <button key={item.id} type="button" className={`nav-item nav-button ${current === item.id ? "selected" : ""}`} aria-current={current === item.id ? "page" : undefined} onClick={() => onSelect(item.id)}>
        {item.label}{item.count !== undefined && <> <span className="count">{item.count}</span></>}{item.badge && <span className="nav-badge">{item.badge}</span>}
      </button>)}
    </div>)}
  </nav>;
}
