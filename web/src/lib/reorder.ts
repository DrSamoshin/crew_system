import {
  type KeyboardEvent,
  type PointerEvent as ReactPointerEvent,
  useState,
} from "react";
import { flushSync } from "react-dom";

// Rows put in another order by a handle in each of them: dragged with a mouse or a finger, or moved with the
// arrow keys. The rows are the children of one parent, a `tr` or an `li` each.

/** The list with `id` moved to the place `to`. */
export function moved(
  ids: readonly string[],
  id: string,
  to: number,
): string[] {
  const rest = ids.filter((i) => i !== id);
  return [...rest.slice(0, to), id, ...rest.slice(to)];
}

/**
 * The place a row dragged to the height `y` takes among rows with these tops and bottoms: it passes another
 * once it is over its middle, so rows of different heights do not jump back and forth.
 */
export function placeAt(
  y: number,
  from: number,
  rows: readonly { top: number; bottom: number }[],
): number {
  const middle = (i: number) => {
    const row = rows[i];
    return row === undefined ? 0 : (row.top + row.bottom) / 2;
  };
  let to = from;
  while (to > 0 && y < middle(to - 1)) {
    to--;
  }
  if (to === from) {
    while (to < rows.length - 1 && y > middle(to + 1)) {
      to++;
    }
  }
  return to;
}

/** A click that ends a drag opens nothing. */
function swallowClick() {
  const stop = (e: MouseEvent) => {
    e.stopPropagation();
    e.preventDefault();
  };
  window.addEventListener("click", stop, { capture: true, once: true });
  window.setTimeout(() => {
    window.removeEventListener("click", stop, { capture: true });
  }, 0);
}

/**
 * The order of the rows while they are moved, and what a handle of a row listens to. `save` is given the new
 * order when a row is let go, and answers when the list has it; until then nothing else is moved.
 */
export function useReorder(
  ids: readonly string[],
  save: (ids: string[]) => Promise<unknown>,
) {
  const [held, setHeld] = useState<string[] | null>(null);
  const [saving, setSaving] = useState(false);
  const order = held ?? ids;
  const drop = (next: string[]) => {
    setSaving(true);
    const done = () => {
      setHeld(null);
      setSaving(false);
    };
    save(next).then(done, done);
  };
  const handle = (id: string) => ({
    onPointerDown: (e: ReactPointerEvent<HTMLElement>) => {
      const list = e.currentTarget.closest("tr, li")?.parentElement;
      if (saving || e.button !== 0 || list === null || list === undefined) {
        return;
      }
      // No text is selected on the way.
      e.preventDefault();
      const start = [...ids];
      let now = start;
      const stop = new AbortController();
      const on = { signal: stop.signal };
      window.addEventListener(
        "pointermove",
        (move) => {
          const from = now.indexOf(id);
          const to = placeAt(
            move.clientY,
            from,
            [...list.children].map((row) => row.getBoundingClientRect()),
          );
          if (to !== from) {
            now = moved(now, id, to);
            setHeld(now);
          }
        },
        on,
      );
      window.addEventListener(
        "pointerup",
        () => {
          stop.abort();
          swallowClick();
          if (now.join() === start.join()) {
            setHeld(null);
          } else {
            drop(now);
          }
        },
        on,
      );
      window.addEventListener(
        "pointercancel",
        () => {
          stop.abort();
          setHeld(null);
        },
        on,
      );
    },
    onKeyDown: (e: KeyboardEvent<HTMLElement>) => {
      // The row under the handle opens on Enter: not from here.
      e.stopPropagation();
      const step = e.key === "ArrowUp" ? -1 : e.key === "ArrowDown" ? 1 : 0;
      const to = order.indexOf(id) + step;
      if (step === 0) {
        return;
      }
      e.preventDefault();
      if (saving || to < 0 || to >= order.length) {
        return;
      }
      const next = moved(order, id, to);
      const target = e.currentTarget;
      // The row moves in the page and would lose the focus with it.
      flushSync(() => setHeld(next));
      target.focus();
      drop(next);
    },
    onClick: (e: { stopPropagation: () => void }) => e.stopPropagation(),
  });
  return { order, handle };
}
