import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  Check,
  ChevronLeft,
  ChevronRight,
  Plus,
  Search,
  X,
} from "lucide-react";
import { type ReactNode, useId, useState } from "react";
import { Link, NavLink, useParams } from "react-router";

import type { components } from "../api/schema";
import { Icon } from "../components/Icon";
import { Badge } from "../components/ui/Badge";
import { Banner } from "../components/ui/Banner";
import { Button } from "../components/ui/Button";
import { Modal } from "../components/ui/Dialog";
import { Input } from "../components/ui/Input";
import { Segmented } from "../components/ui/Segmented";
import { ErrorPanel, SkeletonRows } from "../components/ui/States";
import { client } from "../lib/client";
import type { Dictionary } from "../lib/dictionaries/en";
import {
  fill,
  pluralText,
  useLanguage,
  useLocale,
  useT,
} from "../lib/language";
import { type Money, useMoney } from "../lib/money";
import { useAccess } from "../lib/queries";
import { daysOf, leftAfter } from "./AbsenceDialog";
import { eventOn, leadingDays, monthDays } from "./Calendar";
import { localInput, moment } from "./EventDialog";
import { ABSENCE_KINDS, useMonth } from "./Pay";
import { clock } from "./Schedule";
import { message, refused, usePoints } from "./Staff";

// An employee's calendar, My calendar and the absence and event dialogs, built from the mock-ups
// (the design flag), with today's behaviour: shifts in the way block an absence until they are
// removed. See docs/web/calendar.md and docs/web/design.md.

type EmployeeCalendar = components["schemas"]["EmployeeCalendar"];
type CalendarShift = components["schemas"]["CalendarShift"];
type CalendarEvent = components["schemas"]["CalendarEvent"];
type Absence = components["schemas"]["Absence"];
type Kind = Absence["kind"];
type MyAccess = components["schemas"]["MyAccess"];
type Employee = components["schemas"]["Employee"];

function format(
  locale: string,
  d: string,
  options: Intl.DateTimeFormatOptions,
): string {
  return new Intl.DateTimeFormat(locale, {
    ...options,
    timeZone: "UTC",
  }).format(new Date(`${d}T00:00:00Z`));
}

/** `Fri 18 Dec`. */
function dayLabel(locale: string, d: string): string {
  // Russian as docs/web/languages.md#formats writes it: no comma after the weekday.
  return format(locale, d, {
    weekday: "short",
    day: "numeric",
    month: "short",
  }).replace(/^([^\s,]+), /, "$1 ");
}

/** `24 Dec`. */
function shortDay(locale: string, d: string): string {
  return format(locale, d, { day: "numeric", month: "short" });
}

/** `December 2026`: the month as named on its own, capitalised, and the year. */
function monthLabel(locale: string, month: string): string {
  const name = monthName(locale, month);
  return `${name.slice(0, 1).toLocaleUpperCase(locale)}${name.slice(1)} ${month.slice(0, 4)}`;
}

/** `December`. */
function monthName(locale: string, month: string): string {
  return format(locale, `${month}-01`, { month: "long" });
}

/** A count of days as the language writes numbers: `12.5`, `12,5`. */
function number(locale: string, n: number): string {
  return new Intl.NumberFormat(locale).format(n);
}

function addMonths(month: string, n: number): string {
  const [y, m] = month.split("-").map(Number) as [number, number];
  const d = new Date(Date.UTC(y, m - 1 + n, 1));
  return d.toISOString().slice(0, 7);
}

/** Today on the browser's clock, `YYYY-MM-DD`. */
function today(): string {
  return new Date().toLocaleDateString("en-CA");
}

/** A moment's time on the browser's clock: `16:00`. */
function localTime(locale: string, m: string): string {
  return new Date(m).toLocaleTimeString(locale, {
    hour: "2-digit",
    minute: "2-digit",
    hourCycle: "h23",
  });
}

/** Whether the user holds an organisation right. */
function holdsOrg(access: MyAccess | undefined, right: string): boolean {
  return access?.rights.some((r) => r.right === right) ?? false;
}

/** Whether the user holds a right of the feature anywhere in the organisation. */
function holdsAnywhere(access: MyAccess | undefined, feature: string): boolean {
  if (access === undefined) {
    return false;
  }
  return [
    ...access.rights.map((r) => r.right),
    ...access.points.flatMap((p) => p.rights),
  ].some((r) => r.split(".")[1] === feature);
}

// ---------------------------------------------------------------------------------------------
// Entries

type Tone = "shift" | "missed" | "absence" | "salary" | "event";

const TONES: Record<Tone, string> = {
  shift: "bg-accent-subtle text-accent-text",
  missed: "bg-status-missed-bg text-status-missed-text",
  absence:
    "bg-status-absence-bg text-status-absence-text border border-status-warning-border",
  salary: "bg-bg-muted text-text-secondary",
  event: "bg-status-event-bg text-status-event-text",
};

const BARS: Record<Tone, string> = {
  shift: "border-l-accent-default bg-accent-subtle",
  missed: "border-l-status-danger-strong bg-status-missed-bg",
  absence: "border-l-status-warning-strong bg-status-warning-surface",
  salary: "border-l-border-control bg-bg-subtle",
  event: "border-l-status-event-strong bg-status-event-bg",
};

// A missed shift is still a shift; a salary day is a shift by schedule.
const DOTS: Record<Tone, string> = {
  shift: "bg-accent-default",
  missed: "bg-accent-default",
  absence: "bg-status-warning-strong",
  salary: "bg-accent-default",
  event: "bg-status-event-strong",
};

interface Entry {
  key: string;
  tone: Tone;
  title: string;
  detail: string;
  amount?: string;
  open?: () => void;
}

function shiftMarks(t: Dictionary, s: CalendarShift): string[] {
  if (s.status === "missed") {
    return [t.calendar.didNotCome];
  }
  const out: string[] = [];
  if (s.late) {
    out.push(
      fill(t.calendar.lateAt, {
        time: clock(s.actual_from ?? s.planned_from, s.timezone),
      }),
    );
  }
  if (s.left_early) {
    out.push(
      fill(t.calendar.leftAt, {
        time: clock(s.actual_to ?? s.planned_to, s.timezone),
      }),
    );
  }
  return out;
}

/**
 * What a shift is worth as the calendar writes it. With the shifts_every_pay flag (everyPay): the
 * amount by the hour, the amount per shift, "In the salary" or "No pay" — given by the server only
 * with payroll.view at the shift's point; without the flag, the hourly amount as before.
 */
function shiftWorth(
  t: Dictionary,
  s: CalendarShift,
  money: Money,
  everyPay: boolean,
): string | undefined {
  if (!everyPay || s.pay_form === undefined) {
    return s.amount !== undefined ? money(s.amount) : undefined;
  }
  switch (s.pay_form) {
    case "shift_rate":
      return s.amount !== undefined
        ? fill(t.calendar.perShift, { amount: money(s.amount) })
        : undefined;
    case "salary":
      return t.calendar.inTheSalary;
    case "none":
      return t.calendar.noPay;
    default:
      return s.amount !== undefined ? money(s.amount) : undefined;
  }
}

