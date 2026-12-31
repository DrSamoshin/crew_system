import { ChevronRight } from "lucide-react";
import type { KeyboardEvent, ReactNode } from "react";

import { Icon } from "../Icon";
import { useT } from "../../lib/language";
import { useListBlock } from "../../lib/window-height";

// Table (docs/web/design.md, Components): Header, Row. A row opens its card; a chevron on the right
// says so. Money and statuses are right-aligned. On a phone a list shows as cards with the same
// fields (Patterns, Lists) — that is the screen's choice of layout, not the table's.
export type Column = { label: string; align?: "left" | "right" };

// A collapsed border does not move with a sticky cell, so the pinned head draws its own line.
const pinnedHead =
  "sticky top-0 z-10 bg-bg-subtle shadow-[inset_0_-1px_0_var(--color-border-default)]";
const plainHead = "border-b border-border-default";
// The row of totals stays in view at the bottom of the block; its line is drawn over the row above it.
const pinnedTotal =
  "*:sticky *:bottom-0 *:z-10 *:bg-bg-subtle *:shadow-[0_-1px_0_var(--color-border-default)]";
const plainTotal = "border-t border-border-default bg-bg-subtle";

export function Table({
  columns,
  opensRows = false,
  scrolls = false,
  onBlock,
  total,
  children,
}: {
  columns: readonly Column[];
  // The rows open cards: the header keeps a column for their chevrons.
  opensRows?: boolean;
  // On a desktop the rows scroll inside the table under its head, down to the bottom of the window.
  scrolls?: boolean;
  // With `scrolls`: given the block, for the place in the list (useListBlock, useListPlace).
  onBlock?: (block: HTMLElement | null) => void;
  // The cells of the row of totals under the rows.
  total?: ReactNode;
  children: ReactNode;
}) {
  const t = useT();
  const block = useListBlock(scrolls, onBlock);
  const head = scrolls ? pinnedHead : plainHead;
  return (
    <div
      {...block}
      className={`overflow-x-auto rounded-card border border-border-default ${scrolls ? "scroll-pt-10 overflow-y-auto" : ""} ${scrolls && total !== undefined ? "scroll-pb-13" : ""}`}
    >
      <table className="w-full border-collapse text-small text-text-primary">
        <thead className="bg-bg-subtle">
          <tr>
            {columns.map((column, index) => (
              <th
                key={index}
                scope="col"
                className={`h-10 ${head} px-4 text-caption font-semibold text-text-muted ${
                  column.align === "right" ? "text-right" : "text-left"
                }`}
              >
                {column.label}
              </th>
            ))}
            {opensRows && (
              <th scope="col" className={`w-10 ${head}`}>
                <span className="sr-only">{t.common.open}</span>
              </th>
            )}
          </tr>
        </thead>
        <tbody>{children}</tbody>
        {total !== undefined && (
          <tfoot>
            <tr className={`h-13 ${scrolls ? pinnedTotal : plainTotal}`}>
              {total}
            </tr>
          </tfoot>
        )}
      </table>
    </div>
  );
}

export function TableRow({
  onOpen,
  children,
}: {
  onOpen?: () => void;
  children: ReactNode;
}) {
  if (onOpen === undefined) {
    return (
      <tr className="h-13 border-b border-border-default last:border-b-0">
        {children}
      </tr>
    );
  }
  const onKeyDown = (event: KeyboardEvent) => {
    if (event.key === "Enter" || event.key === " ") {
      event.preventDefault();
      onOpen();
    }
  };
  return (
    <tr
      tabIndex={0}
      onClick={onOpen}
      onKeyDown={onKeyDown}
      className="h-13 cursor-pointer border-b border-border-default last:border-b-0 hover:bg-bg-subtle focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-accent-default"
    >
      {children}
      <td className="w-10 pr-4 text-right text-text-muted">
        <Icon icon={ChevronRight} />
      </td>
    </tr>
  );
}

export function TableCell({
  align = "left",
  children,
}: {
  align?: "left" | "right";
  children: ReactNode;
}) {
  return (
    <td
      className={`px-4 py-2 ${align === "right" ? "text-right tabular-nums" : "text-left"}`}
    >
      {children}
    </td>
  );
}

/** A row's name with its secondary line under it. */
export function RowTitle({
  title,
  secondary,
}: {
  title: ReactNode;
  secondary?: ReactNode;
}) {
  return (
    <div className="flex flex-col">
      <span className="text-body-strong text-text-primary">{title}</span>
      {secondary !== undefined && (
        <span className="text-caption text-text-muted">{secondary}</span>
      )}
    </div>
  );
}
