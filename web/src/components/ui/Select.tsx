import { Check, ChevronDown, Lock, X } from "lucide-react";
import {
  type KeyboardEvent,
  type MouseEvent,
  useCallback,
  useEffect,
  useId,
  useLayoutEffect,
  useRef,
  useState,
} from "react";

import { Icon } from "../Icon";
import { fill, useT } from "../../lib/language";
import { useIsPhone } from "../../lib/phone";
import { Input } from "./Input";
import { SelectSheet, showOnTop } from "./SelectSheet";

// Select with a list of its own (docs/web/design.md#choosing-from-a-list): one component for every
// drop-down list of the application; the browser's own list is used nowhere. The field has the states of
// Input; the list stands under it, as wide as it, up to eight rows. The focus stays on the field while the
// list is open, and the row the keyboard or the pointer is on is told by aria-activedescendant.
//
// With `search` the field is typed in and narrows the list; what is typed is never a value. On a phone the
// field is a button in both cases, and the list is in a bottom sheet with the search at its top.
//
// The fields of a product (docs/web/catalogue.md#a-similar-card) are the one exception to "typed text is no
// value": with `onAdd` the last row adds what is typed when no choice has the name. With `several` what is
// chosen stands in the field as chips, and the list stays open for the next choice. In a filter bar they stand
// there as text instead, with `summary`: "Coffee beans, Drip bags", or "3 categories" when they do not fit
// (docs/web/catalogue.md#filters-by-fields).

export type SelectOption = {
  value: string;
  label: string;
  /** A second line in text/muted: more about the choice, such as the category of a product. */
  detail?: string;
};

/** The choices of what has an id and a name: points, employees, products, categories. */
export function named(
  rows: readonly { id: string; name: string }[],
): SelectOption[] {
  return rows.map((row) => ({ value: row.id, label: row.name }));
}

// The sizes of the list, in px. Every row of one list has the same height, so eight rows are a height.
const MAX_ROWS = 8;
const ROW = { one: 36, two: 52 } as const;
const ROW_GAP = 2;
// On a phone the rows are cards.
const CARD = { one: 44, two: 56 } as const;
const CARD_GAP = 8;
const PADDING = 4;
const BORDER = 1;
/** Between the field and the list. */
const OFFSET = 4;
/** Between the list and the edge of the window. */
const EDGE = 8;

/** The value of the row that adds what is typed; never the value of a choice. */
const ADD = "\u0000add";
/** How long a name typed to be added may be. */
const MAX_NAME = 100;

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

