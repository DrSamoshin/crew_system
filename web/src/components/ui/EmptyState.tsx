import type { ReactNode } from "react";

// Empty state (docs/web/design.md, Components and Patterns): a dashed panel with a title, one line
// of help and the action that fills it; a title alone where nothing is put away.
export function EmptyState({
  icon,
  title,
  help,
  action,
}: {
  // An icon over the title, on an accent circle.
  icon?: ReactNode;
  title: ReactNode;
  help?: ReactNode;
  action?: ReactNode;
}) {
  return (
    <div className="flex flex-col items-center gap-1 rounded-card border border-dashed border-border-control bg-bg-subtle px-6 py-12 text-center">
      {icon !== undefined && (
        <span className="mb-4 inline-flex h-14 w-14 items-center justify-center rounded-full bg-accent-subtle text-accent-text">
          {icon}
        </span>
      )}
      <p className="text-h3 text-text-primary">{title}</p>
      {help !== undefined && (
        <p className="text-small text-text-secondary">{help}</p>
      )}
      {action !== undefined && <div className="mt-4">{action}</div>}
    </div>
  );
}
