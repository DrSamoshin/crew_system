import {
  createContext,
  type CSSProperties,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useState,
} from "react";

import { useIsPhone } from "./phone";

// The block of a list is never lower than this, a few rows; in a lower window the page scrolls too.
const lowest = 320;

/**
 * What stands under an element down to the end of the page: the blocks after it, such as a note, and the
 * bottom padding of the page. What stands beside it, or over the page, is not under it.
 */
function below(element: HTMLElement): number {
  let room = 0;
  let child: Element = element;
  while (child.tagName !== "MAIN" && child.parentElement !== null) {
    const { bottom } = child.getBoundingClientRect();
    let end = bottom;
    for (
      let next = child.nextElementSibling;
      next !== null;
      next = next.nextElementSibling
    ) {
      const box = next.getBoundingClientRect();
      if (
        box.height > 0 &&
        box.top >= bottom &&
        window.getComputedStyle(next).position !== "fixed"
      ) {
        end = Math.max(end, box.bottom);
      }
    }
    room += end - bottom;
    child = child.parentElement;
  }
  return room + (parseFloat(window.getComputedStyle(child).paddingBottom) || 0);
}

// The room the schedule keeps under its grid, for the note under it and the page's bottom padding.
const under = () => 64;

/** Measures now and whenever the window or one of `watched` changes its size, until the answer is called. */
function follow(watched: readonly Element[], measure: () => void): () => void {
  const first = window.requestAnimationFrame(measure);
  window.addEventListener("resize", measure);
  const observer =
    typeof ResizeObserver === "undefined"
      ? undefined
      : new ResizeObserver(measure);
  for (const element of watched) {
    observer?.observe(element);
  }
  return () => {
    window.cancelAnimationFrame(first);
    window.removeEventListener("resize", measure);
    observer?.disconnect();
  };
}

/**
 * The height that brings a block that scrolls inside itself to the bottom of the window from where it
 * starts, kept as the window or the content around it changes; none while it is not `on`. `room` is what is
 * kept under the block: a stable function.
 */
export function useWindowHeight(
  on: boolean,
  room: (element: HTMLElement) => number = under,
) {
  // A callback ref: the block's element is state, so nothing reads a ref while rendering.
  const [element, setElement] = useState<HTMLElement | null>(null);
  const [height, setHeight] = useState<number | undefined>(undefined);
  useEffect(() => {
    if (!on || element === null) {
      return;
    }
    const measure = () => {
      const top = element.getBoundingClientRect().top + window.scrollY;
      setHeight(
        Math.max(0, Math.floor(window.innerHeight - top - room(element))),
      );
    };
    // The body stays as high as the window when the content gets lower; the page's section does not.
    const section = element.closest("section");
    return follow(
      section === null ? [document.body] : [document.body, section],
      measure,
    );
  }, [on, room, element]);
  return { element, setElement, height: on ? height : undefined };
}

/**
 * The height none of the blocks of a page is higher than, so that together they take `room`
 * (docs/web/design.md, Patterns): equal parts of it, where a block lower than its part keeps the height of
 * its rows and leaves the rest to the others. Never lower than the lowest block: the page scrolls then.
 */
export function sharedHeight(room: number, rows: readonly number[]): number {
  const heights = [...rows].sort((a, b) => a - b);
  let left = room;
  let height = 0;
  for (const [i, h] of heights.entries()) {
    const part = left / (heights.length - i);
    if (h > part) {
      return Math.max(lowest, Math.floor(part));
    }
    left -= h;
    height = h;
  }
  // All of them fit: the highest may grow by what is left.
  return Math.max(lowest, Math.floor(height + left));
}

/** What the blocks of one page have in common: each adds itself and is not higher than `height`. */
interface Blocks {
  add: (block: HTMLElement) => () => void;
  height: number | undefined;
}

export const SharedBlocks = createContext<Blocks | null>(null);

/**
 * Divides the height of the window that is left on a page between its blocks, on a desktop: `setPage` is
 * given the element of the whole page, and `blocks` goes to SharedBlocks (components/ui/BlocksPage).
 */
export function useSharedBlocks() {
  const phone = useIsPhone();
  const [page, setPage] = useState<HTMLElement | null>(null);
  const [added, setAdded] = useState<readonly HTMLElement[]>([]);
  const [height, setHeight] = useState<number | undefined>(undefined);
  const add = useCallback((block: HTMLElement) => {
    setAdded((all) => [...all, block]);
    return () => setAdded((all) => all.filter((b) => b !== block));
  }, []);
  useEffect(() => {
    if (phone || page === null || added.length === 0) {
      return;
    }
    const measure = () => {
      const main = page.closest("main");
      const padding =
        main === null
          ? 0
          : parseFloat(window.getComputedStyle(main).paddingBottom) || 0;
      // All that is on the page besides the blocks, from its top to its end.
      let rest = page.getBoundingClientRect().bottom + window.scrollY + padding;
      const rows = added.map((block) => {
        const { height: now } = block.getBoundingClientRect();
        rest -= now;
        // As high as it would be with all its rows in view, its borders included.
        return block.scrollHeight + now - block.clientHeight;
      });
      setHeight(sharedHeight(window.innerHeight - rest, rows));
    };
    return follow([document.body, page], measure);
  }, [phone, page, added]);
  const blocks = useMemo<Blocks>(() => ({ add, height }), [add, height]);
  return { setPage, blocks };
}

/**
 * The block of a list that scrolls inside itself on a desktop (docs/web/design.md, Patterns): it reaches the
 * bottom of the window with what stands under it still in view, or on a page of several blocks (BlocksPage)
 * takes its part of the height. It has no height while it is not `on`, nor on a phone, where the page
 * scrolls. `onBlock` is given the block once it has its height, and null when it goes, so that the list keeps
 * the place in it (useListPlace): a stable function, as a state's setter.
 */
export function useListBlock(
  on: boolean,
  onBlock?: (block: HTMLElement | null) => void,
): { ref: (element: HTMLElement | null) => void; style?: CSSProperties } {
  const phone = useIsPhone();
  const shared = useContext(SharedBlocks);
  const scrolls = on && !phone;
  const alone = useWindowHeight(scrolls && shared === null, below);
  const { element, setElement } = alone;
  const add = shared?.add;
  useEffect(() => {
    if (!scrolls || add === undefined || element === null) {
      return;
    }
    return add(element);
  }, [scrolls, add, element]);
  const height = shared === null || !scrolls ? alone.height : shared.height;
  const sized = height !== undefined;
  useEffect(() => {
    if (!sized || onBlock === undefined) {
      return;
    }
    onBlock(element);
    return () => onBlock(null);
  }, [sized, element, onBlock]);
  return {
    ref: setElement,
    ...(height !== undefined && {
      style: { maxHeight: Math.max(lowest, height) },
    }),
  };
}
