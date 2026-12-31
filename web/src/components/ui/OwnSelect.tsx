import { Check, ChevronDown, Lock } from "lucide-react";
import {
  type KeyboardEvent,
  useEffect,
  useId,
  useLayoutEffect,
  useRef,
  useState,
} from "react";

import { Icon } from "../Icon";
import { useT } from "../../lib/language";

// Select with a list of its own (docs/web/design.md#choosing-from-a-list): one component for every
// drop-down list, in place of the browser's list of Select.tsx. Screens move to it behind
// select_own_list (story #1252). The field has the states of Input; the list stands under it, as wide
// as it, up to eight rows. The focus stays on the field while the list is open, and the row the
// keyboard or the pointer is on is told by aria-activedescendant.

export type SelectOption = {
  value: string;
  label: string;
  /** A second line in text/muted: more about the choice, such as the category of a product. */
  detail?: string;
};

// The sizes of the list, in px. Every row of one list has the same height, so eight rows are a height.
const MAX_ROWS = 8;
const ROW = { one: 36, two: 52 } as const;
const ROW_GAP = 2;
const PADDING = 4;
const BORDER = 1;
/** Between the field and the list. */
const OFFSET = 4;
/** Between the list and the edge of the window. */
const EDGE = 8;

/** Where the list stands in the window: under the field, or above it when there is no room below. */
export function placeList(
  field: { top: number; bottom: number },
  windowHeight: number,
  rows: number,
  rowHeight: number,
): { top: number; height: number } {
  const shown = Math.min(rows, MAX_ROWS);
  const full =
    shown * rowHeight + (shown - 1) * ROW_GAP + 2 * (PADDING + BORDER);
  const below = Math.max(windowHeight - field.bottom - OFFSET - EDGE, 0);
  const above = Math.max(field.top - OFFSET - EDGE, 0);
  if (full <= below || below >= above) {
    return { top: field.bottom + OFFSET, height: Math.min(full, below) };
  }
  const height = Math.min(full, above);
  return { top: field.top - OFFSET - height, height };
}

