import type { ReactNode } from "react";

// Badge (docs/web/design.md, Components): Positive, Info, Neutral, Warning, Danger. Statuses sit
// right-aligned in a table row. In the colours of an event: for which point an order is, on its card in Sales.
export type BadgeTone =
  "positive" | "info" | "neutral" | "warning" | "danger" | "event";

const TONES: Record<BadgeTone, string> = {
  positive: "bg-status-positive-bg text-status-positive-text",
  info: "bg-accent-subtle text-accent-text",
  neutral: "bg-bg-muted text-text-secondary",
  warning: "bg-status-absence-bg text-status-absence-text",
  danger: "bg-status-missed-bg text-status-missed-text",
  event: "bg-status-event-bg text-status-event-text",
};

export function Badge({
  tone = "neutral",
  children,
}: {
  tone?: BadgeTone;
  children: ReactNode;
}) {
  return (
    <span
      className={`inline-flex items-center rounded-full px-2 py-0.5 text-micro whitespace-nowrap ${TONES[tone]}`}
    >
      {children}
    </span>
  );
}
