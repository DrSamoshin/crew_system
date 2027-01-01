import { useLayoutEffect, useRef, useState } from "react";
import { useLocation, useNavigate, useNavigationType } from "react-router";

// A list remembers how it was looked at (docs/web/design.md#patterns): its search, filters, toggle and tab
// stand in the address of the page, so the browser's Back, a reload and a link sent to somebody open the
// same view, and the menu's bare address opens the list with nothing chosen. The last address of a list and
// the place in it are kept for the tab of the browser, for the link over a card and for scrolling back.

/**
 * What a list may have chosen, by the parameter of the address: a text that is empty until something is
 * chosen, a toggle that is off, or one of several values, the first until another is chosen.
 */
type Start = Record<string, "" | false | readonly string[]>;

type View<S extends Start> = {
  -readonly [K in keyof S]: S[K] extends readonly (infer V)[]
    ? V
    : S[K] extends false
      ? boolean
      : string;
};

/** The view an address asks for; what is absent or not known is as at the start. */
function read<S extends Start>(start: S, search: string): View<S> {
  const params = new URLSearchParams(search);
  const view: Record<string, unknown> = {};
  for (const [key, from] of Object.entries(start)) {
    const asked = params.get(key);
    if (from === false) {
      view[key] = asked === "true";
    } else if (from === "") {
      view[key] = asked ?? "";
    } else {
      view[key] = from.find((v) => v === asked) ?? from[0];
    }
  }
  return view as unknown as View<S>;
}

/** The address with a view in it: what is as at the start is left out, other parameters stay. */
function write<S extends Start>(
  start: S,
  search: string,
  view: View<S>,
): string {
  const params = new URLSearchParams(search);
  const values = view as unknown as Record<string, unknown>;
  for (const [key, from] of Object.entries(start)) {
    const value = String(values[key]);
    params.delete(key);
    if (value !== String(typeof from === "object" ? from[0] : from)) {
      params.set(key, value);
    }
  }
  return `?${params.toString()}`;
}

// Marks a change of the address as this list's own.
const OWN = { listView: true };

/**
 * The search, filters, toggle and tab of a list, kept in the address, and how to change them. A change
 * replaces the address: Back leaves the list and does not undo its filters one by one.
 */
export function useListView<const S extends Start>(
  start: S,
): [View<S>, (next: Partial<View<S>>) => void] {
  const { key, search, state } = useLocation();
  const type = useNavigationType();
  const navigate = useNavigate();
  // The address follows a moment after a change, so what is typed is held here and never read back from
  // an address of the list's own making.
  const [held, setHeld] = useState(() => ({ key, view: read(start, search) }));
  let view = held.view;
  if (held.key !== key) {
    const own =
      type === "REPLACE" &&
      (state as Partial<typeof OWN> | null)?.listView === true;
    if (!own) {
      view = read(start, search);
    }
    setHeld({ key, view });
  }
  const set = (next: Partial<View<S>>) => {
    const changed = { ...view, ...next };
    setHeld({ key, view: changed });
    void navigate(write(start, search, changed), {
      replace: true,
      state: OWN,
    });
  };
  return [view, set];
}

const PREFIX = "list:";

interface Kept {
  search: string;
  /** How far the window is scrolled. */
  y: number;
  /** How far the block of a list that scrolls inside it is scrolled. */
  top: number;
}

/** How the list at a path was last looked at in this tab; undefined when it was not. */
function recall(path: string): Kept | undefined {
  try {
    const kept = window.sessionStorage.getItem(PREFIX + path);
    return kept === null ? undefined : (JSON.parse(kept) as Kept);
  } catch {
    // Storage is closed to the page: nothing is remembered.
    return undefined;
  }
}

function remember(path: string, kept: Kept) {
  try {
    window.sessionStorage.setItem(PREFIX + path, JSON.stringify(kept));
  } catch {
    // Storage is closed to the page: the link over a card opens the bare list.
  }
}

/** Forgets every list, on signing out: nothing of the previous user stays on a shared device. */
export function forgetLists() {
  try {
    for (const key of Object.keys(window.sessionStorage)) {
      if (key.startsWith(PREFIX)) {
        window.sessionStorage.removeItem(key);
      }
    }
  } catch {
    // Storage is closed to the page: nothing was remembered.
  }
}

function scrollBlock(block: HTMLElement, top: number) {
  block.scrollTop = top;
}

/**
 * Remembers the address of the list shown and the place in it, and scrolls to that place on coming back
 * to the same view — by the browser's Back, a reload or the link over a card. `ready` once the rows are
 * drawn. The window is what scrolls, and `block` too where the list scrolls inside one: null until it
 * has its height, as it cannot be scrolled before. `part` names a further list of the same page, such as
 * `#ordered`: its block alone is put in its place, the window being the page's.
 */
export function useListPlace(
  ready: boolean,
  block: HTMLElement | null = null,
  part = "",
) {
  const { pathname, search, state } = useLocation();
  const key = pathname + part;
  const type = useNavigationType();
  const back =
    type === "POP" || (state as Partial<typeof BACK> | null)?.listBack === true;
  // The list already put in its place: later changes of its view leave the scrolling alone.
  const placed = useRef<string | undefined>(undefined);
  // The place in the block, held until the block is there and has the rows to scroll to it: beside the other
  // blocks of a page it gets its height only when they are there too.
  const waiting = useRef<{ search: string; top: number } | undefined>(
    undefined,
  );
  useLayoutEffect(() => {
    if (!ready) {
      return;
    }
    if (placed.current !== key) {
      placed.current = key;
      const last = recall(key);
      const kept = back && last?.search === search ? last : undefined;
      waiting.current = kept && { search, top: kept.top };
      if (part === "" && kept !== undefined && kept.y !== window.scrollY) {
        window.scrollTo(0, kept.y);
      }
    }
    if (waiting.current?.search !== search) {
      waiting.current = undefined;
    }
    // How far the block got, to tell the reader's own scrolling.
    let reached: number | undefined;
    const place = () => {
      const top = waiting.current?.top;
      if (block === null || top === undefined) {
        return;
      }
      scrollBlock(block, top);
      reached = block.scrollTop;
      if (reached >= top - 1) {
        waiting.current = undefined;
      }
    };
    place();
    const observer =
      block === null ||
      waiting.current === undefined ||
      typeof ResizeObserver === "undefined"
        ? undefined
        : new ResizeObserver(place);
    if (block !== null) {
      observer?.observe(block);
    }
    const save = () =>
      remember(key, {
        search,
        y: window.scrollY,
        top: waiting.current?.top ?? block?.scrollTop ?? 0,
      });
    save();
    const scrolled = () => {
      if (block?.scrollTop !== reached) {
        waiting.current = undefined;
      }
      save();
    };
    window.addEventListener("scroll", save, { passive: true });
    block?.addEventListener("scroll", scrolled, { passive: true });
    return () => {
      window.removeEventListener("scroll", save);
      block?.removeEventListener("scroll", scrolled);
      observer?.disconnect();
    };
  }, [ready, key, part, search, back, block]);
}

// Marks the way back to a list, which returns to the place in it.
const BACK = { listBack: true };

/**
 * Where the link over a card goes: the list at `path` as it was last looked at in this tab, or with
 * nothing chosen. Spread on a Link; `to` and `state` for navigate.
 */
export function backToList(path: string): { to: string; state: typeof BACK } {
  return { to: `${path}${recall(path)?.search ?? ""}`, state: BACK };
}
