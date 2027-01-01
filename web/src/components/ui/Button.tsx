import type { ButtonHTMLAttributes } from "react";

// Button (docs/web/design.md, Components): Primary, Secondary, Danger, Danger outline, Disabled.
// One primary button per view; destructive actions are red. Controls are 36–44 high: `large` is
// the phone's main action pinned to the bottom, and the buttons of a new order on a desktop too.
export type ButtonVariant =
  "primary" | "secondary" | "danger" | "danger-outline";

const VARIANTS: Record<ButtonVariant, string> = {
  primary:
    "bg-accent-default text-bg-canvas border-accent-default disabled:bg-accent-disabled disabled:border-accent-disabled",
  secondary:
    "bg-bg-canvas text-text-primary border-border-control disabled:text-text-muted disabled:bg-bg-subtle",
  danger:
    "bg-status-danger-strong text-bg-canvas border-status-danger-strong disabled:bg-status-danger-outline disabled:border-status-danger-outline",
  "danger-outline":
    "bg-bg-canvas text-status-missed-text border-status-danger-outline disabled:text-status-danger-outline disabled:border-status-danger-border",
};

export function Button({
  variant = "secondary",
  large = false,
  className = "",
  type = "button",
  ...props
}: ButtonHTMLAttributes<HTMLButtonElement> & {
  variant?: ButtonVariant;
  large?: boolean;
}) {
  return (
    <button
      type={type}
      className={`inline-flex items-center justify-center gap-2 rounded-control border px-4 text-body-strong focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent-default disabled:cursor-not-allowed ${
        large ? "h-11" : "h-9"
      } ${VARIANTS[variant]} ${className}`}
      {...props}
    />
  );
}
