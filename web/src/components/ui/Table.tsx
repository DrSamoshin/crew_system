import { ChevronRight } from "lucide-react";
import { type KeyboardEvent, type ReactNode, useEffect } from "react";

import { Icon } from "../Icon";
import { useT } from "../../lib/language";
import { useWindowHeight } from "../../lib/window-height";

// Table (docs/web/design.md, Components): Header, Row. A row opens its card; a chevron on the right
// says so. Money and statuses are right-aligned. On a phone a list shows as cards with the same
// fields (Patterns, Lists) — that is the screen's choice of layout, not the table's.
export type Column = { label: string; align?: "left" | "right" };

// A long list scrolls inside its block (docs/web/design.md, Patterns): the block reaches the bottom
// of the window and is never lower than this, a few rows; in a lower window the page scrolls too.
const lowest = 320;
// A collapsed border does not move with a sticky cell, so the pinned head draws its own line.
const pinnedHead =
  "sticky top-0 z-10 bg-bg-subtle shadow-[inset_0_-1px_0_var(--color-border-default)]";
const plainHead = "border-b border-border-default";

export function Table({
  columns,
  opensRows = false,
  scrolls = false,
  onBlock,
  children,
}: {
  columns: readonly Column[];
  // The rows open cards: the header keeps a column for their chevrons.
  opensRows?: boolean;
  // The rows scroll inside the table under its head, down to the bottom of the window.
  scrolls?: boolean;
  // With `scrolls`: given the block once it has its height, and null when it goes, so that the list
  // keeps the place in it (useListPlace). A stable function, as a state's setter.
  onBlock?: (block: HTMLElement | null) => void;
  children: ReactNode;
}) {
  const t = useT();
  const { element, setElement, height } = useWindowHeight(scrolls);
  const sized = height !== undefined;
  useEffect(() => {
    if (!sized || onBlock === undefined) {
      return;
    }
    onBlock(element);
    return () => onBlock(null);
  }, [sized, element, onBlock]);
  const head = scrolls ? pinnedHead : plainHead;
  return (
    <div
      ref={setElement}
      style={
        height === undefined
          ? undefined
          : { maxHeight: Math.max(lowest, height) }
      }
      className={`overflow-x-auto rounded-card border border-border-default ${scrolls ? "scroll-pt-10 overflow-y-auto" : ""}`}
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