/**
 * A day's entries: absences, salary days, shifts and events. With everyPay (the shifts_every_pay
 * flag) there are no salary days and a shift says what it is worth by its form of pay.
 */
function entriesOn(
  t: Dictionary,
  locale: string,
  data: EmployeeCalendar,
  date: string,
  money: Money,
  onAbsence?: (a: Absence) => void,
  onEvent?: (e: CalendarEvent) => void,
  everyPay = false,
): Entry[] {
  return [
    ...data.absences
      .filter((a) => a.starts_on <= date && date <= a.ends_on)
      .map(
        (a): Entry => ({
          key: a.id,
          tone: "absence",
          title: t.kinds[a.kind],
          detail: a.waiting === true ? t.calendar.waitsForAmount : "",
          ...(a.amount !== undefined &&
            a.waiting !== true && { amount: money(a.amount) }),
          ...(onAbsence !== undefined && { open: () => onAbsence(a) }),
        }),
      ),
    ...data.salary_days
      .filter((s) => !everyPay && s.date === date)
      .map(
        (s): Entry => ({
          key: `${s.date}-${s.role_id}`,
          tone: "salary",
          title: s.role_name,
          detail: fill(t.calendar.salaryHours, {
            from: s.starts_at,
            to: s.ends_at,
          }),
        }),
      ),
    ...data.shifts
      .filter((s) => s.date === date)
      .map(
        (s): Entry => ({
          key: s.id,
          tone: s.status === "missed" ? "missed" : "shift",
          title: `${s.role_name} · ${s.point_name}`,
          detail: [
            `${clock(s.planned_from, s.timezone)}–${clock(s.planned_to, s.timezone)}`,
            ...shiftMarks(t, s),
          ].join(" · "),
          amount: shiftWorth(t, s, money, everyPay),
        }),
      ),
    ...data.events
      .filter((e) => eventOn(e, date))
      .map(
        (e): Entry => ({
          key: e.id,
          tone: "event",
          title: e.name,
          detail: `${localTime(locale, e.starts_at)}–${localTime(locale, e.ends_at)}`,
          // The server sends the participants only to whoever may change the event.
          ...(onEvent !== undefined &&
            e.participants !== undefined && { open: () => onEvent(e) }),
        }),
      ),
  ];
}

function EntryChip({ entry }: { entry: Entry }) {
  const box = `flex w-full flex-col rounded-control px-1.5 py-1 text-left text-caption ${TONES[entry.tone]}`;
  const content = (
    <>
      <span className="truncate font-semibold">{entry.title}</span>
      {(entry.detail !== "" || entry.amount !== undefined) && (
        <span className="truncate tabular-nums">
          {[entry.detail, entry.amount].filter(Boolean).join(" · ")}
        </span>
      )}
    </>
  );
  if (entry.open === undefined) {
    return <div className={box}>{content}</div>;
  }
  return (
    <button
      type="button"
      className={`${box} hover:brightness-95 focus-visible:outline-2 focus-visible:outline-accent-default`}
      onClick={entry.open}
    >
      {content}
    </button>
  );
}

// ---------------------------------------------------------------------------------------------
// The month

/** The week's days, Monday first in both languages. */
const WEEKDAYS = ["mon", "tue", "wed", "thu", "fri", "sat", "sun"] as const;

export function MonthSwitcher({
  month,
  setMonth,
}: {
  month: string;
  setMonth: (m: string) => void;
}) {
  const t = useT();
  const locale = useLocale();
  return (
    <div className="flex h-10 w-full items-center justify-between gap-2 rounded-control border border-border-control bg-bg-canvas px-2 md:w-56">
      <button
        type="button"
        aria-label={t.calendar.previousMonth}
        className="rounded-control p-1 text-text-secondary hover:bg-bg-muted"
        onClick={() => setMonth(addMonths(month, -1))}
      >
        <Icon icon={ChevronLeft} />
      </button>
      <span className="text-body text-text-primary">
        {monthLabel(locale, month)}
      </span>
      <button
        type="button"
        aria-label={t.calendar.nextMonth}
        className="rounded-control p-1 text-text-secondary hover:bg-bg-muted"
        onClick={() => setMonth(addMonths(month, 1))}
      >
        <Icon icon={ChevronRight} />
      </button>
    </div>
  );
}

/** A month as a grid of seven columns, Monday first; today in the accent colour. */
function MonthGrid({
  data,
  month,
  money,
  onAbsence,
  onEvent,
  everyPay,
}: {
  data: EmployeeCalendar;
  month: string;
  money: Money;
  onAbsence?: (a: Absence) => void;
  onEvent?: (e: CalendarEvent) => void;
  everyPay: boolean;
}) {
  const t = useT();
  const locale = useLocale();
  const now = today();
  return (
    <div className="overflow-hidden rounded-card border border-border-default">
      <div className="grid grid-cols-7 bg-bg-subtle">
        {WEEKDAYS.map((w) => (
          <span
            key={w}
            className="border-b border-border-default px-2 py-2 text-caption font-semibold text-text-muted"
          >
            {t.calendar.weekdays[w]}
          </span>
        ))}
      </div>
      <ul className="grid grid-cols-7">
        {Array.from({ length: leadingDays(month) }, (_, i) => (
          <li
            key={`lead${i}`}
            aria-hidden
            className="min-h-28 border-r border-b border-border-default"
          />
        ))}
        {monthDays(month).map((date) => {
          const isToday = date === now;
          return (
            <li
              key={date}
              aria-label={dayLabel(locale, date)}
              aria-current={isToday ? "date" : undefined}
              className="flex min-h-28 flex-col gap-1 border-r border-b border-border-default p-1.5"
            >
              <span
                className={`inline-flex h-6 w-6 items-center justify-center rounded-full text-small ${
                  isToday
                    ? "bg-accent-default text-bg-canvas"
                    : "text-text-primary"
                }`}
              >
                {Number(date.slice(8))}
              </span>
              {entriesOn(
                t,
                locale,
                data,
                date,
                money,
                onAbsence,
                onEvent,
                everyPay,
              ).map((e) => (
                <EntryChip key={e.key} entry={e} />
              ))}
            </li>
          );
        })}
      </ul>
    </div>
  );
}

/**
 * The phone's month: a compact grid with a dot per kind of entry, today in the accent colour, and
 * the days that hold something listed under it.
 */