export function OwnSelect({
  label,
  hint,
  error,
  locked = false,
  disabled = false,
  placeholder,
  empty,
  options,
  value,
  onChange,
  compact = false,
  className = "",
  id,
  "aria-label": ariaLabel,
  "aria-describedby": ariaDescribedBy,
}: {
  label?: string;
  /** A line under the field; for a locked field, why it cannot be changed. */
  hint?: string;
  /** What is wrong with the value; the field turns red. */
  error?: string;
  locked?: boolean;
  disabled?: boolean;
  /** Asks to choose, muted, while nothing is chosen; not a choice of the list. */
  placeholder?: string;
  /** The empty choice, "All categories" or "Not chosen": the first row, with the value "". */
  empty?: string;
  options: readonly SelectOption[];
  value: string;
  onChange: (value: string) => void;
  /** The height of a filter bar (36 px) instead of a form's (40 px). */
  compact?: boolean;
  className?: string;
  id?: string;
  /** The field's name where no label is shown. */
  "aria-label"?: string;
  "aria-describedby"?: string;
}) {
  const t = useT();
  const ownId = useId();
  const fieldId = id ?? ownId;
  const labelId = `${fieldId}-label`;
  const listId = `${fieldId}-list`;
  const noteId = `${fieldId}-note`;
  const rowId = (index: number) => `${listId}-${index}`;

  const field = useRef<HTMLButtonElement>(null);
  const list = useRef<HTMLDivElement>(null);
  // The pointer moved onto the active row: it is in view already, and the list must not jump under it.
  const byPointer = useRef(false);
  const [opened, setOpened] = useState(false);
  const [moved, setMoved] = useState(0);

  const rows: readonly SelectOption[] =
    empty === undefined ? options : [{ value: "", label: empty }, ...options];
  const count = rows.length;
  const rowHeight = rows.some((row) => row.detail !== undefined)
    ? ROW.two
    : ROW.one;
  const chosenIndex = rows.findIndex((row) => row.value === value);
  const chosen = rows[chosenIndex];
  const open = opened && !locked && !disabled && count > 0;
  if (opened && !open) {
    // Locked, disabled or emptied while open: it does not come back by itself afterwards.
    setOpened(false);
  }
  // The rows may change while the list is open.
  const active = Math.min(moved, count - 1);

  const show = () => {
    if (locked || disabled || count === 0) {
      return;
    }
    byPointer.current = false;
    setMoved(Math.max(chosenIndex, 0));
    setOpened(true);
    // Safari does not focus a button on a press.
    field.current?.focus();
  };
  const close = () => setOpened(false);
  const choose = (row: SelectOption | undefined) => {
    close();
    if (row !== undefined && row.value !== value) {
      onChange(row.value);
    }
  };

  // The list is a popover, in the top layer of the page: a dialog that scrolls does not cut it, and it
  // stays inside the dialog for a screen reader.
  useLayoutEffect(() => {
    const panel = list.current;
    if (!open || panel === null) {
      return;
    }
    if (typeof panel.showPopover === "function") {
      panel.popover = "manual";
      // Shown already when only the number of rows changed; showing it twice throws.
      if (!panel.matches(":popover-open")) {
        panel.showPopover();
      }
    }
    const place = () => {
      const box = field.current?.getBoundingClientRect();
      if (box === undefined) {
        return;
      }
      const { top, height } = placeList(
        box,
        window.innerHeight,
        count,
        rowHeight,
      );
      panel.style.top = `${top}px`;
      panel.style.left = `${box.left}px`;
      panel.style.width = `${box.width}px`;
      panel.style.height = `${height}px`;
    };
    const onScroll = (event: Event) => {
      if (event.target !== panel) {
        place();
      }
    };
    place();
    window.addEventListener("resize", place);
    // Captured: the scroll of a dialog or a block does not bubble.
    window.addEventListener("scroll", onScroll, true);
    return () => {
      window.removeEventListener("resize", place);
      window.removeEventListener("scroll", onScroll, true);
    };
  }, [open, count, rowHeight]);

  // The active row is in view; the page around the list does not scroll for it.
  useLayoutEffect(() => {
    const panel = list.current;
    if (!open || panel === null || byPointer.current) {
      return;
    }
    const top = active * (rowHeight + ROW_GAP);
    const bottom = top + rowHeight + 2 * PADDING;
    if (top < panel.scrollTop) {
      panel.scrollTop = top;
    } else if (bottom > panel.scrollTop + panel.clientHeight) {
      panel.scrollTop = bottom - panel.clientHeight;
    }
  }, [open, active, rowHeight]);

  useEffect(() => {
    if (!open) {
      return;
    }
    const onPress = (event: PointerEvent) => {
      const target = event.target as Node | null;
      if (!field.current?.contains(target) && !list.current?.contains(target)) {
        setOpened(false);
      }
    };
    document.addEventListener("pointerdown", onPress);
    return () => document.removeEventListener("pointerdown", onPress);
  }, [open]);

  const move = (to: number) => {
    byPointer.current = false;
    setMoved(Math.min(Math.max(to, 0), count - 1));
  };

  const onKeyDown = (event: KeyboardEvent) => {
    if (!open) {
      if (event.key === "ArrowDown") {
        event.preventDefault();
        show();
      }
      return;
    }
    switch (event.key) {
      case "ArrowDown":
        event.preventDefault();
        move(active + 1);
        break;
      case "ArrowUp":
        event.preventDefault();
        move(active - 1);
        break;
      case "Enter":
        // Prevented, or the browser presses the field and opens the list again.
        event.preventDefault();
        choose(rows[active]);
        break;
      case "Escape":
        // Closes the list only: a dialog listens to Escape on the document.
        event.preventDefault();
        event.stopPropagation();
        close();
        break;
    }
  };

  const note = error ?? hint;
  const border = error
    ? "border-status-danger-outline focus:border-status-danger-strong"
    : "border-border-control focus:border-accent-default";
  const describedBy =
    [ariaDescribedBy, note ? noteId : undefined]
      .filter((x) => x !== undefined)
      .join(" ") || undefined;
  const named =
    ariaLabel !== undefined
      ? { "aria-label": ariaLabel }
      : label !== undefined
        ? { "aria-labelledby": labelId }
        : {};

  return (
    <div className={`flex flex-col gap-1 ${className}`}>
      {label !== undefined && (
        <label
          id={labelId}
          htmlFor={fieldId}
          // A press on the name goes to the field, as in Input, and does not open the list.
          onClick={(event) => {
            event.preventDefault();
            field.current?.focus();
          }}
          className="text-body-strong text-text-primary"
        >
          {label}
        </label>
      )}
      <div className="relative">
        <button
          ref={field}
          type="button"
          id={fieldId}
          role="combobox"
          {...named}
          aria-haspopup="listbox"
          aria-expanded={open}
          aria-controls={open ? listId : undefined}
          aria-activedescendant={open ? rowId(active) : undefined}
          aria-readonly={locked ? true : undefined}
          aria-invalid={error ? true : undefined}
          aria-describedby={describedBy}
          disabled={disabled}
          onClick={() => (open ? close() : show())}
          onKeyDown={onKeyDown}
          onBlur={close}
          className={`${compact ? "h-9" : "h-10"} w-full truncate rounded-control border pr-9 pl-3 text-left text-body focus:ring-2 focus:ring-accent-border focus:outline-none ${
            locked
              ? "cursor-not-allowed border-border-control bg-bg-subtle text-text-muted"
              : `bg-bg-canvas ${border} ${chosen === undefined ? "text-text-muted" : "text-text-primary"}`
          }`}
        >
          {chosen?.label ?? placeholder}
        </button>
        <span className="pointer-events-none absolute top-1/2 right-3 -translate-y-1/2 text-text-muted">
          {locked ? (
            <Icon icon={Lock} label={t.common.locked} />
          ) : (
            <Icon icon={ChevronDown} />
          )}
        </span>
        {open && (
          <div
            ref={list}
            id={listId}
            role="listbox"
            {...named}
            // The focus stays on the field, or its blur would close the list before the choice.
            onMouseDown={(event) => event.preventDefault()}
            style={{ padding: PADDING, borderWidth: BORDER }}
            className="fixed inset-auto z-60 m-0 overflow-y-auto overscroll-contain rounded-control border-border-default bg-bg-canvas shadow-lg"
          >
            {rows.map((row, index) => (
              <div
                key={row.value}
                id={rowId(index)}
                role="option"
                aria-selected={index === chosenIndex}
                onPointerMove={() => {
                  byPointer.current = true;
                  setMoved(index);
                }}
                onClick={() => choose(row)}
                style={{
                  height: rowHeight,
                  marginTop: index === 0 ? 0 : ROW_GAP,
                }}
                className={`flex cursor-pointer items-center gap-2 rounded-control px-3 ${index === active ? "bg-accent-subtle" : ""}`}
              >
                <div className="min-w-0 flex-1">
                  <div className="truncate text-body text-text-primary">
                    {row.label}
                  </div>
                  {row.detail !== undefined && (
                    <div className="truncate text-caption text-text-muted">
                      {row.detail}
                    </div>
                  )}
                </div>
                {index === chosenIndex && (
                  <span className="shrink-0 text-accent-default">
                    <Icon icon={Check} />
                  </span>
                )}
              </div>
            ))}
          </div>
        )}
      </div>
      {note && (
        <p
          id={noteId}
          className={`text-caption ${error ? "text-status-missed-text" : "text-text-muted"}`}
        >
          {note}
        </p>
      )}
    </div>
  );
}
