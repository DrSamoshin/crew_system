import type { ReactNode } from "react";

// Empty state (docs/web/design.md, Components and Patterns): a dashed panel with a title, one line
// of help and the action that fills it.
export function EmptyState({
  title,
  help,
  action,
}: {
  title: ReactNode;
  help: ReactNode;
  action?: ReactNode;
}) {
  return (
    <div className="flex flex-col items-center gap-1 rounded-card border border-dashed border-border-control bg-bg-subtle px-6 py-12 text-center">
      <p className="text-h3 text-text-primary">{title}</p>
      <p className="text-small text-text-secondary">{help}</p>
      {action !== undefined && <div className="mt-4">{action}</div>}
    </div>
  );
}