function MonthAgenda({
  data,
  month,
  money,
  onAbsence,
  onEvent,
  everyPay,
}: {
  data: EmployeeCalendar;
  month: string;
  money: Money;
  onAbsence?: (a: Absence) => void;
  onEvent?: (e: CalendarEvent) => void;
  everyPay: boolean;
}) {
  const t = useT();
  const locale = useLocale();
  const { language } = useLanguage();
  const now = today();
  const days = monthDays(month).map((date) => ({
    date,
    entries: entriesOn(
      t,
      locale,
      data,
      date,
      money,
      onAbsence,
      onEvent,
      everyPay,
    ),
  }));
  // The list: an absence once for its range, the other entries by day.
  const first = `${month}-01`;
  const groups: { key: string; label: string; entries: Entry[] }[] = [
    ...data.absences.map((a) => {
      const from = a.starts_on < first ? first : a.starts_on;
      const n = daysOf(a.starts_on, a.ends_on);
      const entry = entriesOn(
        t,
        locale,
        { ...data, salary_days: [], shifts: [], events: [], absences: [a] },
        from,
        money,
        onAbsence,
      )[0] as Entry;
      return {
        key: `${from}-0-${a.id}`,
        label:
          a.starts_on === a.ends_on
            ? dayLabel(locale, a.starts_on)
            : `${dayLabel(locale, a.starts_on)} – ${dayLabel(locale, a.ends_on)}`,
        entries: [
          {
            ...entry,
            detail: [pluralText(language, n, t.calendar.days), entry.detail]
              .filter(Boolean)
              .join(" · "),
          },
        ],
      };
    }),
    ...days
      .map((d) => ({
        key: `${d.date}-1`,
        label: dayLabel(locale, d.date),
        entries: d.entries.filter((e) => e.tone !== "absence"),
      }))
      .filter((g) => g.entries.length > 0),
  ].sort((x, y) => (x.key < y.key ? -1 : 1));
  return (
    <div className="flex flex-col gap-4">
      <div className="grid grid-cols-7 gap-y-2 text-center">
        {WEEKDAYS.map((w) => (
          <span key={w} className="text-caption text-text-muted">
            {t.calendar.weekdays[w].slice(0, 1)}
          </span>
        ))}
        {Array.from({ length: leadingDays(month) }, (_, i) => (
          <span key={`lead${i}`} aria-hidden />
        ))}
        {days.map(({ date, entries }) => {
          const tones = [...new Set(entries.map((e) => DOTS[e.tone]))];
          return (
            <span key={date} className="flex flex-col items-center gap-1">
              <span
                className={`inline-flex h-8 w-8 items-center justify-center rounded-full text-body ${
                  date === now
                    ? "bg-accent-default text-bg-canvas"
                    : "text-text-primary"
                }`}
              >
                {Number(date.slice(8))}
              </span>
              <span className="flex h-1.5 gap-0.5">
                {tones.map((tone) => (
                  <span
                    key={tone}
                    className={`h-1.5 w-1.5 rounded-full ${tone}`}
                  />
                ))}
              </span>
            </span>
          );
        })}
      </div>
      <div className="flex gap-4 text-caption text-text-secondary">
        <span className="flex items-center gap-1">
          <span className="h-2 w-2 rounded-full bg-accent-default" />
          {t.calendar.shift}
        </span>
        <span className="flex items-center gap-1">
          <span className="h-2 w-2 rounded-full bg-status-warning-strong" />
          {t.calendar.absence}
        </span>
        <span className="flex items-center gap-1">
          <span className="h-2 w-2 rounded-full bg-status-event-strong" />
          {t.calendar.event}
        </span>
      </div>
      <ul className="flex flex-col gap-4 border-t border-border-default pt-4">
        {groups.map(({ key, label, entries }) => (
          <li key={key} aria-label={label} className="flex flex-col gap-2">
            <span className="text-micro text-text-muted uppercase">
              {label}
            </span>
            {entries.map((e) => {
              const content = (
                <>
                  <span className="flex items-start justify-between gap-3">
                    <span className="text-body-strong text-text-primary">
                      {e.title}
                    </span>
                    {e.amount !== undefined && (
                      <span className="text-body-strong text-text-primary tabular-nums">
                        {e.amount}
                      </span>
                    )}
                  </span>
                  {e.detail !== "" && (
                    <span className="text-caption text-text-secondary tabular-nums">
                      {e.detail}
                    </span>
                  )}
                </>
              );
              const box = `flex w-full flex-col gap-0.5 rounded-small-card border-l-4 px-4 py-3 text-left ${BARS[e.tone]}`;
              return e.open === undefined ? (
                <div key={e.key} className={box}>
                  {content}
                </div>
              ) : (
                <button
                  key={e.key}
                  type="button"
                  className={box}
                  onClick={e.open}
                >
                  {content}
                </button>
              );
            })}
          </li>
        ))}
        {groups.length === 0 && (
          <li className="text-body text-text-secondary">
            {t.calendar.nothingThisMonth}
          </li>
        )}
      </ul>
    </div>
  );
}

function MonthView({
  data,
  error,
  month,
  onRetry,
  onAbsence,
  onEvent,
  everyPay = false,
}: {
  data: EmployeeCalendar | undefined;
  error: boolean;
  month: string;
  onRetry: () => void;
  onAbsence?: (a: Absence) => void;
  onEvent?: (e: CalendarEvent) => void;
  // The shifts_every_pay flag.
  everyPay?: boolean;
}) {
  const t = useT();
  const money = useMoney();
  if (error) {
    return <ErrorPanel title={t.calendar.loadFailed} onRetry={onRetry} />;
  }
  if (data === undefined) {
    return <SkeletonRows rows={5} />;
  }
  return (
    <>
      <div className="max-md:hidden">
        <MonthGrid
          data={data}
          month={month}
          money={money}
          onAbsence={onAbsence}
          onEvent={onEvent}
          everyPay={everyPay}
        />
      </div>
      <div className="md:hidden">
        <MonthAgenda
          data={data}
          month={month}
          money={money}
          onAbsence={onAbsence}
          onEvent={onEvent}
          everyPay={everyPay}
        />
      </div>
    </>
  );
}

// ---------------------------------------------------------------------------------------------
// The absence dialog

/**
 * The balance on a paid vacation's first day and what remains after it, read before saving; a
 * warning when it goes negative, which is allowed — vacation in advance.
 */
