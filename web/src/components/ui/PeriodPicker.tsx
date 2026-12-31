import { ChevronDown, ChevronLeft, ChevronRight, X } from "lucide-react";
import {
  type KeyboardEvent,
  type ReactNode,
  type RefObject,
  useEffect,
  useId,
  useLayoutEffect,
  useRef,
  useState,
} from "react";

import { Icon } from "../Icon";
import { fill, useLocale, useT } from "../../lib/language";
import { useIsPhone } from "../../lib/phone";
import { showOnTop } from "./SelectSheet";

// Choosing a period (task #1087): the calendar the period between a page's arrows opens — under it on a
// desktop, a bottom sheet on a phone. One element styled by width; only what stands `over` the page asks
// for a phone.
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

// How far a popover over the page stands from its button and from the edges of the window.
const GAP = 6;
const EDGE = 8;

/**
 * The popover on a desktop, the bottom sheet "title" on a phone. It closes on Escape, on a press outside
 * it and the button that opened it, and on ✕; whoever opened it gives the focus back to its button.
 */
export function PeriodPopover({
  title,
  anchor,
  onClose,
  footer,
  side = "right",
  over = false,
  children,
}: {
  title: string;
  /** The button that opened it: a press on it is not outside. */
  anchor: RefObject<HTMLElement | null>;
  onClose: () => void;
  /** "Today" or "This month"; null for none. */
  footer: ReactNode;
  /**
   * The edge of the positioned ancestor it keeps to on a desktop; "left" does so where the page is wide
   * enough for it.
   */
  side?: "left" | "right";
  /** On a desktop it stands by its button over the page: what scrolls around the button does not cut it. */
  over?: boolean;
  children: ReactNode;
}) {
  const t = useT();
  const phone = useIsPhone();
  const lifted = over && !phone;
  const panel = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => {
    const element = panel.current;
    const button = anchor.current;
    if (!lifted || element === null || button === null) {
      return;
    }
    showOnTop(element);
    const place = () => {
      // Under the button and to its right edge; above it when there is no room below, never off the window.
      const at = button.getBoundingClientRect();
      const { width, height } = element.getBoundingClientRect();
      const under = at.bottom + GAP;
      const top =
        under + height <= window.innerHeight - EDGE
          ? under
          : Math.max(EDGE, at.top - GAP - height);
      const left = Math.max(EDGE, at.right - width);
      Object.assign(element.style, {
        position: "fixed",
        inset: `${top}px auto auto ${left}px`,
        margin: "0",
        maxHeight: `calc(100vh - ${2 * EDGE}px)`,
        overflowY: "auto",
      });
    };
    place();
    window.addEventListener("resize", place);
    window.addEventListener("scroll", place, true);
    return () => {
      window.removeEventListener("resize", place);
      window.removeEventListener("scroll", place, true);
      // Narrowed to a phone while open, it is the bottom sheet again.
      element.removeAttribute("popover");
      element.removeAttribute("style");
    };
  }, [lifted, anchor]);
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
        className={`fixed inset-x-0 bottom-0 z-50 flex flex-col max-md:max-h-[85vh] rounded-t-large-card bg-bg-canvas pb-5 md:absolute md:inset-x-auto md:top-full md:bottom-auto md:mt-1.5 md:w-77 md:rounded-card md:border md:border-border-default md:pb-0 md:shadow-lg ${side === "left" ? "md:right-0 xl:right-auto xl:left-0" : "md:right-0"}`}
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
        <div className="px-5 pt-3 max-md:min-h-0 max-md:overflow-y-auto md:px-3">
          {children}
        </div>
        {footer !== null && (
          <div className="px-5 pt-3 md:border-t md:border-border-default md:px-3 md:py-2.5">
            {footer}
          </div>
        )}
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
          className="flex items-center gap-1 rounded-control px-2 py-1 text-body-strong text-text-primary hover:bg-bg-muted focus-visible:outline-2 focus-visible:outline-accent-default"
        >
          {label}
          <Icon icon={ChevronDown} />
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

/** `2026-12-17` moved by n days. */
function shiftDay(day: string, n: number): string {
  const d = new Date(`${day}T00:00:00Z`);
  d.setUTCDate(d.getUTCDate() + n);
  return d.toISOString().slice(0, 10);
}

/** The Monday of a day's week. */
function mondayOfDay(day: string): string {
  const i = (new Date(`${day}T00:00:00Z`).getUTCDay() + 6) % 7;
  return shiftDay(day, -i);
}

