import { ChevronLeft, ChevronRight, X } from "lucide-react";
import {
  type KeyboardEvent,
  type ReactNode,
  type RefObject,
  useEffect,
  useId,
  useRef,
  useState,
} from "react";

import { Icon } from "../Icon";
import { useLocale, useT } from "../../lib/language";

// Choosing a period (task #1087): the calendar the period between a page's arrows opens — under it on a
// desktop, a bottom sheet on a phone. One element styled by width, so it needs no script to tell a phone.
// A choice applies at once and closes it; Escape, a press outside and ✕ on the sheet close it with nothing
// changed; the focus returns to the button that opened it. No period is closed to choosing. The shell and
// the grid of months are shared by the month and the week calendars. See
// docs/web/design.md#choosing-a-period.

/** `2026-11` → `2026-12`, across years. */
export function shiftMonth(month: string, n: number): string {
  const [y, m] = month.split("-").map(Number) as [number, number];
  const d = new Date(Date.UTC(y, m - 1 + n, 1));
  return d.toISOString().slice(0, 7);
}

/** This month on the browser's clock, `YYYY-MM`, as the month pages read it. */
export function currentMonth(now = new Date()): string {
  return `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, "0")}`;
}

function monthText(
  locale: string,
  month: string,
  options: Intl.DateTimeFormatOptions,
): string {
  const text = new Intl.DateTimeFormat(locale, {
    ...options,
    timeZone: "UTC",
  }).format(new Date(`${month}-01T00:00:00Z`));
  return `${text.slice(0, 1).toLocaleUpperCase(locale)}${text.slice(1)}`;
}

/**
 * The popover on a desktop, the bottom sheet "title" on a phone. It closes on Escape, on a press outside
 * it and the button that opened it, and on ✕; whoever opened it gives the focus back to its button.
 */
export function PeriodPopover({
  title,
  anchor,
  onClose,
  footer,
  children,
}: {
  title: string;
  /** The button that opened it: a press on it is not outside. */
  anchor: RefObject<HTMLElement | null>;
  onClose: () => void;
  /** "Today" or "This month". */
  footer: ReactNode;
  children: ReactNode;
}) {
  const t = useT();
  const panel = useRef<HTMLDivElement>(null);
  const latest = useRef(onClose);
  useEffect(() => {
    latest.current = onClose;
  });
  useEffect(() => {
    const onKey = (event: globalThis.KeyboardEvent) => {
      if (event.key === "Escape") {
        event.preventDefault();
        latest.current();
      }
    };
    const onPress = (event: MouseEvent | TouchEvent) => {
      const target = event.target as Node | null;
      if (
        target !== null &&
        !panel.current?.contains(target) &&
        !anchor.current?.contains(target)
      ) {
        latest.current();
      }
    };
    document.addEventListener("keydown", onKey);
    document.addEventListener("mousedown", onPress);
    document.addEventListener("touchstart", onPress);
    return () => {
      document.removeEventListener("keydown", onKey);
      document.removeEventListener("mousedown", onPress);
      document.removeEventListener("touchstart", onPress);
    };
  }, [anchor]);
  const titleId = useId();
  return (
    <>
      <div
        aria-hidden="true"
        className="fixed inset-0 z-40 bg-overlay-scrim md:hidden"
      />
      <div
        ref={panel}
        role="dialog"
        aria-labelledby={titleId}
        className="fixed inset-x-0 bottom-0 z-50 flex flex-col rounded-t-large-card bg-bg-canvas pb-5 md:absolute md:inset-x-auto md:top-full md:right-0 md:bottom-auto md:mt-1.5 md:w-77 md:rounded-card md:border md:border-border-default md:pb-0 md:shadow-lg"
      >
        <div aria-hidden="true" className="flex justify-center pt-2 md:hidden">
          <span className="h-1 w-9 rounded-full bg-border-control" />
        </div>
        <header className="flex items-center justify-between px-5 pt-3 md:sr-only">
          <h2 id={titleId} className="text-h3 text-text-primary">
            {title}
          </h2>
          <button
            type="button"
            onClick={onClose}
            className="rounded-control p-1 text-text-muted hover:bg-bg-muted focus-visible:outline-2 focus-visible:outline-accent-default md:hidden"
          >
            <Icon icon={X} label={t.common.close} />
          </button>
        </header>
        <div className="px-5 pt-3 md:px-3 md:pt-3">{children}</div>
        <div className="px-5 pt-3 md:border-t md:border-border-default md:px-3 md:py-2.5">
          {footer}
        </div>
      </div>
    </>
  );
}

/** The footer's button: a full-width secondary button on a phone, an accent link on a desktop. */
export function PeriodFooterButton({
  onClick,
  children,
}: {
  onClick: () => void;
  children: ReactNode;
}) {
  return (
    <button
      type="button"
      onClick={onClick}
      className="h-11 w-full rounded-control border border-border-control text-body-strong text-text-primary hover:bg-bg-subtle focus-visible:outline-2 focus-visible:outline-accent-default md:h-8 md:border-0 md:font-normal md:text-accent-text"
    >
      {children}
    </button>
  );
}

