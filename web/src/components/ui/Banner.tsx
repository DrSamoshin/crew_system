import type { ReactNode } from "react";

// Banner (docs/web/design.md, Components): Info, Warning, Error, Success — above content or inside
// a dialog. A refusal is an error banner that names what is in the way and how to clear it.
export type BannerTone = "info" | "warning" | "error" | "success";

const TONES: Record<BannerTone, string> = {
  info: "bg-accent-subtle border-accent-border text-accent-text",
  warning:
    "bg-status-warning-surface border-status-warning-border text-status-absence-text",
  error:
    "bg-status-danger-surface border-status-danger-border text-status-missed-text",
  success:
    "bg-status-positive-surface border-status-positive-border text-status-positive-text",
};

export function Banner({
  tone = "info",
  title,
  children,
}: {
  tone?: BannerTone;
  title?: ReactNode;
  children?: ReactNode;
}) {
  return (
    <div
      role={tone === "error" ? "alert" : "status"}
      className={`flex flex-col gap-1 rounded-small-card border px-4 py-3 text-small ${TONES[tone]}`}
    >
      {title !== undefined && <p className="text-body-strong">{title}</p>}
      {children}
    </div>
  );
}