const WEEKDAY_KEYS = ["mon", "tue", "wed", "thu", "fri", "sat", "sun"] as const;

/**
 * The days of a month in six rows, Monday first, the days of the neighbouring months muted. The week
 * shown is filled, the row under the pointer tinted, today in the accent colour. Pressing a day chooses
 * it. The arrows turn the months and change nothing else; the name of the month opens its twelve months,
 * where a month chosen comes back to its days. Arrow keys move between days, across months; Page Up and
 * Page Down turn the month; Enter chooses.
 */
function WeeksGrid({
  week,
  today,
  onChoose,
  day,
}: {
  /** The Monday of the week the page shows. */
  week: string;
  /** Today on the page's clock, `YYYY-MM-DD`. */
  today: string;
  onChoose: (day: string) => void;
  /** A page that shows one day (#1133): that day is filled instead of its week. */
  day?: string;
}) {
  const t = useT();
  const locale = useLocale();
  // The day with the focus: today when it is in the week shown, else the week's Monday.
  const [active, setActive] = useState(
    day ?? (today >= week && today <= shiftDay(week, 6) ? today : week),
  );
  const [months, setMonths] = useState(false);
  const month = active.slice(0, 7);
  const buttons = useRef(new Map<string, HTMLButtonElement>());
  const follow = useRef(true);
  useEffect(() => {
    if (follow.current && !months) {
      buttons.current.get(active)?.focus();
      follow.current = false;
    }
  }, [active, months]);
  // The month turned by n, the focus kept on the same day of it, or its last.
  const turn = (n: number, focus: boolean) => {
    follow.current = focus;
    setActive((d) => {
      const m = shiftMonth(d.slice(0, 7), n);
      const last = new Date(
        Date.UTC(Number(m.slice(0, 4)), Number(m.slice(5, 7)), 0),
      ).getUTCDate();
      return `${m}-${String(Math.min(Number(d.slice(8, 10)), last)).padStart(2, "0")}`;
    });
  };
  if (months) {
    return (
      <MonthsGrid
        shown={month}
        current={today.slice(0, 7)}
        onChoose={(m) => {
          follow.current = true;
          setActive(`${m}-01`);
          setMonths(false);
        }}
      />
    );
  }
  const onKey = (event: KeyboardEvent<HTMLDivElement>) => {
    const by: Record<string, number> = {
      ArrowLeft: -1,
      ArrowRight: 1,
      ArrowUp: -7,
      ArrowDown: 7,
    };
    if (event.key === "PageUp" || event.key === "PageDown") {
      event.preventDefault();
      turn(event.key === "PageUp" ? -1 : 1, true);
      return;
    }
    const n = by[event.key];
    if (n !== undefined) {
      event.preventDefault();
      follow.current = true;
      setActive((d) => shiftDay(d, n));
    }
  };
  const first = mondayOfDay(`${month}-01`);
  const rows = Array.from({ length: 6 }, (_, r) =>
    Array.from({ length: 7 }, (_, i) => shiftDay(first, r * 7 + i)),
  );
  const monthName = monthText(locale, month, {
    month: "long",
    year: "numeric",
  });
  return (
    <div>
      <PeriodPager
        label={monthName}
        labelName={fill(t.calendar.monthsOf, { month: monthName })}
        previous={t.calendar.previousMonth}
        next={t.calendar.nextMonth}
        onPrevious={() => turn(-1, false)}
        onNext={() => turn(1, false)}
        onLabel={() => setMonths(true)}
      />
      <div aria-hidden="true" className="grid grid-cols-7 pb-1">
        {WEEKDAY_KEYS.map((w) => (
          <span key={w} className="text-center text-caption text-text-muted">
            {t.calendar.weekdays[w]}
          </span>
        ))}
      </div>
      <div
        role="group"
        aria-label={monthName}
        onKeyDown={onKey}
        className="flex flex-col gap-0.5"
      >
        {rows.map((days) => {
          const shown = day === undefined && days[0] === week;
          return (
            <div
              key={days[0]}
              className={`grid grid-cols-7 rounded-control border ${
                shown
                  ? "border-accent-border bg-accent-subtle"
                  : "border-transparent hover:bg-bg-muted"
              }`}
            >
              {days.map((d) => {
                const isToday = d === today;
                const outside = d.slice(0, 7) !== month;
                const chosen = d === day;
                return (
                  <button
                    key={d}
                    ref={(el) => {
                      if (el === null) {
                        buttons.current.delete(d);
                      } else {
                        buttons.current.set(d, el);
                      }
                    }}
                    type="button"
                    tabIndex={d === active ? 0 : -1}
                    aria-label={new Intl.DateTimeFormat(locale, {
                      weekday: "long",
                      day: "numeric",
                      month: "long",
                      year: "numeric",
                      timeZone: "UTC",
                    }).format(new Date(`${d}T00:00:00Z`))}
                    aria-pressed={day === undefined ? shown : chosen}
                    aria-current={isToday ? "date" : undefined}
                    onClick={() => onChoose(d)}
                    className="flex h-10 items-center justify-center rounded-control focus-visible:outline-2 focus-visible:outline-accent-default md:h-9"
                  >
                    <span
                      className={`flex size-8 items-center justify-center rounded-full text-body tabular-nums ${
                        chosen
                          ? "bg-accent-subtle font-semibold text-accent-text"
                          : ""
                      } ${
                        isToday
                          ? "font-semibold text-accent-default max-md:bg-accent-default max-md:text-bg-canvas"
                          : outside
                            ? "text-text-muted"
                            : "text-text-primary"
                      }`}
                    >
                      {Number(d.slice(8, 10))}
                    </span>
                  </button>
                );
              })}
            </div>
          );
        })}
      </div>
    </div>
  );
}

