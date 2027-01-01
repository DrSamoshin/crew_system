import { useEffect, useRef } from "react";

// Escape closes what stands on top, and only that: a dialog over a dialog, a calendar or a list of discounts
// in a dialog. Whatever closes on Escape adds itself while it is open, the last opened on top.

type Layer = { current: (event: KeyboardEvent) => void };

const layers: Layer[] = [];

// One listener for all: with one each, the layer under could hear the same press once the top had gone.
function onKey(event: KeyboardEvent) {
  if (event.key === "Escape") {
    layers.at(-1)?.current(event);
  }
}

/** Calls `onEscape` on Escape while nothing opened later is open. */
export function useEscape(onEscape: (event: KeyboardEvent) => void) {
  const latest = useRef(onEscape);
  useEffect(() => {
    latest.current = onEscape;
  });
  useEffect(() => {
    const layer = latest;
    if (layers.length === 0) {
      document.addEventListener("keydown", onKey);
    }
    layers.push(layer);
    return () => {
      layers.splice(layers.indexOf(layer), 1);
      if (layers.length === 0) {
        document.removeEventListener("keydown", onKey);
      }
    };
  }, []);
}