export function Select({
  label,
  hint,
  error,
  locked = false,
  disabled = false,
  placeholder,
  empty,
  search = false,
  options,
  value,
  onChange,
  several,
  summary,
  onAdd,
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
  /** Typing narrows the list: for what the organisation has and the long lists of the system. */
  search?: boolean;
  options: readonly SelectOption[];
  value: string;
  /** With `several`, the value pressed: one not chosen yet is added and a chosen one taken off. */
  onChange: (value: string) => void;
  /** What is chosen where there may be several; `value` is then not read. With search only. */
  several?: readonly SelectOption[];
  /**
   * With `several`: what is chosen stands in the field as text and not as chips, and as this text when the
   * names do not fit. The empty choice, ticked while nothing is chosen, answers "" to take all off.
   */
  summary?: string;
  /** With search: takes a name no choice has. The caller puts it among the options once it is chosen. */
  onAdd?: (name: string) => void;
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
  const searchId = `${fieldId}-search`;
  const noteId = `${fieldId}-note`;
  const rowId = (index: number) => `${listId}-${index}`;

  const phone = useIsPhone();
  const place = phone ? "sheet" : "list";
  // The field: an input with search on a desktop, a button otherwise.
  const field = useRef<HTMLInputElement | HTMLButtonElement | null>(null);
  const list = useRef<HTMLDivElement>(null);
  // The field with its chips, where there are any: the list stands under all of it.
  const box = useRef<HTMLDivElement>(null);
  // The pointer moved onto the active row: it is in view already, and the list must not jump under it.
  const byPointer = useRef(false);
  // Where it is open: a window that changes its layout closes it.
  const [opened, setOpened] = useState<"list" | "sheet" | null>(null);
  const [moved, setMoved] = useState(0);
  // The keyboard moved the active row: only then is it marked on a phone.
  const [keyed, setKeyed] = useState(false);
  // What is typed in the search; null while the field shows the choice.
  const [query, setQuery] = useState<string | null>(null);

  const all: readonly SelectOption[] =
    empty === undefined ? options : [{ value: "", label: empty }, ...options];
  const text = (query ?? "").trim().toLowerCase();
  // The empty choice is not among what is searched.
  const found =
    text === ""
      ? all
      : options.filter((row) => row.label.toLowerCase().includes(text));
  const adds =
    onAdd !== undefined &&
    text !== "" &&
    !options.some((row) => row.label.trim().toLowerCase() === text);
  const rows: readonly SelectOption[] = adds
    ? [
        ...found,
        {
          value: ADD,
          label: fill(t.common.addTyped, { name: (query ?? "").trim() }),
        },
      ]
    : found;
  const count = rows.length;
  // One height for the whole list, whatever is typed.
  const size = phone ? CARD : ROW;
  const rowHeight = all.some((row) => row.detail !== undefined)
    ? size.two
    : size.one;
  const rowGap = phone ? CARD_GAP : ROW_GAP;
  const chips = several?.length;
  const isChosen = (row: SelectOption) =>
    several === undefined
      ? row.value === value
      : row.value === ""
        ? several.length === 0
        : several.some((one) => one.value === row.value);
  const chosen = several === undefined ? all.find(isChosen) : undefined;
  const chosenIndex = Math.max(all.findIndex(isChosen), 0);
  // Several choices as text: their names, measured in the room the field has for them.
  const names =
    several !== undefined && summary !== undefined && several.length > 0
      ? several.map((one) => one.label).join(", ")
      : undefined;
  const [cut, setCut] = useState(false);
  const measure = useCallback((element: HTMLSpanElement | null) => {
    if (element === null) {
      return undefined;
    }
    const check = () => setCut(element.scrollWidth > element.clientWidth);
    check();
    if (typeof ResizeObserver === "undefined") {
      return undefined;
    }
    const observer = new ResizeObserver(check);
    observer.observe(element);
    return () => observer.disconnect();
  }, []);
  /** What the field shows while nothing is typed. */
  const told =
    several === undefined || summary === undefined
      ? chosen?.label
      : names === undefined
        ? empty
        : cut && (several?.length ?? 0) > 1
          ? summary
          : names;
  const canOpen = !locked && !disabled;
  // A list without a single choice opens only to say that the text typed finds nothing, or to add the first.
  const openable = all.length > 0 || onAdd !== undefined;
  const open = opened === place && canOpen && (openable || text !== "");
  if (opened !== null && !open) {
    // Locked, disabled or emptied while open: it does not come back by itself afterwards.
    setOpened(null);
    setQuery(null);
  }
  // The rows may change while the list is open; -1 when there are none.
  const active = Math.min(moved, count - 1);
  // The row Enter takes. On a phone there is one only once the arrows have moved.
  const marked = phone && !keyed ? -1 : active;

  const show = () => {
    if (!canOpen || !openable) {
      return;
    }
    byPointer.current = false;
    setKeyed(false);
    setMoved(chosenIndex);
    setOpened(place);
    // Safari does not focus a button on a press.
    field.current?.focus();
  };
  // Typed text is not a value: closing brings back what was chosen.
  const close = () => {
    setOpened(null);
    setQuery(null);
  };
  /** Closes it and, from the sheet, gives the focus back to the field. */
  const closeToField = () => {
    close();
    if (phone) {
      field.current?.focus();
    }
  };
  const choose = (row: SelectOption) => {
    if (several === undefined) {
      closeToField();
    } else if (query !== null) {
      // The list stays open, whole again, at what was pressed.
      byPointer.current = false;
      setQuery(null);
      setMoved(Math.max(all.indexOf(row), 0));
    }
    if (row.value === ADD) {
      onAdd?.((query ?? "").trim());
      return;
    }
    if (several !== undefined) {
      onChange(row.value);
      return;
    }
    if (row.value !== value) {
      onChange(row.value);
    }
  };
  const type = (typed: string) => {
    if (!canOpen) {
      return;
    }
    byPointer.current = false;
    setKeyed(false);
    setQuery(typed);
    setMoved(typed.trim() === "" ? chosenIndex : 0);
    setOpened(place);
  };

  // While the field shows the choice its text is selected, so that typing replaces it.
  useLayoutEffect(() => {
    const input = field.current;
    if (
      query === null &&
      input instanceof HTMLInputElement &&
      document.activeElement === input
    ) {
      input.select();
    }
  }, [open, query, told]);

  // The sheet takes the focus to its list and not to the search: it is a list first, and the keyboard of
  // the phone would cover it. Letters typed on the field or on the list go on in the search.
  const typing = query !== null;
  useLayoutEffect(() => {
    if (open && phone) {
      const target = typing ? document.getElementById(searchId) : list.current;
      target?.focus({ preventScroll: true });
    }
  }, [open, phone, typing, searchId]);

  // On a desktop the list is a popover under the field.
  useLayoutEffect(() => {
    const panel = list.current;
    if (!open || phone || panel === null) {
      return;
    }
    showOnTop(panel);
    const put = () => {
      const under = chips === undefined ? field.current : box.current;
      const at = under?.getBoundingClientRect();
      if (at === undefined) {
        return;
      }
      const { top, height } = placeList(
        at,
        window.innerHeight,
        // "Nothing found" takes a row.
        Math.max(count, 1),
        rowHeight,
      );
      panel.style.top = `${top}px`;
      panel.style.left = `${at.left}px`;
      panel.style.width = `${at.width}px`;
      panel.style.height = `${height}px`;
    };
    const onScroll = (event: Event) => {
      if (event.target !== panel) {
        put();
      }
    };
    put();
    window.addEventListener("resize", put);
    // Captured: the scroll of a dialog or a block does not bubble.
    window.addEventListener("scroll", onScroll, true);
    return () => {
      window.removeEventListener("resize", put);
      window.removeEventListener("scroll", onScroll, true);
    };
    // A chip more may make the field higher.
  }, [open, phone, count, rowHeight, chips]);

  // The active row is in view; the page around the list does not scroll for it.
  useLayoutEffect(() => {
    const panel = list.current;
    if (!open || panel === null || byPointer.current) {
      return;
    }
    const top = active * (rowHeight + rowGap);
    const bottom = top + rowHeight + 2 * PADDING;
    if (top < panel.scrollTop) {
      panel.scrollTop = top;
    } else if (bottom > panel.scrollTop + panel.clientHeight) {
      panel.scrollTop = bottom - panel.clientHeight;
    }
  }, [open, active, rowHeight, rowGap, query]);

  useEffect(() => {
    if (!open || phone) {
      return;
    }
    const onPress = (event: PointerEvent) => {
      const target = event.target as Node | null;
      if (!box.current?.contains(target) && !list.current?.contains(target)) {
        setOpened(null);
        setQuery(null);
      }
    };
    document.addEventListener("pointerdown", onPress);
    return () => document.removeEventListener("pointerdown", onPress);
  }, [open, phone]);

  const move = (to: number) => {
    byPointer.current = false;
    setKeyed(true);
    // On a phone the first arrow starts at a row not marked yet, unless it is the ticked one.
    const row = rows[active];
    const start = marked < 0 && !(row !== undefined && isChosen(row));
    setMoved(Math.max(Math.min(start ? active : to, count - 1), 0));
  };

  const onKeyDown = (event: KeyboardEvent) => {
    if (event.nativeEvent.isComposing) {
      // The key belongs to the input method; a dialog must not take its Escape either.
      if (open && event.key === "Escape") {
        event.stopPropagation();
      }
      return;
    }
    // On a phone the field and the list are not typed in: a letter there starts the search.
    if (
      phone &&
      search &&
      event.key.length === 1 &&
      event.key !== " " &&
      !event.ctrlKey &&
      !event.metaKey &&
      !event.altKey &&
      !(event.target instanceof HTMLInputElement)
    ) {
      event.preventDefault();
      type((query ?? "") + event.key);
      return;
    }
    if (!open) {
      // Enter presses a button by itself; in an input it would send the form.
      if (
        event.key === "ArrowDown" ||
        (event.key === "Enter" && search && !phone)
      ) {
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
        if (phone && !keyed) {
          // No row is marked, so none is chosen: Enter only puts the keyboard of the phone away.
          list.current?.focus({ preventScroll: true });
        } else if (rows[active] !== undefined) {
          choose(rows[active]);
        }
        break;
      case "Escape":
        // Closes the list only: a dialog listens to Escape on the document.
        event.preventDefault();
        event.stopPropagation();
        closeToField();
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

  const activeId = open && marked >= 0 ? rowId(marked) : undefined;
  const fieldProps = {
    id: fieldId,
    role: "combobox",
    ...named,
    "aria-expanded": open,
    "aria-controls": open ? listId : undefined,
    "aria-activedescendant": phone ? undefined : activeId,
    "aria-readonly": locked ? true : undefined,
    "aria-invalid": error ? true : undefined,
    "aria-describedby": describedBy,
    disabled,
    onKeyDown,
    // In the sheet the focus is elsewhere while it is open.
    onBlur: phone ? undefined : close,
  } as const;
  const look = (muted: boolean) =>
    several !== undefined && summary === undefined
      ? "h-7 min-w-12 flex-1 bg-transparent px-1 text-left text-body text-text-primary focus:outline-none"
      : `${compact ? "h-9" : "h-10"} w-full truncate rounded-control border pr-9 pl-3 text-left text-body focus:ring-2 focus:ring-accent-border focus:outline-none ${
          locked
            ? "cursor-not-allowed border-border-control bg-bg-subtle text-text-muted"
            : `bg-bg-canvas ${border} ${muted ? "text-text-muted" : "text-text-primary"}`
        }`;

  const choices = open && (
    <div
      ref={list}
      id={listId}
      role={count === 0 ? undefined : "listbox"}
      aria-multiselectable={
        several !== undefined && count > 0 ? true : undefined
      }
      {...(count === 0 ? {} : named)}
      {...(phone
        ? {
            tabIndex: -1,
            "aria-activedescendant": activeId,
            style: { paddingTop: PADDING },
            className:
              "min-h-0 flex-1 overflow-y-auto overscroll-contain px-5 pb-9 focus:outline-none",
          }
        : {
            // The focus stays on the field, or its blur would close the list before the choice.
            onMouseDown: (event: MouseEvent) => event.preventDefault(),
            style: { padding: PADDING, borderWidth: BORDER },
            className:
              "fixed inset-auto z-60 m-0 overflow-y-auto overscroll-contain rounded-control border-border-default bg-bg-canvas shadow-lg",
          })}
    >
      {count === 0 && (
        <div
          role="status"
          style={{ height: rowHeight }}
          className={`flex items-center text-body text-text-muted ${phone ? "" : "px-3"}`}
        >
          {t.common.nothingFound}
        </div>
      )}
      {rows.map((row, index) => (
        <div
          key={row.value}
          id={rowId(index)}
          role="option"
          aria-selected={isChosen(row)}
          onPointerMove={() => {
            byPointer.current = true;
            setKeyed(false);
            setMoved(index);
          }}
          onClick={() => choose(row)}
          style={{
            height: rowHeight,
            marginTop: index === 0 ? 0 : rowGap,
          }}
          className={`flex cursor-pointer items-center gap-2 ${
            phone
              ? "rounded-small-card border border-border-default px-4 hover:bg-accent-subtle"
              : "rounded-control px-3"
          } ${index === marked ? "bg-accent-subtle" : ""}`}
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
          {isChosen(row) && (
            <span className="shrink-0 text-accent-default">
              <Icon icon={Check} />
            </span>
          )}
        </div>
      ))}
    </div>
  );

  const control =
    search && !phone ? (
      <input
        {...fieldProps}
        ref={(element) => {
          field.current = element;
        }}
        type="text"
        maxLength={onAdd === undefined ? undefined : MAX_NAME}
        autoComplete="off"
        spellCheck={false}
        aria-autocomplete="list"
        readOnly={locked}
        placeholder={placeholder}
        value={query ?? told ?? ""}
        onChange={(event) => type(event.target.value)}
        onFocus={(event) => event.currentTarget.select()}
        // A press while it is open places the cursor in the text.
        onClick={() => {
          if (!open) {
            show();
          }
        }}
        className={`${look(false)} placeholder:text-text-muted`}
      />
    ) : (
      <button
        {...fieldProps}
        ref={(element) => {
          field.current = element;
        }}
        type="button"
        aria-haspopup={phone ? "dialog" : "listbox"}
        onClick={() => (open ? close() : show())}
        className={look(told === undefined)}
      >
        {told ?? placeholder}
      </button>
    );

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
      <div ref={box} className="relative">
        {names !== undefined && (
          // As wide as the text of the field; the key measures a new text anew.
          <span
            key={names}
            ref={measure}
            aria-hidden="true"
            className="pointer-events-none invisible absolute inset-y-0 right-9 left-3 overflow-hidden text-body whitespace-nowrap"
          >
            {names}
          </span>
        )}
        {several === undefined || summary !== undefined ? (
          control
        ) : (
          <div
            // A press beside the chips is a press on the field.
            onClick={(event) => {
              if (event.target === event.currentTarget) {
                field.current?.focus();
                show();
              }
            }}
            className={`flex min-h-10 flex-wrap items-center gap-1 rounded-control border py-1 pr-9 pl-2 focus-within:ring-2 focus-within:ring-accent-border ${
              canOpen ? "bg-bg-canvas" : "bg-bg-subtle"
            } ${error ? "border-status-danger-outline" : "border-border-control focus-within:border-accent-default"}`}
          >
            {several.map((one) => (
              <span
                key={one.value}
                className="inline-flex max-w-full items-center gap-1 rounded-full bg-bg-muted py-1 pr-1 pl-3 text-caption text-text-secondary"
              >
                <span className="truncate">{one.label}</span>
                {canOpen && (
                  <button
                    type="button"
                    aria-label={fill(t.common.takeOff, { name: one.label })}
                    // The focus stays on the field, and an open list stays open.
                    onMouseDown={(event) => event.preventDefault()}
                    onClick={() => {
                      // From the keyboard the cross had the focus, and it goes away.
                      field.current?.focus();
                      onChange(one.value);
                    }}
                    className="rounded-full p-0.5 text-text-secondary hover:text-text-primary focus-visible:outline-2 focus-visible:outline-accent-default"
                  >
                    <Icon icon={X} />
                  </button>
                )}
              </span>
            ))}
            {control}
          </div>
        )}
        <span className="pointer-events-none absolute top-1/2 right-3 -translate-y-1/2 text-text-muted">
          {locked ? (
            <Icon icon={Lock} label={t.common.locked} />
          ) : (
            <Icon icon={ChevronDown} />
          )}
        </span>
        {!phone && choices}
        {phone && open && (
          <SelectSheet
            title={ariaLabel ?? label}
            onClose={closeToField}
            onLeave={close}
            onKeyDown={onKeyDown}
            search={
              search ? (
                <Input
                  role="combobox"
                  id={searchId}
                  aria-label={ariaLabel ?? label}
                  aria-autocomplete="list"
                  aria-expanded
                  aria-controls={listId}
                  aria-activedescendant={activeId}
                  autoComplete="off"
                  spellCheck={false}
                  maxLength={onAdd === undefined ? undefined : MAX_NAME}
                  value={query ?? ""}
                  onChange={(event) => type(event.target.value)}
                />
              ) : undefined
            }
          >
            {choices}
          </SelectSheet>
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
