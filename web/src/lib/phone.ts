import { useSyncExternalStore } from "react";

// The breakpoint of docs/web/design.md#breakpoints: the desktop layout from 768 px, as `md:` in the
// styles. For what the styles alone cannot switch: another element or another place of the focus.
const DESKTOP = "(min-width: 768px)";

const query = () =>
  typeof window.matchMedia === "function" ? window.matchMedia(DESKTOP) : null;

function subscribe(onChange: () => void) {
  const media = query();
  media?.addEventListener("change", onChange);
  return () => media?.removeEventListener("change", onChange);
}

/** Whether the window has the phone layout, kept as its width changes. */
export function useIsPhone(): boolean {
  return useSyncExternalStore(subscribe, () => query()?.matches === false);
}