function VacationBalance({
  orgId,
  employeeId,
  first,
  days,
  own,
}: {
  orgId: string;
  employeeId: string;
  first: string;
  days: number;
  own?: Absence;
}) {
  const t = useT();
  const locale = useLocale();
  const balance = useQuery({
    queryKey: [
      "orgs",
      orgId,
      "staff",
      employeeId,
      "vacation-balance",
      first,
      days,
    ],
    enabled: first !== "" && days > 0,
    retry: false,
    queryFn: async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/staff/{employee_id}/vacation-balance",
        {
          params: {
            path: { org_id: orgId, employee_id: employeeId },
            query: { on: first, days },
          },
        },
      );
      return data ?? refused(response, error);
    },
  });
  if (balance.isError) {
    // The balance needs absences.view, which adding an absence does not.
    return (
      <p className="text-caption text-text-muted">
        {t.calendar.balanceUnreadable}
      </p>
    );
  }
  const b = balance.data;
  if (b === undefined || b.left_after === undefined) {
    return null;
  }
  const left = leftAfter(b.left_after, first, own);
  return (
    <div className="flex flex-col gap-2">
      <div className="flex flex-col gap-0.5 rounded-small-card border border-border-default bg-bg-subtle px-4 py-3">
        <span className="text-caption text-text-secondary">
          {t.calendar.vacationBalance}
        </span>
        <span className="text-body text-text-primary">
          {fill(t.calendar.balanceAfter, {
            date: shortDay(locale, b.on),
            accrued: number(locale, b.accrued),
            used: number(locale, b.used),
            left: number(locale, left),
          })}
        </span>
      </div>
      {left < 0 && <Banner tone="warning">{t.calendar.balanceNegative}</Banner>}
    </div>
  );
}

function DeleteConfirm({
  title,
  text,
  action,
  pending,
  onConfirm,
  onClose,
}: {
  title: string;
  text: string;
  action: string;
  pending: boolean;
  onConfirm: () => void;
  onClose: () => void;
}) {
  const t = useT();
  return (
    <Modal
      kind="confirm"
      title={title}
      onClose={onClose}
      footer={
        <>
          <Button onClick={onClose}>{t.calendar.cancel}</Button>
          <Button variant="danger" disabled={pending} onClick={onConfirm}>
            {action}
          </Button>
        </>
      }
    >
      <p className="text-body text-text-secondary">{text}</p>
    </Modal>
  );
}

/**
 * Adding, changing or deleting an absence: the kind as a Segmented control and the dates; before
 * saving, the balance on a paid vacation's first day, the suggested amount with payroll.view and
 * the shifts in the way, which block saving until they are removed. The amount changes only with
 * payroll.edit. See docs/web/calendar.md#adding-an-absence.
 */
