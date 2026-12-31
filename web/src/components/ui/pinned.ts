/**
 * The search and the filters of a list (docs/web/design.md, Patterns): on a phone they stick to the top of
 * the window and the cards scroll under them; the padding covers the cards around them and the margin takes
 * its room back. On a desktop nothing changes: the list scrolls inside its own block.
 */
export const pinnedFilters =
  "max-md:sticky max-md:top-0 max-md:z-10 max-md:-mx-5 max-md:-my-2 max-md:bg-bg-canvas max-md:px-5 max-md:py-2";

/**
 * The cells of the head of a list that scrolls inside its block. A collapsed border does not move with a
 * sticky cell, so the pinned head draws its own line.
 */
export const pinnedHead =
  "sticky top-0 z-10 bg-bg-subtle shadow-[inset_0_-1px_0_var(--color-border-default)]";

/** The row of totals stays in view at the bottom of the block; its line is drawn over the row above it. */
export const pinnedTotal =
  "*:sticky *:bottom-0 *:z-10 *:bg-bg-subtle *:shadow-[0_-1px_0_var(--color-border-default)]";
