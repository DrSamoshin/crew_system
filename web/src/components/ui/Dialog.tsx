import { ChevronLeft, X } from "lucide-react";
import { type ReactNode, useEffect, useId, useRef } from "react";

import { Icon } from "../Icon";
import { useEscape } from "../../lib/escape";
import { useT } from "../../lib/language";

// Dialogs (docs/web/design.md, Components and Patterns):
// - Modal: a centred modal for a short form or a confirmation; the footer holds the secondary
//   action on the left of the primary, both on the right.
// - Drawer: from the right, for a long form (a point, a role).
// - On a phone a form is a full-screen page and a confirmation is a bottom Sheet with a grabber,
//   the main action pinned to the bottom.
// - LargeWindow: almost as large as the screen, 24 px from every edge; a full-screen page on a phone. Its
//   content lays itself out, and its footer is the phone's alone.
// Escape, for the one on top, and the close button call onClose. Focus moves into the dialog when it opens.
export type DialogKind = "form" | "confirm";

type DialogProps = {
  title: ReactNode;
  // A line under the title: what the dialog is about.
  context?: ReactNode;
  onClose: () => void;
  // On a phone a page that is only read has an arrow back on the left, in place of the close button.
  onBack?: () => void;
  // The actions, secondary first, primary last.
  footer?: ReactNode;
  children?: ReactNode;
};

function CloseButton({
  onClose,
  back = false,
}: {
  onClose: () => void;
  back?: boolean;
}) {
  const t = useT();
  return (
    <button
      type="button"
      onClick={onClose}
      className="rounded-control p-1 text-text-secondary hover:bg-bg-muted focus-visible:outline-2 focus-visible:outline-accent-default"
    >
      <Icon
        icon={back ? ChevronLeft : X}
        place="bar"
        label={back ? t.common.back : t.common.close}
      />
    </button>
  );
}

// The footer: on a phone the actions fill the width, the primary at the bottom; from 768 px they
// sit on the right, the secondary on the left of the primary.
const FOOTER =
  "flex flex-col gap-2 *:w-full md:flex-row md:items-center md:justify-end md:*:w-auto";

const LAYOUTS = {
  // Phone: a full-screen page. Desktop: a centred modal, 480–560 wide.
  modalForm:
    "inset-0 md:inset-auto md:top-1/2 md:left-1/2 md:w-[520px] md:max-h-[85vh] md:-translate-x-1/2 md:-translate-y-1/2 md:rounded-large-card",
  // Phone: a bottom sheet. Desktop: a centred modal.
  modalConfirm:
    "inset-x-0 bottom-0 max-h-[85vh] rounded-t-large-card md:inset-x-auto md:bottom-auto md:top-1/2 md:left-1/2 md:w-[480px] md:-translate-x-1/2 md:-translate-y-1/2 md:rounded-large-card",
  // Phone: a full-screen page. Desktop: a drawer from the right, 520–560 wide.
  drawer: "inset-0 md:inset-y-0 md:right-0 md:left-auto md:w-[540px]",
  // Phone: a full-screen page. Desktop: 24 px from every edge.
  window: "inset-0 md:inset-6 md:overflow-hidden md:rounded-large-card",
  // A bottom sheet on every width.
  sheet:
    "inset-x-0 bottom-0 max-h-[85vh] rounded-t-large-card md:mx-auto md:max-w-[560px]",
} as const;

function Frame({
  layout,
  grabber,
  title,
  context,
  onClose,
  onBack,
  footer,
  children,
}: DialogProps & {
  layout: keyof typeof LAYOUTS;
  grabber: boolean;
}) {
  useEscape(onClose);
  const dialog = useRef<HTMLDivElement>(null);
  useEffect(() => {
    dialog.current?.focus();
  }, []);
  const titleId = useId();
  const fullScreen = layout !== "modalConfirm" && layout !== "sheet";
  return (
    <div className="fixed inset-0 z-50">
      <div data-testid="scrim" className="absolute inset-0 bg-overlay-scrim" />
      <div
        ref={dialog}
        tabIndex={-1}
        role="dialog"
        aria-modal="true"
        aria-labelledby={titleId}
        className={`absolute flex flex-col bg-bg-canvas focus:outline-none ${LAYOUTS[layout]}`}
      >
        {grabber && (
          <div aria-hidden="true" className="flex justify-center pt-2">
            <span className="h-1 w-9 rounded-full bg-border-control" />
          </div>
        )}
        {/* A full-screen page on a phone has the close button on the left and the title centred. */}
        <header className="flex items-start justify-between gap-4 border-b border-border-default px-5 py-4 md:px-6">
          {fullScreen && (
            <span className="md:hidden">
              <CloseButton
                onClose={onBack ?? onClose}
                back={onBack !== undefined}
              />
            </span>
          )}
          <div
            className={`flex flex-1 flex-col gap-0.5 ${fullScreen ? "text-center md:text-left" : ""}`}
          >
            <h2 id={titleId} className="text-h2 text-text-primary">
              {title}
            </h2>
            {context !== undefined && (
              <p className="text-caption text-text-muted">{context}</p>
            )}
          </div>
          {fullScreen && <span aria-hidden="true" className="w-7 md:hidden" />}
          <span className={fullScreen ? "hidden md:block" : undefined}>
            <CloseButton onClose={onClose} />
          </span>
        </header>
        <div
          className={
            layout === "window"
              ? "min-h-0 flex-1 overflow-y-auto md:flex md:overflow-hidden"
              : "flex-1 overflow-y-auto px-5 py-4 md:px-6"
          }
        >
          {children}
        </div>
        {footer !== undefined && (
          <footer
            className={`border-t border-border-default px-5 py-4 md:px-6 ${
              layout === "window"
                ? "flex flex-col gap-2 *:w-full md:hidden"
                : FOOTER
            }`}
          >
            {footer}
          </footer>
        )}
      </div>
    </div>
  );
}

export function Modal({
  kind = "form",
  ...props
}: DialogProps & { kind?: DialogKind }) {
  return (
    <Frame
      layout={kind === "form" ? "modalForm" : "modalConfirm"}
      grabber={kind === "confirm"}
      {...props}
    />
  );
}

export function LargeWindow(props: DialogProps) {
  return <Frame layout="window" grabber={false} {...props} />;
}

export function Drawer(props: DialogProps) {
  return <Frame layout="drawer" grabber={false} {...props} />;
}

export function Sheet(props: DialogProps) {
  return <Frame layout="sheet" grabber {...props} />;
}