export function DesignAbsenceDialog({
  orgId,
  employeeId,
  employeeName,
  absence,
  payrollEdit,
  clears = false,
  onClose,
}: {
  orgId: string;
  employeeId: string;
  employeeName: string;
  absence?: Absence;
  payrollEdit: boolean;
  // The absence_clears_shifts feature: the shifts in the way are cleared on save.
  clears?: boolean;
  onClose: () => void;
}) {
  const t = useT();
  const locale = useLocale();
  const { language } = useLanguage();
  const queryClient = useQueryClient();
  const money = useMoney();
  const formId = useId();
  const [kind, setKind] = useState<Kind>(absence?.kind ?? "paid_vacation");
  const [first, setFirst] = useState(absence?.starts_on ?? "");
  const [last, setLast] = useState(absence?.ends_on ?? "");
  const [amount, setAmount] = useState(absence?.amount ?? "");
  const [deleting, setDeleting] = useState(false);
  const base = { org_id: orgId, employee_id: employeeId };
  const days = daysOf(first, last);
  const unchanged =
    absence !== undefined &&
    absence.kind === kind &&
    absence.starts_on === first &&
    absence.ends_on === last;
  // The amount is set on a saved absence, never with a new one, and an unpaid vacation has none.
  const amountEditable =
    absence !== undefined && payrollEdit && kind !== "unpaid_vacation";
  const amountChanged =
    amountEditable &&
    amount.trim() !== "" &&
    amount.trim() !== (absence?.amount ?? "");

  const refresh = async () => {
    await queryClient.invalidateQueries({
      queryKey: ["orgs", orgId, "staff", employeeId],
    });
    onClose();
  };
  const save = useMutation({
    mutationFn: async () => {
      if (!unchanged) {
        const body = {
          kind,
          starts_on: first,
          ends_on: last,
          // One started becomes "did not come", a later one is removed, in the same action.
          ...(clearing && { clear_assignments: true }),
        };
        const { data, error, response } =
          absence === undefined
            ? await client.POST(
                "/v1/orgs/{org_id}/staff/{employee_id}/absences",
                { params: { path: base }, body },
              )
            : await client.PUT(
                "/v1/orgs/{org_id}/staff/{employee_id}/absences/{absence_id}",
                { params: { path: { ...base, absence_id: absence.id } }, body },
              );
        if (data === undefined) {
          refused(response, error);
        }
      }
      if (absence !== undefined && amountChanged) {
        const { data, error, response } = await client.PUT(
          "/v1/orgs/{org_id}/staff/{employee_id}/absences/{absence_id}/amount",
          {
            params: { path: { ...base, absence_id: absence.id } },
            body: { amount: amount.trim() },
          },
        );
        if (data === undefined) {
          refused(response, error);
        }
      }
    },
    onSuccess: refresh,
  });
  const remove = useMutation({
    mutationFn: async () => {
      if (absence === undefined) {
        return;
      }
      const { error, response } = await client.DELETE(
        "/v1/orgs/{org_id}/staff/{employee_id}/absences/{absence_id}",
        { params: { path: { ...base, absence_id: absence.id } } },
      );
      if (!response.ok) {
        refused(response, error);
      }
    },
    onSuccess: refresh,
  });
  // What the absence would meet, read before saving: the suggestion only with payroll.view, and
  // the scheduled assignments on its days.
  const preview = useQuery({
    queryKey: [
      "orgs",
      orgId,
      "staff",
      employeeId,
      "absence-preview",
      kind,
      first,
      last,
    ],
    enabled: first !== "" && last !== "" && days > 0,
    retry: false,
    queryFn: async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/staff/{employee_id}/absences/preview",
        {
          params: {
            path: base,
            query: { kind, starts_on: first, ends_on: last },
          },
        },
      );
      return data ?? refused(response, error);
    },
  });
  const inTheWay = days > 0 ? (preview.data?.assignments ?? []) : [];
  // With the feature, the shifts in the way are cleared on save when every one may be; a shift at a
  // point where the user cannot arrange shifts keeps the absence from being saved.
  // A shift without an outcome from the server cannot be cleared either.
  // Kind and dates kept as they were send nothing but the amount, so nothing is in their way.
  const blocked = unchanged
    ? []
    : inTheWay.filter(
        (a) => !clears || a.may_clear !== true || a.clears === undefined,
      );
  const clearing =
    clears && !unchanged && inTheWay.length > 0 && blocked.length === 0;
  const suggested = unchanged
    ? absence?.calculated_amount
    : days > 0
      ? preview.data?.calculated_amount
      : undefined;
  const busy = save.isPending || remove.isPending;
  const failed = [save, remove].find((m) => m.isError);
  const nothing = unchanged && !amountChanged;

  return (
    <Modal
      title={
        absence === undefined ? t.calendar.addAbsence : t.kinds[absence.kind]
      }
      context={
        absence === undefined
          ? employeeName
          : `${employeeName} · ${shortDay(locale, absence.starts_on)}${
              absence.starts_on === absence.ends_on
                ? ""
                : ` – ${shortDay(locale, absence.ends_on)}`
            }`
      }
      onClose={onClose}
      footer={
        <>
          {absence !== undefined && (
            <button
              type="button"
              className="text-body text-status-missed-text hover:underline md:mr-auto"
              disabled={busy}
              onClick={() => setDeleting(true)}
            >
              {t.calendar.deleteAbsence}
            </button>
          )}
          <Button onClick={onClose}>{t.calendar.cancel}</Button>
          <Button
            variant="primary"
            type="submit"
            form={formId}
            disabled={
              busy ||
              blocked.length > 0 ||
              days === 0 ||
              nothing ||
              // New dates are read again before saving, so the button matches what is in the way.
              (clears && !unchanged && preview.isFetching)
            }
          >
            {clearing
              ? pluralText(language, inTheWay.length, t.calendar.clearAndSave)
              : t.calendar.save}
          </Button>
        </>
      }
    >
      <form
        id={formId}
        className="flex flex-col gap-4"
        onSubmit={(e) => {
          e.preventDefault();
          save.mutate();
        }}
      >
        {absence?.waiting === true && (
          <Banner tone="warning">{t.calendar.waitsBanner}</Banner>
        )}
        <div className="flex flex-col gap-1">
          <span className="text-body-strong text-text-primary">
            {t.calendar.kind}
          </span>
          <Segmented
            label={t.calendar.kind}
            value={kind}
            options={ABSENCE_KINDS.map((k) => ({
              value: k,
              label: t.kinds[k],
            }))}
            onChange={setKind}
          />
        </div>
        <div className="grid grid-cols-2 gap-4">
          <Input
            label={t.calendar.from}
            type="date"
            required
            value={first}
            onChange={(e) => setFirst(e.target.value)}
          />
          <Input
            label={t.calendar.to}
            type="date"
            required
            min={first}
            value={last}
            onChange={(e) => setLast(e.target.value)}
          />
        </div>
        {kind === "paid_vacation" && days > 0 && (
          <VacationBalance
            orgId={orgId}
            employeeId={employeeId}
            first={first}
            days={days}
            own={absence}
          />
        )}
        {amountEditable ? (
          <div className="grid items-start gap-4 md:grid-cols-2">
            <Input
              label={t.calendar.amount}
              inputMode="decimal"
              placeholder={t.calendar.waitsForAmount}
              value={amount}
              onChange={(e) => setAmount(e.target.value)}
            />
            <p className="text-caption text-text-muted md:pt-7">
              {suggested !== undefined
                ? `${fill(t.calendar.suggestedSentence, { amount: money(suggested) })} `
                : ""}
              {t.calendar.changesWithPayrollEdit}
            </p>
          </div>
        ) : (
          <>
            {suggested !== undefined && (
              <div className="flex flex-col gap-0.5">
                <span className="text-body-strong text-text-primary">
                  {t.calendar.amount}
                </span>
                <span className="text-body text-text-secondary">
                  {fill(t.calendar.suggested, { amount: money(suggested) })}
                  {absence?.amount !== undefined &&
                    unchanged &&
                    ` · ${fill(t.calendar.paid, { amount: money(absence.amount) })}`}
                </span>
              </div>
            )}
            {kind === "sick_leave" && absence === undefined && (
              <p className="text-caption text-text-muted">
                {t.calendar.sickLeaveLater}
              </p>
            )}
          </>
        )}
        {days > 0 && preview.data !== undefined && inTheWay.length === 0 && (
          <Banner tone="success">
            <span className="flex items-center gap-2">
              <Icon icon={Check} />
              {t.calendar.noShiftsInTheWay}
            </span>
          </Banner>
        )}
        {clears && inTheWay.length > 0 && <ClearedShifts shifts={inTheWay} />}
        {!clears && inTheWay.length > 0 && (
          <Banner
            tone="error"
            title={pluralText(
              language,
              inTheWay.length,
              t.calendar.shiftsOnTheseDays,
            )}
          >
            <ul className="list-disc pl-5">
              {inTheWay.map((a) => (
                <li key={a.id}>
                  {dayLabel(locale, a.date)} · {a.point_name} ·{" "}
                  {clock(a.planned_from, a.timezone)}–
                  {clock(a.planned_to, a.timezone)}
                </li>
              ))}
            </ul>
            <p className="text-caption">{t.calendar.removeBeforeSaving}</p>
          </Banner>
        )}
        {!(clears && inTheWay.length > 0) && (
          <p className="text-caption text-text-muted">
            {t.calendar.absenceBlocks}
          </p>
        )}
        {failed !== undefined && (
          <Banner tone="error">{message(failed.error)}</Banner>
        )}
      </form>
      {deleting && (
        <DeleteConfirm
          title={t.calendar.deleteAbsenceTitle}
          text={t.calendar.deleteAbsenceText}
          action={t.calendar.deleteAbsence}
          pending={remove.isPending}
          onConfirm={() => remove.mutate()}
          onClose={() => setDeleting(false)}
        />
      )}
    </Modal>
  );
}

type InTheWay = components["schemas"]["AbsenceInTheWay"];

/**
 * The shifts on an absence's days with what saving does to each: one already started becomes
 * "did not come", a later one is removed. A shift at a point where the user may not arrange shifts
 * names the point to ask — no names, since the product does not show who holds which right. See
 * docs/web/calendar.md#adding-an-absence.
 */
function ClearedShifts({ shifts }: { shifts: InTheWay[] }) {
  // The moment the list is shown, read once: render stays pure.
  const [now] = useState(() => Date.now());
  const t = useT();
  const locale = useLocale();
  const { language } = useLanguage();
  return (
    <div className="flex flex-col gap-2">
      <span className="text-body-strong text-text-primary">
        {pluralText(language, shifts.length, t.calendar.shiftsOnTheseDays)}
      </span>
      <ul
        aria-label={t.calendar.shiftsOnTheseDaysLabel}
        className="flex flex-col gap-2"
      >
        {shifts.map((a) => (
          <li
            key={a.id}
            className="flex items-center justify-between gap-3 rounded-small-card border border-border-default px-4 py-3"
          >
            <span className="flex flex-col">
              <span className="text-body-strong text-text-primary">
                {dayLabel(locale, a.date)}
                {Date.parse(a.planned_from) <= now &&
                  now < Date.parse(a.planned_to) &&
                  ` · ${t.calendar.now}`}
              </span>
              <span className="text-small text-text-secondary">
                {a.point_name} · {clock(a.planned_from, a.timezone)}–
                {clock(a.planned_to, a.timezone)}
              </span>
            </span>
            {a.may_clear !== true ? (
              <span className="text-right text-small text-status-missed-text">
                {fill(t.calendar.askWhoArranges, { point: a.point_name })}
              </span>
            ) : a.clears === "missed" ? (
              <Badge tone="danger">{t.calendar.didNotCome}</Badge>
            ) : a.clears === "removed" ? (
              <Badge>{t.calendar.removed}</Badge>
            ) : null}
          </li>
        ))}
      </ul>
      <p className="text-caption text-text-muted">{t.calendar.clearedHint}</p>
    </div>
  );
}

