import type { ReactNode } from "react";

import { SharedBlocks, useSharedBlocks } from "../../lib/window-height";

/**
 * A page of several blocks (docs/web/design.md, Patterns): on a desktop the lists in it that scroll
 * (Table's `scrolls`, useListBlock) share the height of the window that is left in equal parts, and what a
 * short one leaves goes to the others. When they do not fit so, the page scrolls too.
 */
export function BlocksPage({
  className,
  children,
}: {
  className?: string | undefined;
  children: ReactNode;
}) {
  const { setPage, blocks } = useSharedBlocks();
  return (
    <SharedBlocks value={blocks}>
      <section ref={setPage} className={className}>
        {children}
      </section>
    </SharedBlocks>
  );
}
