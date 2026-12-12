import { Fragment, useEffect, useRef, type AnchorHTMLAttributes, type ButtonHTMLAttributes, type InputHTMLAttributes, type ReactNode } from "react";
import { ChevronRight, Crosshair, X, type LucideIcon } from "lucide-react";
import "./ui.css";

export { ArrowLeft, ArrowRight, Check, Copy, ExternalLink, LogOut, Plus, X } from "lucide-react";

type ButtonProps = ButtonHTMLAttributes<HTMLButtonElement> & {
  variant?: "primary" | "secondary" | "ghost" | "danger";
  size?: "sm" | "md";
  icon?: LucideIcon;
  iconEnd?: LucideIcon;
};

type LinkButtonProps = AnchorHTMLAttributes<HTMLAnchorElement> & {
  variant?: ButtonProps["variant"];
  size?: ButtonProps["size"];
  icon?: ButtonProps["icon"];
};

// A link that looks like a button, for actions that leave the page.
export function LinkButton({ variant = "secondary", size = "md", icon: Lead, className = "", children, ...rest }: LinkButtonProps) {
  return <a className={`btn btn-${variant}${size === "sm" ? " btn-sm" : ""}${className ? ` ${className}` : ""}`} {...rest}>
    {Lead && <Lead aria-hidden="true" className="icon" />}
    {children}
  </a>;
}

// One button for every action; the variant carries meaning, not the page it is on.
export function Button({ variant = "secondary", size = "md", icon: Lead, iconEnd: Trail, className = "", children, type = "button", ...rest }: ButtonProps) {
  return (
    <button type={type} className={`btn btn-${variant}${size === "sm" ? " btn-sm" : ""}${className ? ` ${className}` : ""}`} {...rest}>
      {Lead && <Lead aria-hidden="true" className="icon" />}
      {children}
      {Trail && <Trail aria-hidden="true" className="icon" />}
    </button>
  );
}

// Ordered items such as a map sequence, separated by a chevron instead of a text arrow.
export function Sequence({ items, render = (item) => item }: { items: string[]; render?: (item: string) => ReactNode }) {
  return (
    <span className="sequence">
      {items.map((item, index) => (
        <Fragment key={`${item}-${index}`}>
          {index > 0 && <ChevronRight aria-label="then" className="icon sequence-sep" />}
          {render(item)}
        </Fragment>
      ))}
    </span>
  );
}

export function BrandMark() {
  return <span className="mark" aria-hidden="true"><Crosshair className="icon" strokeWidth={2.25} /></span>;
}

// The title of a page, with its page-level actions beside it.
// `status` is a live line under the title, such as when the data was updated.
export function PageHeading({ title, id, status, children }: { title: ReactNode; id?: string; status?: ReactNode; children?: ReactNode }) {
  const heading = <h1 id={id}>{title}</h1>;
  return <div className="page-heading">
    {status === undefined ? heading : <div>{heading}<p className="small muted" role="status">{status}</p></div>}
    {children}
  </div>;
}

// A coloured dot and a label. The state names the colour (running, starting,
// stopped, error, offline, open, ...); the label is what the user reads.
export function StatusBadge({ state, color, children }: { state?: string; color?: string; children: ReactNode }) {
  return <span className={`status${state ? ` status-${state}` : ""}`}><i aria-hidden="true" style={color ? { background: color } : undefined} />{children}</span>;
}

export type TabOption<V extends string> = { value: V; label: ReactNode; count?: number };

// Mutually exclusive choices that switch what is shown below them: filters and
// page sections. Each choice is a toggle button so the pressed one is announced.
export function Tabs<V extends string>({ label, options, value, onChange, disabled, className = "" }: {
  label: string;
  options: TabOption<V>[];
  value: V;
  onChange: (value: V) => void;
  disabled?: boolean;
  className?: string;
}) {
  return <div className={`tabs${className ? ` ${className}` : ""}`} role="group" aria-label={label}>
    {options.map((option) => <button key={option.value} type="button" aria-pressed={value === option.value} disabled={disabled} onClick={() => onChange(option.value)}>
      {option.label}{option.count !== undefined && <span className="tab-count">{option.count}</span>}
    </button>)}
  </div>;
}

// The name in a table row that opens the row's page.
export function RowLink({ className = "", children, ...rest }: ButtonHTMLAttributes<HTMLButtonElement>) {
  return <button type="button" className={`row-link${className ? ` ${className}` : ""}`} {...rest}>{children}</button>;
}

// A scrollable, bordered data table. Children are the thead and tbody.
export function Table({ label, className = "", children }: { label?: string; className?: string; children: ReactNode }) {
  return <div className="fleet-table-wrap"><table className={`fleet-table${className ? ` ${className}` : ""}`} aria-label={label}>{children}</table></div>;
}

// A labelled checkbox. Other input props pass through to the input.
export function Checkbox({ children, ...input }: Omit<InputHTMLAttributes<HTMLInputElement>, "type"> & { children: ReactNode }) {
  return <label className="checkbox"><input type="checkbox" {...input} /> {children}</label>;
}

// An error the user must see. Renders nothing when there is no message.
// `banner` is for page-level failures shown above everything else.
export function ErrorText({ children, small = false, banner = false }: { children?: ReactNode; small?: boolean; banner?: boolean }) {
  if (!children) return null;
  return <p className={`error${small ? " small" : ""}${banner ? " banner" : ""}`} role="alert">{children}</p>;
}

// An inline confirmation for an action that cannot be undone or that a
// revision guards. `stale` is shown when the target changed since it opened.
export function Confirmation({ label, children, stale, error, status, actions, as: Tag = "div" }: {
  label: string;
  children: ReactNode;
  stale?: ReactNode;
  error?: string;
  status?: ReactNode;
  actions: ReactNode;
  as?: "div" | "section";
}) {
  return <Tag className="team-confirmation" role={Tag === "div" ? "group" : undefined} aria-label={label}>
    {typeof children === "string" ? <p>{children}</p> : children}
    {stale ? <ErrorText>{stale}</ErrorText> : null}
    <ErrorText>{error}</ErrorText>
    {status ? <p className="small muted" role="status">{status}</p> : null}
    <div className="heading-actions">{actions}</div>
  </Tag>;
}

// A modal dialog. Escape and the close button both call onClose, so the caller
// decides whether closing is allowed (for example while a request is running).
export function Dialog({ children, onClose, labelledBy = "modal-title" }: { children: ReactNode; onClose: () => void; labelledBy?: string }) {
  const ref = useRef<HTMLDialogElement>(null);
  useEffect(() => {
    const dialog = ref.current!;
    dialog.showModal();
    return () => dialog.close();
  }, []);
  return <dialog ref={ref} className="modal" aria-labelledby={labelledBy} onCancel={(event) => { event.preventDefault(); onClose(); }}>
    <Button variant="ghost" className="close" aria-label="Close dialog" onClick={onClose}><X aria-hidden="true" className="icon" /></Button>
    {children}
  </dialog>;
}
