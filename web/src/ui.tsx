import { Fragment, type AnchorHTMLAttributes, type ButtonHTMLAttributes, type ReactNode } from "react";
import { ChevronRight, Crosshair, type LucideIcon } from "lucide-react";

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
