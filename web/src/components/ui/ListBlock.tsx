import type { ReactNode } from "react";

import { useListBlock } from "../../lib/window-height";

/**
 * A list of rows that is not a table, under a head of its own such as a card's title: on a desktop it
 * scrolls inside itself, as Table does with `scrolls` (docs/web/design.md, Patterns).
 */
export function ListBlock({
  className = "",
  children,
}: {
  className?: string;
  children: ReactNode;
}) {
  return (
    <ul {...useListBlock(true)} className={`md:overflow-y-auto ${className}`}>
      {children}
    </ul>
  );
}
