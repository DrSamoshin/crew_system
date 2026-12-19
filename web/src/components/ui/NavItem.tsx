import type { LucideIcon } from "lucide-react";
import { NavLink } from "react-router";

import { Icon } from "../Icon";

// Nav item (docs/web/design.md, Components): Default, Active — the side menu and the phone menu.
export function NavItem({
  to,
  label,
  icon,
  end = false,
  onClick,
}: {
  to: string;
  label: string;
  icon?: LucideIcon;
  end?: boolean;
  onClick?: () => void;
}) {
  return (
    <NavLink
      to={to}
      end={end}
      onClick={onClick}
      className={({ isActive }) =>
        `flex h-9 items-center gap-2 rounded-control px-3 text-body ${
          isActive
            ? "bg-accent-subtle font-semibold text-accent-text"
            : "text-text-secondary hover:bg-bg-muted"
        }`
      }
    >
      {icon && <Icon icon={icon} place="bar" />}
      {label}
    </NavLink>
  );
}
