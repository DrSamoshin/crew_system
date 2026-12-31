import type { ReactNode } from "react";

/**
 * The page's main action on a phone, pinned to the bottom (docs/web/design.md, Patterns). The page keeps
 * room for it under its last card: `max-md:pb-20`.
 */
export function PinnedAction({ children }: { children: ReactNode }) {
  return (
    <div className="fixed inset-x-0 bottom-0 z-20 border-t border-border-default bg-bg-canvas px-5 py-4 md:hidden">
      {children}
    </div>
  );
}
