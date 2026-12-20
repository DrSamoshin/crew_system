import type { ReactNode } from "react";

import { useT } from "../../lib/language";
import { Button } from "./Button";

// Loading and errors (docs/web/design.md, Patterns): skeleton rows in the shape of the content,
// never a spinner over a whole page; an error is a red panel with what failed and Try again.

/** Skeleton rows in the shape of a list: a name, its secondary line and a status on the right. */
export function SkeletonRows({ rows = 5 }: { rows?: number }) {
  const t = useT();
  return (
    <div
      role="status"
      aria-busy="true"
      aria-label={t.common.loading}
      className="flex flex-col gap-5 rounded-card border border-border-default bg-bg-canvas px-5 py-5"
    >
      {Array.from({ length: rows }, (_, row) => (
        <div
          key={row}
          data-testid="skeleton-row"
          className="flex items-center justify-between"
        >
          <div className="flex flex-col gap-2">
            <span className="block h-3 w-56 max-w-full animate-pulse rounded-full bg-bg-muted" />
            <span className="block h-2 w-36 animate-pulse rounded-full bg-bg-muted" />
          </div>
          <span className="block h-5 w-20 animate-pulse rounded-full bg-bg-muted" />
        </div>
      ))}
    </div>
  );
}

/** What failed, the mock-up's help line, and Try again. */
export function ErrorPanel({
  title,
  help,
  onRetry,
}: {
  // What failed: "Points could not be loaded".
  title: ReactNode;
  // The mock-up's help line unless given.
  help?: ReactNode;
  onRetry: () => void;
}) {
  const t = useT();
  return (
    <div
      role="alert"
      className="flex flex-col items-start gap-1 rounded-large-card border border-status-danger-border bg-status-danger-surface p-4"
    >
      <p className="text-h3 text-status-missed-text">{title}</p>
      <p className="text-small text-status-missed-text">
        {help ?? t.common.loadHelp}
      </p>
      <Button variant="danger-outline" className="mt-4 w-28" onClick={onRetry}>
        {t.common.tryAgain}
      </Button>
    </div>
  );
}