// ---------------------------------------------------------------------------------------------
// The event dialog

function useStaff(orgId: string) {
  return useQuery({
    queryKey: ["orgs", orgId, "staff", "for-events"],
    queryFn: async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/staff",
        { params: { path: { org_id: orgId } } },
      );
      return data ?? refused(response, error);
    },
  });
}

/** Choosing participants: search by name, filter by point, select everyone shown. */
function Participants({
  orgId,
  staff,
  chosen,
  onDone,
  onClose,
}: {
  orgId: string;
  staff: Employee[];
  chosen: string[];
  onDone: (people: string[]) => void;
  onClose: () => void;
}) {
  const t = useT();
  const points = usePoints(orgId, true);
  const names = new Map((points.data ?? []).map((p) => [p.id, p.name]));
  const [search, setSearch] = useState("");
  const [pointId, setPointId] = useState("");
  const [people, setPeople] = useState(chosen);
  const shown = staff.filter(
    (e) =>
      e.name.toLowerCase().includes(search.trim().toLowerCase()) &&
      (pointId === "" ||
        e.roles.some((r) => r.level === "org" || r.points.includes(pointId))),
  );
  const line = (e: Employee) =>
    e.roles
      .map((r) =>
        r.level === "org"
          ? r.name
          : `${r.name} · ${r.points.map((p) => names.get(p) ?? t.calendar.aPoint).join(", ")}`,
      )
      .join("; ");
  const known = new Set(staff.map((e) => e.id));
  const count = people.filter((p) => known.has(p)).length;
  return (
    <Modal
      title={t.calendar.addParticipants}
      onClose={onClose}
      footer={
        <>
          <span className="text-body text-text-secondary md:mr-auto">
            {fill(t.calendar.selected, { count: String(count) })}
          </span>
          <Button variant="primary" onClick={() => onDone(people)}>
            {t.calendar.done}
          </Button>
        </>
      }
    >
      <div className="flex flex-col gap-3">
        <div className="flex h-10 items-center gap-2 rounded-control border border-border-control px-3 focus-within:border-accent-default focus-within:ring-2 focus-within:ring-accent-border">
          <span className="text-text-muted">
            <Icon icon={Search} />
          </span>
          <input
            aria-label={t.calendar.searchByName}
            placeholder={t.calendar.searchByName}
            className="min-w-0 flex-1 bg-transparent text-body text-text-primary focus:outline-none"
            value={search}
            onChange={(e) => setSearch(e.target.value)}
          />
        </div>
        <div className="flex items-center justify-between gap-3">
          {(points.data ?? []).length > 0 ? (
            <select
              aria-label={t.calendar.point}
              className="h-9 rounded-control border border-border-control bg-bg-canvas px-2 text-body text-text-primary"
              value={pointId}
              onChange={(e) => setPointId(e.target.value)}
            >
              <option value="">{t.calendar.allPoints}</option>
              {(points.data ?? []).map((p) => (
                <option key={p.id} value={p.id}>
                  {p.name}
                </option>
              ))}
            </select>
          ) : (
            <span />
          )}
          <button
            type="button"
            className="text-body text-accent-text hover:underline"
            onClick={() =>
              setPeople([...new Set([...people, ...shown.map((e) => e.id)])])
            }
          >
            {t.calendar.selectEveryoneShown}
          </button>
        </div>
        <ul className="flex flex-col">
          {shown.map((e) => (
            <li key={e.id} className="border-b border-border-default py-2">
              <label className="flex items-center gap-3">
                <input
                  type="checkbox"
                  className="h-4 w-4 accent-accent-default"
                  checked={people.includes(e.id)}
                  onChange={(x) =>
                    setPeople(
                      x.target.checked
                        ? [...people, e.id]
                        : people.filter((p) => p !== e.id),
                    )
                  }
                />
                <span className="flex flex-col">
                  <span className="text-body text-text-primary">{e.name}</span>
                  {e.roles.length > 0 && (
                    <span className="text-caption text-text-muted">
                      {line(e)}
                    </span>
                  )}
                </span>
              </label>
            </li>
          ))}
        </ul>
      </div>
    </Modal>
  );
}

/**
 * Adding, changing or deleting an event, with org.events.edit: name, start, end, address and the
 * participants — this employee by default, others added. Participants the reader cannot see are
 * shown as a count and kept. See docs/web/calendar.md#adding-an-event.
 */
