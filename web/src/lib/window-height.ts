import { useEffect, useState } from "react";

// The room kept under a block that scrolls inside itself, for the note under it and the page's
// bottom padding.
const below = 64;

/**
 * The height that brings a block that scrolls inside itself to the bottom of the window from where
 * it starts, kept as the window or the content above it changes; none while it is not `on`.
 */
export function useWindowHeight(on: boolean) {
  // A callback ref: the block's element is state, so nothing reads a ref while rendering.
  const [element, setElement] = useState<HTMLDivElement | null>(null);
  const [height, setHeight] = useState<number | undefined>(undefined);
  useEffect(() => {
    if (!on || element === null) {
      return;
    }
    const measure = () => {
      const top = element.getBoundingClientRect().top + window.scrollY;
      setHeight(Math.max(0, Math.floor(window.innerHeight - top - below)));
    };
    const first = window.requestAnimationFrame(measure);
    window.addEventListener("resize", measure);
    const observer =
      typeof ResizeObserver === "undefined"
        ? undefined
        : new ResizeObserver(measure);
    observer?.observe(document.body);
    return () => {
      window.cancelAnimationFrame(first);
      window.removeEventListener("resize", measure);
      observer?.disconnect();
    };
  }, [on, element]);
  return { element, setElement, height: on ? height : undefined };
}