/** The header of a page of the calendar: the arrows and what they turn between them. */
export function PeriodPager({
  label,
  previous,
  next,
  onPrevious,
  onNext,
  onLabel,
  labelName,
}: {
  label: string;
  previous: string;
  next: string;
  onPrevious: () => void;
  onNext: () => void;
  /** When set, the label is a button: the name of a month opens its twelve months. */
  onLabel?: () => void;
  labelName?: string;
}) {
  const arrow =
    "rounded-control p-1.5 text-text-secondary hover:bg-bg-muted focus-visible:outline-2 focus-visible:outline-accent-default";
  return (
    <div className="flex items-center justify-between pb-2">
      <button
        type="button"
        aria-label={previous}
        className={arrow}
        onClick={onPrevious}
      >
        <Icon icon={ChevronLeft} />
      </button>
      {onLabel === undefined ? (
        <span aria-live="polite" className="text-body-strong text-text-primary">
          {label}
        </span>
      ) : (
        <button
          type="button"
          aria-label={labelName}
          onClick={onLabel}
          className="rounded-control px-2 py-1 text-body-strong text-text-primary hover:bg-bg-muted focus-visible:outline-2 focus-visible:outline-accent-default"
        >
          {label}
        </button>
      )}
      <button
        type="button"
        aria-label={next}
        className={arrow}
        onClick={onNext}
      >
        <Icon icon={ChevronRight} />
      </button>
    </div>
  );
}

/**
 * The twelve months of a year, three in a row. The arrows turn the years and change nothing else; the
 * month shown is filled, the current one in the accent colour. Arrow keys move between months, across
 * years; Page Up and Page Down turn the year; Enter chooses.
 */
export function MonthsGrid({
  shown,
  current,
  onChoose,
}: {
  /** The month the page shows, `YYYY-MM`: the grid opens at its year. */
  shown: string;
  /** The current month, `YYYY-MM`. */
  current: string;
  onChoose: (month: string) => void;
}) {
  const t = useT();
  const locale = useLocale();
  // The month that has the focus; its year is the year shown.
  const [active, setActive] = useState(shown);
  const year = active.slice(0, 4);
  const buttons = useRef(new Map<string, HTMLButtonElement>());
  // The focus starts at the month shown and follows the keys; the arrows of the years keep it.
  const follow = useRef(true);
  useEffect(() => {
    if (follow.current) {
      buttons.current.get(active)?.focus();
      follow.current = false;
    }
  }, [active]);
  const move = (n: number) => {
    follow.current = true;
    setActive((m) => shiftMonth(m, n));
  };
  const onKey = (event: KeyboardEvent<HTMLDivElement>) => {
    const by: Record<string, number> = {
      ArrowLeft: -1,
      ArrowRight: 1,
      ArrowUp: -3,
      ArrowDown: 3,
      PageUp: -12,
      PageDown: 12,
    };
    const n = by[event.key];
    if (n !== undefined) {
      event.preventDefault();
      move(n);
    }
  };
  const months = Array.from(
    { length: 12 },
    (_, i) => `${year}-${String(i + 1).padStart(2, "0")}`,
  );
  return (
    <div>
      <PeriodPager
        label={year}
        previous={t.calendar.previousYear}
        next={t.calendar.nextYear}
        onPrevious={() => setActive((m) => shiftMonth(m, -12))}
        onNext={() => setActive((m) => shiftMonth(m, 12))}
      />
      <div
        role="group"
        aria-label={year}
        onKeyDown={onKey}
        className="grid grid-cols-3 gap-1"
      >
        {months.map((m) => {
          const isShown = m === shown;
          const isCurrent = m === current;
          return (
            <button
              key={m}
              ref={(el) => {
                if (el === null) {
                  buttons.current.delete(m);
                } else {
                  buttons.current.set(m, el);
                }
              }}
              type="button"
              tabIndex={m === active ? 0 : -1}
              aria-label={monthText(locale, m, {
                month: "long",
                year: "numeric",
              })}
              aria-pressed={isShown}
              aria-current={isCurrent ? "date" : undefined}
              onClick={() => onChoose(m)}
              className={`h-11 rounded-control border text-body focus-visible:outline-2 focus-visible:outline-accent-default md:h-10 ${
                isShown
                  ? "border-accent-border bg-accent-subtle font-semibold text-accent-text"
                  : `border-transparent hover:bg-bg-muted ${isCurrent ? "font-semibold text-accent-default" : "text-text-primary"}`
              }`}
            >
              {monthText(locale, m, { month: "short" })}
            </button>
          );
        })}
      </div>
    </div>
  );
}

/**
 * The month between the arrows as a button that opens the twelve months. The popover hangs from the
 * nearest positioned ancestor: the switcher.
 */
export function MonthPicker({
  month,
  label,
  current = currentMonth(),
  onChoose,
}: {
  month: string;
  /** What the button says: the month as the page names it. */
  label: string;
  current?: string;
  onChoose: (month: string) => void;
}) {
  const t = useT();
  const [open, setOpen] = useState(false);
  const button = useRef<HTMLButtonElement>(null);
  // However it closes, the focus goes back to the button.
  const close = () => {
    setOpen(false);
    button.current?.focus();
  };
  const choose = (m: string) => {
    close();
    if (m !== month) {
      onChoose(m);
    }
  };
  return (
    <span className="flex min-w-0 flex-1 justify-center">
      <button
        ref={button}
        type="button"
        aria-haspopup="dialog"
        aria-expanded={open}
        onClick={() => setOpen((o) => !o)}
        className="truncate rounded-control px-2 py-1 text-body text-text-primary hover:bg-bg-muted focus-visible:outline-2 focus-visible:outline-accent-default"
      >
        {label}
      </button>
      {open && (
        <PeriodPopover
          title={t.calendar.chooseMonth}
          anchor={button}
          onClose={close}
          footer={
            <PeriodFooterButton onClick={() => choose(current)}>
              {t.calendar.thisMonth}
            </PeriodFooterButton>
          }
        >
          <MonthsGrid shown={month} current={current} onChoose={choose} />
        </PeriodPopover>
      )}
    </span>
  );
}