export function DesignEventDialog({
  orgId,
  employeeId,
  event,
  onClose,
}: {
  orgId: string;
  employeeId: string;
  event?: CalendarEvent;
  onClose: () => void;
}) {
  const t = useT();
  const { language } = useLanguage();
  const queryClient = useQueryClient();
  const formId = useId();
  const staff = useStaff(orgId);
  const [name, setName] = useState(event?.name ?? "");
  const [from, setFrom] = useState(
    event !== undefined ? localInput(event.starts_at) : "",
  );
  const [to, setTo] = useState(
    event !== undefined ? localInput(event.ends_at) : "",
  );
  const [address, setAddress] = useState(event?.address ?? "");
  const [people, setPeople] = useState<string[]>(
    event?.participants ?? [employeeId],
  );
  const [choosing, setChoosing] = useState(false);
  const [deleting, setDeleting] = useState(false);

  const refresh = async () => {
    await queryClient.invalidateQueries({ queryKey: ["orgs", orgId] });
    onClose();
  };
  const save = useMutation({
    mutationFn: async () => {
      const body = {
        name: name.trim(),
        starts_at: moment(from),
        ends_at: moment(to),
        ...(address.trim() !== "" && { address: address.trim() }),
        participants: people,
      };
      const { data, error, response } =
        event === undefined
          ? await client.POST("/v1/orgs/{org_id}/events", {
              params: { path: { org_id: orgId } },
              body,
            })
          : await client.PUT("/v1/orgs/{org_id}/events/{event_id}", {
              params: { path: { org_id: orgId, event_id: event.id } },
              body,
            });
      return data ?? refused(response, error);
    },
    onSuccess: refresh,
  });
  const remove = useMutation({
    mutationFn: async () => {
      if (event === undefined) {
        return;
      }
      const { error, response } = await client.DELETE(
        "/v1/orgs/{org_id}/events/{event_id}",
        { params: { path: { org_id: orgId, event_id: event.id } } },
      );
      if (!response.ok) {
        refused(response, error);
      }
    },
    onSuccess: refresh,
  });
  const busy = save.isPending || remove.isPending;
  const failed = [save, remove].find((m) => m.isError);
  const list = staff.data ?? [];
  const byId = new Map(list.map((e) => [e.id, e.name]));
  // Participants the reader does not see in the list stay on the event, counted.
  const hidden =
    staff.data === undefined ? 0 : people.filter((p) => !byId.has(p)).length;

  return (
    <Modal
      title={event === undefined ? t.calendar.addEvent : event.name}
      onClose={onClose}
      footer={
        <>
          {event !== undefined && (
            <button
              type="button"
              className="text-body text-status-missed-text hover:underline md:mr-auto"
              disabled={busy}
              onClick={() => setDeleting(true)}
            >
              {t.calendar.deleteEvent}
            </button>
          )}
          <Button onClick={onClose}>{t.calendar.cancel}</Button>
          <Button
            variant="primary"
            type="submit"
            form={formId}
            disabled={
              busy ||
              name.trim() === "" ||
              from === "" ||
              to === "" ||
              people.length === 0
            }
          >
            {t.calendar.save}
          </Button>
        </>
      }
    >
      <form
        id={formId}
        className="flex flex-col gap-4"
        onSubmit={(e) => {
          e.preventDefault();
          save.mutate();
        }}
      >
        <Input
          label={t.calendar.name}
          maxLength={200}
          required
          value={name}
          onChange={(e) => setName(e.target.value)}
        />
        <div className="grid gap-4 md:grid-cols-2">
          <Input
            label={t.calendar.starts}
            type="datetime-local"
            required
            value={from}
            onChange={(e) => setFrom(e.target.value)}
          />
          <Input
            label={t.calendar.ends}
            type="datetime-local"
            required
            min={from}
            value={to}
            onChange={(e) => setTo(e.target.value)}
          />
        </div>
        <Input
          label={t.calendar.address}
          value={address}
          onChange={(e) => setAddress(e.target.value)}
        />
        <div className="flex flex-col gap-2">
          <span className="text-body-strong text-text-primary">
            {t.calendar.participants}
          </span>
          <ul
            aria-label={t.calendar.participants}
            className="flex flex-wrap gap-2"
          >
            {people
              .filter((p) => byId.has(p))
              .map((p) => (
                <li
                  key={p}
                  className="inline-flex h-8 items-center gap-1 rounded-full bg-bg-muted pr-1 pl-3 text-small text-text-primary"
                >
                  {byId.get(p)}
                  <button
                    type="button"
                    aria-label={fill(t.calendar.removeParticipant, {
                      name: byId.get(p) ?? "",
                    })}
                    className="rounded-full p-1 text-text-secondary hover:bg-border-default"
                    onClick={() => setPeople(people.filter((x) => x !== p))}
                  >
                    <Icon icon={X} />
                  </button>
                </li>
              ))}
            <li>
              <button
                type="button"
                className="inline-flex h-8 items-center gap-1 rounded-full border border-border-control px-4 text-small text-accent-text"
                disabled={staff.data === undefined}
                onClick={() => setChoosing(true)}
              >
                <Icon icon={Plus} />
                {t.calendar.add}
              </button>
            </li>
          </ul>
          {hidden > 0 && (
            <span className="text-caption text-text-muted">
              {pluralText(language, hidden, t.calendar.hiddenParticipants)}
            </span>
          )}
        </div>
        <p className="text-caption text-text-muted">{t.calendar.eventHint}</p>
        {failed !== undefined && (
          <Banner tone="error">{message(failed.error)}</Banner>
        )}
      </form>
      {choosing && (
        <Participants
          orgId={orgId}
          staff={list}
          chosen={people}
          onClose={() => setChoosing(false)}
          onDone={(chosen) => {
            setPeople(chosen);
            setChoosing(false);
          }}
        />
      )}
      {deleting && (
        <DeleteConfirm
          title={t.calendar.deleteEventTitle}
          text={t.calendar.deleteEventText}
          action={t.calendar.deleteEvent}
          pending={remove.isPending}
          onConfirm={() => remove.mutate()}
          onClose={() => setDeleting(false)}
        />
      )}
    </Modal>
  );
}

// ---------------------------------------------------------------------------------------------
// The pages

/**
 * `/orgs/{org_id}/staff/{employee_id}/calendar` from the mock-ups: the month with salary days,
 * shifts with marks, absences and events by their status colours; amounts only where the server
 * sends them. The header has the vacation balance with absences.view and the month's calculation
 * with payroll.view. With the absences feature and org.absences.edit absences are added, changed
 * and deleted here; with org.events.edit events too. See docs/web/calendar.md#an-employees-calendar.
 */
export function DesignEmployeeCalendar({
  absences,
  clears = false,
  shiftsEveryPay = false,
}: {
  absences: boolean;
  // The absence_clears_shifts feature.
  clears?: boolean;
  // The shifts_every_pay feature.
  shiftsEveryPay?: boolean;
}) {
  const t = useT();
  const locale = useLocale();
  const { orgId = "", employeeId = "" } = useParams();
  const [month, setMonth] = useMonth();
  const access = useAccess(orgId);
  const absencesEdit = absences && holdsOrg(access.data, "org.absences.edit");
  const eventsEdit = holdsOrg(access.data, "org.events.edit");
  // undefined: closed; null: adding; an absence or event: changing it.
  const [absence, setAbsence] = useState<Absence | null | undefined>();
  const [event, setEvent] = useState<CalendarEvent | null | undefined>();
  const calendar = useQuery({
    queryKey: ["orgs", orgId, "staff", employeeId, "calendar", month],
    queryFn: async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/staff/{employee_id}/calendar",
        {
          params: {
            path: { org_id: orgId, employee_id: employeeId },
            query: { month },
          },
        },
      );
      return data ?? refused(response, error);
    },
  });
  const balance = useQuery({
    queryKey: ["orgs", orgId, "staff", employeeId, "vacation-balance"],
    enabled: holdsAnywhere(access.data, "absences"),
    retry: false,
    queryFn: async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/staff/{employee_id}/vacation-balance",
        { params: { path: { org_id: orgId, employee_id: employeeId } } },
      );
      return data ?? refused(response, error);
    },
  });
  const name = calendar.data?.name ?? "";
  const b = balance.data;
  const actions: ReactNode[] = [];
  if (absencesEdit) {
    actions.push(
      <Button key="absence" onClick={() => setAbsence(null)}>
        <Icon icon={Plus} />
        {t.calendar.absence}
      </Button>,
    );
  }
  if (eventsEdit) {
    actions.push(
      <Button key="event" onClick={() => setEvent(null)}>
        <Icon icon={Plus} />
        {t.calendar.event}
      </Button>,
    );
  }

  return (
    <section className="flex flex-col gap-4">
      <div className="flex flex-col gap-1">
        <Link
          to={`/orgs/${orgId}/staff/${employeeId}`}
          className="inline-flex items-center gap-1 self-start text-small text-text-secondary"
        >
          <Icon icon={ChevronLeft} />
          {name !== "" ? name : t.calendar.employee}
        </Link>
        <div className="flex flex-wrap items-center justify-between gap-4">
          <h1 className="text-h1 text-text-primary">{t.calendar.calendar}</h1>
          <div className="flex flex-wrap items-center gap-3 max-md:w-full">
            <MonthSwitcher month={month} setMonth={setMonth} />
            {actions.length > 0 && (
              <div className="flex gap-2 md:ml-8">{actions}</div>
            )}
          </div>
        </div>
        <div className="flex flex-wrap items-center justify-between gap-2">
          {b !== undefined ? (
            <p className="text-small text-text-secondary">
              {t.calendar.vacation} ·{" "}
              {fill(t.calendar.balanceLine, {
                accrued: number(locale, b.accrued),
                used: number(locale, b.used),
                balance: number(locale, b.balance),
              })}
            </p>
          ) : (
            <span />
          )}
          {holdsAnywhere(access.data, "payroll") && (
            <Link
              to={`/orgs/${orgId}/staff/${employeeId}/payroll?month=${month}`}
              className="inline-flex items-center gap-1 text-small text-accent-text"
            >
              {fill(t.calendar.monthCalculation, {
                month: monthName(locale, month),
              })}
              <Icon icon={ChevronRight} />
            </Link>
          )}
        </div>
      </div>
      <MonthView
        data={calendar.data}
        error={calendar.isError}
        month={month}
        onRetry={() => void calendar.refetch()}
        onAbsence={absencesEdit ? setAbsence : undefined}
        onEvent={eventsEdit ? setEvent : undefined}
        everyPay={shiftsEveryPay}
      />
      {absencesEdit && absence !== undefined && (
        <DesignAbsenceDialog
          key={absence?.id ?? "new"}
          orgId={orgId}
          employeeId={employeeId}
          employeeName={name}
          absence={absence ?? undefined}
          payrollEdit={holdsOrg(access.data, "org.payroll.edit")}
          clears={clears}
          onClose={() => setAbsence(undefined)}
        />
      )}
      {eventsEdit && event !== undefined && (
        <DesignEventDialog
          key={event?.id ?? "new"}
          orgId={orgId}
          employeeId={employeeId}
          event={event ?? undefined}
          onClose={() => setEvent(undefined)}
        />
      )}
    </section>
  );
}

