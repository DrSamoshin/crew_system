import type { ReactNode } from "react";

// Card (docs/web/design.md, Components): groups a part of a page — Details, Opening hours.
export function Card({
  title,
  action,
  children,
}: {
  title?: ReactNode;
  // A control on the right of the title, such as Edit.
  action?: ReactNode;
  children: ReactNode;
}) {
  return (
    <section className="flex flex-col gap-4 rounded-card border border-border-default bg-bg-canvas p-5">
      {(title !== undefined || action !== undefined) && (
        <header className="flex items-center justify-between gap-4">
          {title !== undefined && (
            <h3 className="text-h3 text-text-primary">{title}</h3>
          )}
          {action}
        </header>
      )}
      {children}
    </section>
  );
}