/**
 * The week between the arrows as a button that opens the days of a month at the week shown. A day
 * pressed, or Today, is handed to onChoose: the page opens its week, and on a phone chooses the day.
 */
export function WeekPicker({
  week,
  label,
  today,
  onChoose,
}: {
  week: string;
  label: string;
  today: string;
  onChoose: (day: string) => void;
}) {
  const t = useT();
  const [open, setOpen] = useState(false);
  const button = useRef<HTMLButtonElement>(null);
  const close = () => {
    setOpen(false);
    button.current?.focus();
  };
  const choose = (day: string) => {
    close();
    onChoose(day);
  };
  return (
    <span className="flex min-w-0 flex-1 justify-center">
      <button
        ref={button}
        type="button"
        aria-haspopup="dialog"
        aria-expanded={open}
        onClick={() => setOpen((o) => !o)}
        className="truncate rounded-control px-2 py-1 text-body text-text-primary tabular-nums hover:bg-bg-muted focus-visible:outline-2 focus-visible:outline-accent-default"
      >
        {label}
      </button>
      {open && (
        <PeriodPopover
          title={t.calendar.chooseWeek}
          anchor={button}
          onClose={close}
          footer={
            <PeriodFooterButton onClick={() => choose(today)}>
              {t.calendar.today}
            </PeriodFooterButton>
          }
        >
          <WeeksGrid week={week} today={today} onChoose={choose} />
        </PeriodPopover>
      )}
    </span>
  );
}

/**
 * The day between the arrows as a button that opens the days of its month, the day shown filled (#1133). A
 * day pressed, or Today, is handed to onChoose.
 */
export function DayPicker({
  day,
  label,
  today,
  onChoose,
}: {
  day: string;
  label: string;
  today: string;
  onChoose: (day: string) => void;
}) {
  const t = useT();
  const [open, setOpen] = useState(false);
  const button = useRef<HTMLButtonElement>(null);
  const close = () => {
    setOpen(false);
    button.current?.focus();
  };
  const choose = (d: string) => {
    close();
    onChoose(d);
  };
  return (
    <span className="relative flex min-w-0 flex-1 justify-center">
      <button
        ref={button}
        type="button"
        aria-haspopup="dialog"
        aria-expanded={open}
        onClick={() => setOpen((o) => !o)}
        className="truncate rounded-control px-2 py-1 text-body text-text-primary tabular-nums hover:bg-bg-muted focus-visible:outline-2 focus-visible:outline-accent-default"
      >
        {label}
      </button>
      {open && (
        <PeriodPopover
          title={t.calendar.chooseDay}
          anchor={button}
          onClose={close}
          footer={
            <PeriodFooterButton onClick={() => choose(today)}>
              {t.calendar.today}
            </PeriodFooterButton>
          }
        >
          <WeeksGrid
            week={mondayOfDay(day)}
            today={today}
            onChoose={choose}
            day={day}
          />
        </PeriodPopover>
      )}
    </span>
  );
}
