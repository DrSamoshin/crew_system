import { type CSSProperties, useEffect, useState } from "react";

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
    const first = window.requestAnimationFrame(measure);
    window.addEventListener("resize", measure);
    const observer =
      typeof ResizeObserver === "undefined"
        ? undefined
        : new ResizeObserver(measure);
    observer?.observe(document.body);
    // The body stays as high as the window when the content gets lower; the page's section does not.
    const section = element.closest("section");
    if (section !== null) {
      observer?.observe(section);
    }
    return () => {
      window.cancelAnimationFrame(first);
      window.removeEventListener("resize", measure);
      observer?.disconnect();
    };
  }, [on, room, element]);
  return { element, setElement, height: on ? height : undefined };
}

/**
 * The block of a list that scrolls inside itself on a desktop (docs/web/design.md, Patterns): it reaches the
 * bottom of the window with what stands under it still in view. It has no height while it is not `on`, nor on
 * a phone, where the page scrolls. `onBlock` is given the block once it has its height, and null when it goes,
 * so that the list keeps the place in it (useListPlace): a stable function, as a state's setter.
 */
export function useListBlock(
  on: boolean,
  onBlock?: (block: HTMLElement | null) => void,
): { ref: (element: HTMLElement | null) => void; style?: CSSProperties } {
  const phone = useIsPhone();
  const { element, setElement, height } = useWindowHeight(on && !phone, below);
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
