import { X } from "lucide-react";
import {
  type KeyboardEvent,
  type ReactNode,
  useId,
  useLayoutEffect,
  useRef,
} from "react";

import { Icon } from "../Icon";
import { useT } from "../../lib/language";

/**
 * Shows an element in the top layer of the page, where the browser has one: a dialog that scrolls does
 * not cut it, and it stays inside the dialog for a screen reader.
 */
export function showOnTop(element: HTMLElement) {
  if (typeof element.showPopover !== "function") {
    return;
  }
  element.popover = "manual";
  // Shown already when only the number of rows changed; showing it twice throws.
  if (!element.matches(":popover-open")) {
    element.showPopover();
  }
}

/**
 * The bottom sheet of OwnSelect on a phone (docs/web/design.md#choosing-from-a-list): the name of the
 * field, the search if there is one, and the list, which scrolls inside.
 */
export function OwnSelectSheet({
  title,
  search,
  onClose,
  onLeave,
  onKeyDown,
  children,
}: {
  title: string | undefined;
  search?: ReactNode;
  /** ✕, Escape or a press outside the sheet. */
  onClose: () => void;
  /** The focus went to something behind the sheet. */
  onLeave: () => void;
  /** The keys of the list, pressed in the search or on the list. */
  onKeyDown: (event: KeyboardEvent) => void;
  children: ReactNode;
}) {
  const t = useT();
  const titleId = useId();
  const root = useRef<HTMLDivElement>(null);

  useLayoutEffect(() => {
    const element = root.current;
    if (element === null) {
      return;
    }
    showOnTop(element);
    // The keyboard of a phone may cover the bottom of the window: the sheet stands above it.
    const viewport = window.visualViewport;
    if (!viewport) {
      return;
    }
    const fit = () => {
      element.style.top = `${viewport.offsetTop}px`;
      element.style.height = `${viewport.height}px`;
    };
    fit();
    viewport.addEventListener("resize", fit);
    viewport.addEventListener("scroll", fit);
    return () => {
      viewport.removeEventListener("resize", fit);
      viewport.removeEventListener("scroll", fit);
    };
  }, []);

  return (
    <div
      ref={root}
      className="fixed inset-0 z-60 m-0 h-full w-full overflow-hidden border-0 bg-transparent p-0"
      onKeyDown={(event) => {
        if (event.key === "Escape" && !event.nativeEvent.isComposing) {
          // Closes the sheet only: a dialog listens to Escape on the document.
          event.preventDefault();
          event.stopPropagation();
          onClose();
        } else if (!(event.target instanceof HTMLButtonElement)) {
          onKeyDown(event);
        }
      }}
      onBlur={(event) => {
        const next = event.relatedTarget;
        if (next !== null && !event.currentTarget.contains(next)) {
          onLeave();
        }
      }}
    >
      <div
        data-testid="select-scrim"
        onClick={onClose}
        className="absolute inset-0 bg-overlay-scrim"
      />
      <div
        role="dialog"
        aria-modal="true"
        aria-labelledby={titleId}
        // A press on its empty places keeps the focus, and so Escape, inside.
        tabIndex={-1}
        className="absolute inset-x-0 bottom-0 flex max-h-[85%] flex-col rounded-t-large-card bg-bg-canvas pt-5 focus:outline-none"
      >
        <header className="flex items-start justify-between gap-4 px-5 pb-3">
          <h2 id={titleId} className="min-w-0 text-h2 text-text-primary">
            {title}
          </h2>
          <button
            type="button"
            onClick={onClose}
            className="rounded-control p-1 text-text-muted hover:bg-bg-muted focus-visible:outline-2 focus-visible:outline-accent-default"
          >
            <Icon icon={X} label={t.common.close} />
          </button>
        </header>
        {search !== undefined && <div className="px-5 pb-2">{search}</div>}
        {children}
      </div>
    </div>
  );
}