/** Mine's two views, My calendar and My pay, as a segmented switch. */
export function MineTabs() {
  const t = useT();
  const { orgId = "" } = useParams();
  // A segmented switch on a phone; tabs under the title from 768 px.
  const tab = ({ isActive }: { isActive: boolean }) =>
    `flex h-8 flex-1 items-center justify-center rounded-control text-small md:-mb-px md:h-auto md:flex-none md:rounded-none md:border-b-2 md:pb-2 md:text-body ${
      isActive
        ? "bg-bg-canvas font-semibold text-text-primary shadow-sm md:border-accent-default md:bg-transparent md:font-normal md:text-accent-text md:shadow-none"
        : "text-text-secondary md:border-transparent"
    }`;
  return (
    <nav
      aria-label={t.menu.mine}
      className="flex rounded-small-card border border-border-default bg-bg-muted p-0.5 md:gap-6 md:rounded-none md:border-0 md:border-b md:bg-transparent md:p-0"
    >
      <NavLink className={tab} to={`/orgs/${orgId}/me/calendar`}>
        {t.calendar.myCalendar}
      </NavLink>
      <NavLink className={tab} to={`/orgs/${orgId}/me/payroll`}>
        {t.calendar.myPay}
      </NavLink>
    </nav>
  );
}

/** Mine's header: its title and tabs, and the month on the right; on a phone the tabs first. */
export function MineHeader({
  month,
  setMonth,
}: {
  month: string;
  setMonth: (m: string) => void;
}) {
  const t = useT();
  return (
    <div className="flex flex-col gap-4 md:flex-row md:items-start md:justify-between">
      <div className="flex flex-col gap-3 md:flex-1">
        <h1 className="text-h1 text-text-primary max-md:sr-only">
          {t.menu.mine}
        </h1>
        <MineTabs />
      </div>
      <MonthSwitcher month={month} setMonth={setMonth} />
    </div>
  );
}

/**
 * My vacation balance, with no right (the my_vacation_balance feature): accrued, used and left
 * today, so an employee plans their own vacation by it. A balance the server refuses is left out.
 */
function MyBalance({ orgId }: { orgId: string }) {
  const t = useT();
  const locale = useLocale();
  const balance = useQuery({
    queryKey: ["orgs", orgId, "me", "vacation-balance"],
    retry: false,
    queryFn: async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/me/vacation-balance",
        { params: { path: { org_id: orgId } } },
      );
      return data ?? refused(response, error);
    },
  });
  const b = balance.data;
  if (b === undefined) {
    return null;
  }
  return (
    // A card on a phone; one line under the tabs from 768 px, as on the employee's calendar.
    <div
      aria-label={t.calendar.vacation}
      className="flex flex-col gap-0.5 rounded-small-card border border-border-default bg-bg-subtle px-4 py-3 md:flex-row md:gap-1 md:border-0 md:bg-transparent md:p-0"
    >
      <span className="text-caption text-text-muted md:text-small md:text-text-secondary">
        {t.calendar.vacation}
        <span className="max-md:hidden"> ·</span>
      </span>
      <span className="text-body text-text-primary tabular-nums md:text-small md:text-text-secondary">
        {fill(t.calendar.balanceLine, {
          accrued: number(locale, b.accrued),
          used: number(locale, b.used),
          balance: number(locale, b.balance),
        })}
      </span>
    </div>
  );
}

/**
 * `/orgs/{org_id}/me/calendar` from the mock-ups, in Mine: the same month with no actions and
 * always with amounts, for every employee with no right; with the my_vacation_balance feature, the
 * vacation balance too. Built for a phone first. See docs/web/calendar.md#my-calendar.
 */
export function DesignMyCalendar({
  balance = false,
  shiftsEveryPay = false,
}: {
  balance?: boolean;
  // The shifts_every_pay feature.
  shiftsEveryPay?: boolean;
}) {
  const { orgId = "" } = useParams();
  const [month, setMonth] = useMonth();
  const calendar = useQuery({
    queryKey: ["orgs", orgId, "me", "calendar", month],
    queryFn: async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/me/calendar",
        { params: { path: { org_id: orgId }, query: { month } } },
      );
      return data ?? refused(response, error);
    },
  });
  return (
    <section className="flex flex-col gap-4">
      <MineHeader month={month} setMonth={setMonth} />
      {balance && <MyBalance orgId={orgId} />}
      <MonthView
        data={calendar.data}
        error={calendar.isError}
        month={month}
        onRetry={() => void calendar.refetch()}
        everyPay={shiftsEveryPay}
      />
    </section>
  );
}
