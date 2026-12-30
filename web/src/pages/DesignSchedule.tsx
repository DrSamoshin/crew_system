import { useMutation, useQueryClient } from "@tanstack/react-query";
import { ChevronLeft, ChevronRight, Plus } from "lucide-react";
import { type ReactNode, useEffect, useId, useState } from "react";
import {
  Navigate,
  useNavigate,
  useParams,
  useSearchParams,
} from "react-router";

import type { components } from "../api/schema";
import { Icon } from "../components/Icon";
import { Banner } from "../components/ui/Banner";
import { Button } from "../components/ui/Button";
import { Modal } from "../components/ui/Dialog";
import { EmptyState } from "../components/ui/EmptyState";
import { Input } from "../components/ui/Input";
import { WeekPicker } from "../components/ui/PeriodPicker";
import { Select } from "../components/ui/Select";
import { ErrorPanel, SkeletonRows } from "../components/ui/States";
import { type Dictionary, en } from "../lib/dictionaries/en";
import { ENGLISH } from "../lib/format";
import { browserTimezone, todayIn, type Weekday, weekdays } from "../lib/hours";
import { fill, useLocale, useT } from "../lib/language";
import { type Money, useMoney } from "../lib/money";
import { useAccess } from "../lib/queries";
import { client } from "../lib/client";
import { explain } from "../lib/errors";
import {
  addDays,
  clock,
  holds,
  mondayOf,
  rightsAt,
  scheduleAddress,
  shiftRecord,
  useOrgWeek,
  useSchedulePoints,
  useWeek,
} from "./Schedule";
import { message, refused } from "./Staff";

// The Schedule section built from the mock-ups (the design flag): choosing a point, a point's week
// as a grid on a desktop and a day at a time on a phone, assigning, removing a shift that has not
// started, and recording what happened. Every time is on the point's clock. See
// docs/web/schedule.md and docs/web/design.md.

type SchedulePoint = components["schemas"]["SchedulePoint"];
type PointWeek = components["schemas"]["PointWeek"];
type WeekDay = components["schemas"]["WeekDay"];
type WeekEmployee = components["schemas"]["WeekEmployee"];
type WeekAssignment = components["schemas"]["WeekAssignment"];
type WeekAbsence = components["schemas"]["WeekAbsence"];
type WeekEvent = components["schemas"]["WeekEvent"];
type OrgWeek = components["schemas"]["OrgWeek"];
type OrgWeekAssignment = components["schemas"]["OrgWeekAssignment"];
type OrgWeekEmployee = components["schemas"]["OrgWeekEmployee"];
type OrgWeekPoint = components["schemas"]["OrgWeekPoint"];

/**
 * A `YYYY-MM-DD` day in the interface's locale. Russian as docs/web/languages.md#formats writes
 * it: no "г." after the year and no comma after the weekday — `чт 17 дек.`.
 */
function date(
  d: string,
  options: Intl.DateTimeFormatOptions,
  locale: string,
): string {
  const text = new Intl.DateTimeFormat(locale, {
    ...options,
    timeZone: "UTC",
  }).format(new Date(`${d}T00:00:00Z`));
  return locale.startsWith("ru")
    ? text.replace(/\s?г\.$/, "").replace(/^([^\s,]+), /, "$1 ")
    : text;
}

/** `Thu 17 Dec`. */
function dayLabel(d: string, locale: string): string {
  return date(d, { weekday: "short", day: "numeric", month: "short" }, locale);
}

/** `17 Dec`. */
function shortDay(d: string, locale: string): string {
  return date(d, { day: "numeric", month: "short" }, locale);
}

/** The weekday of a `YYYY-MM-DD` day. */
function weekdayOf(d: string): Weekday {
  const i = (new Date(`${d}T00:00:00Z`).getUTCDay() + 6) % 7;
  return weekdays[i] ?? "monday";
}

/** The week as the switcher writes it: `14 – 20 Dec 2026`, or across months `28 Dec – 3 Jan 2027`. */
function weekLabel(monday: string, locale: string): string {
  const sunday = addDays(monday, 6);
  const sameMonth = monday.slice(0, 7) === sunday.slice(0, 7);
  const first = sameMonth
    ? date(monday, { day: "numeric" }, locale)
    : shortDay(monday, locale);
  return `${first} – ${date(sunday, { day: "numeric", month: "short", year: "numeric" }, locale)}`;
}

function hoursText(day: WeekDay, t: Dictionary): string {
  return day.hours === undefined
    ? t.schedule.hoursClosed
    : fill(t.schedule.hours, {
        hours: `${day.hours.open}–${day.hours.close}`,
      });
}

function shiftText(day: WeekDay, timezone: string, t: Dictionary): string {
  return day.shift === undefined
    ? t.schedule.noShift
    : fill(t.schedule.shift, {
        hours: `${clock(day.shift.starts_at, timezone)}–${clock(day.shift.ends_at, timezone)}`,
      });
}

// ---------------------------------------------------------------------------------------------
// Shifts and cells

/** What happened on an assignment, as its card's second line: `Late 11:25`, `Left 10:30`. */
function marks(a: WeekAssignment, timezone: string, t: Dictionary): string[] {
  if (a.status === "missed") {
    return [t.schedule.didNotCome];
  }
  const out: string[] = [];
  if (a.late) {
    out.push(
      fill(t.schedule.markLate, {
        time: clock(a.actual_from ?? a.planned_from, timezone),
      }),
    );
  }
  if (a.left_early) {
    out.push(
      fill(t.schedule.markLeft, {
        time: clock(a.actual_to ?? a.planned_to, timezone),
      }),
    );
  }
  if (
    !a.late &&
    !a.left_early &&
    (a.actual_from !== undefined || a.actual_to !== undefined)
  ) {
    out.push(
      fill(t.schedule.markChanged, {
        hours: `${clock(a.actual_from ?? a.planned_from, timezone)}–${clock(a.actual_to ?? a.planned_to, timezone)}`,
      }),
    );
  }
  return out;
}

/**
 * An assignment as a card: its planned time, role and what happened — no amount and no form of
 * pay, whatever the reader's rights. See docs/web/schedule.md#actions.
 */
function ShiftCard({
  a,
  employee,
  timezone,
  point,
  today = false,
  faded = false,
  onOpen,
}: {
  a: WeekAssignment;
  employee: string;
  timezone: string;
  // In the schedule of all points a shift names its point.
  point?: string;
  // On today's tinted column a shift is on bg/canvas, so it does not melt into the tint.
  today?: boolean;
  // With one role chosen, a shift under another role is paler, not hidden.
  faded?: boolean;
  onOpen?: () => void;
}) {
  const t = useT();
  const locale = useLocale();
  const missed = a.status === "missed";
  const flagged = marks(a, timezone, t);
  const time = `${clock(a.planned_from, timezone)}–${clock(a.planned_to, timezone)}`;
  const content = (
    <>
      <span
        className={`text-body-strong ${missed ? "text-status-missed-text line-through" : "text-text-primary"}`}
      >
        {time}
      </span>
      <span className="text-caption text-text-secondary">{a.role_name}</span>
      {point !== undefined && (
        <span className="text-caption text-text-muted">{point}</span>
      )}
      {flagged.length > 0 && (
        <span
          className={`text-caption ${
            missed ? "text-status-missed-text" : "text-status-absence-text"
          }`}
        >
          {flagged.join(" · ")}
        </span>
      )}
    </>
  );
  const box = `flex w-full flex-col items-start rounded-control border px-2 py-1.5 text-left ${faded ? "opacity-50" : ""} ${
    missed
      ? "border-status-danger-border bg-status-missed-bg"
      : today
        ? "border-accent-border bg-bg-canvas"
        : "border-accent-border bg-accent-subtle"
  }`;
  if (onOpen === undefined) {
    return <div className={box}>{content}</div>;
  }
  return (
    <button
      type="button"
      aria-label={fill(t.schedule.shiftLabel, {
        employee,
        day: dayLabel(a.date, locale),
        role: a.role_name,
        time,
      })}
      className={`${box} hover:border-accent-default focus-visible:outline-2 focus-visible:outline-accent-default`}
      onClick={onOpen}
    >
      {content}
    </button>
  );
}

/**
 * An absence filling the employee's cells: its kind when the week carries it (a reader with
 * absences.view, with the schedule's details), "Absent" for anybody else.
 */
function AbsenceBox({
  absence,
  details = false,
}: {
  absence: WeekAbsence;
  details?: boolean;
}) {
  const t = useT();
  const locale = useLocale();
  return (
    <div className="flex w-full flex-col rounded-control border border-status-warning-border bg-status-absence-bg px-2 py-1.5">
      <span className="text-body-strong text-status-absence-text">
        {details && absence.kind !== undefined
          ? t.kinds[absence.kind]
          : t.schedule.absent}
      </span>
      <span className="text-caption text-status-absence-text">
        {fill(t.schedule.shiftsBlocked, {
          dates:
            absence.starts_on === absence.ends_on
              ? shortDay(absence.starts_on, locale)
              : `${shortDay(absence.starts_on, locale)} – ${shortDay(absence.ends_on, locale)}`,
        })}
      </span>
    </div>
  );
}

function AssignButton({
  label,
  onClick,
  wide = false,
}: {
  label: string;
  onClick: () => void;
  wide?: boolean;
}) {
  const t = useT();
  return (
    <button
      type="button"
      aria-label={label}
      onClick={onClick}
      className={`flex w-full items-center justify-center gap-1 rounded-control border border-dashed border-accent-border text-small text-accent-text hover:bg-accent-subtle focus-visible:outline-2 focus-visible:outline-accent-default ${
        wide ? "h-11" : "h-9"
      }`}
    >
      <Icon icon={Plus} />
      {t.schedule.assign}
    </button>
  );
}

/** The day of a moment on the point's clock. */
function dayOf(moment: string | number, timezone: string): string {
  return todayIn(timezone, new Date(moment));
}

/** The employee's events that meet the day on the clock of `timezone`. */
function eventsOf(
  data: { events?: WeekEvent[] },
  employeeId: string,
  day: string,
  timezone: string,
): WeekEvent[] {
  return (data.events ?? []).filter(
    (e) =>
      e.employee_id === employeeId &&
      dayOf(e.starts_at, timezone) <= day &&
      day <= dayOf(Date.parse(e.ends_at) - 1, timezone),
  );
}

/** An event that day, marked in the cell: its name, and its time on the day it starts. */
function EventMark({
  event,
  day,
  timezone,
}: {
  event: WeekEvent;
  day: string;
  timezone: string;
}) {
  const t = useT();
  return (
    <span className="flex items-center gap-1.5 px-1 text-caption text-status-event-text">
      <span
        aria-hidden="true"
        className="h-2 w-2 shrink-0 rounded-full bg-status-event-strong"
      />
      {dayOf(event.starts_at, timezone) === day
        ? fill(t.schedule.eventAt, {
            name: event.name,
            time: clock(event.starts_at, timezone),
          })
        : event.name}
    </span>
  );
}

/** The minutes from one HH:MM to another; an end at or before the start runs past midnight. */
function minutesBetween(from: string, to: string): number {
  const minutes = (v: string) => {
    const [h = 0, m = 0] = v.split(":").map(Number);
    return h * 60 + m;
  };
  const d = minutes(to) - minutes(from);
  return d <= 0 ? d + 24 * 60 : d;
}

/**
 * The cost a time would have at a rate: "8 h × €8.00 = €64.00", rounded half-up to cents as the
 * server counts it; nothing without a rate or a time. See docs/web/schedule.md#actions.
 */
export function costPreview(
  from: string,
  to: string,
  rate: string | undefined,
  money: Money,
  t: Dictionary = en,
  locale: string = ENGLISH,
): string | undefined {
  const hhmm = /^([01]\d|2[0-3]):[0-5]\d$/;
  if (rate === undefined || !hhmm.test(from) || !hhmm.test(to)) {
    return undefined;
  }
  const minutes = minutesBetween(from, to);
  const cents = Math.round((Math.round(Number(rate) * 100) * minutes) / 60);
  return fill(t.schedule.costPreview, {
    hours: new Intl.NumberFormat(locale, { maximumFractionDigits: 2 }).format(
      minutes / 60,
    ),
    rate: money(rate),
    cost: money((cents / 100).toFixed(2)),
  });
}

/** A duration as hours and minutes: "7 h 35 min", "8 h", "45 min". */
function duration(minutes: number, t: Dictionary): string {
  const hours = Math.floor(minutes / 60);
  const rest = minutes % 60;
  if (rest === 0) {
    return fill(t.schedule.durationHours, { hours: String(hours) });
  }
  if (hours === 0) {
    return fill(t.schedule.durationMinutes, { minutes: String(rest) });
  }
  return fill(t.schedule.durationBoth, {
    hours: String(hours),
    minutes: String(rest),
  });
}

/**
 * What a recorded shift is worth by its role's pay, with payroll.view (the schedule_no_cost
 * feature): the times recorded × the hourly rate — "7 h 35 min × €8.00 = €60.67" — the rate per
 * shift, "In the salary" or "No pay". A missed shift goes by the rules of pay: a salary is not
 * reduced by it, anything else pays nothing. Nothing without pay in the week.
 * See docs/web/schedule.md#actions and docs/operations/staff/pay.md.
 */
export function recordPreview(
  role: WeekEmployee["roles"][number] | undefined,
  missed: boolean,
  from: string,
  to: string,
  money: Money,
  t: Dictionary = en,
): string | undefined {
  const pay = role?.pay;
  const rate =
    pay?.hourly_rate ?? (pay === undefined ? role?.hourly_rate : undefined);
  if (pay === undefined && rate === undefined) {
    return undefined;
  }
  if (pay?.salary !== undefined) {
    return t.schedule.inTheSalary;
  }
  if (missed) {
    return t.schedule.noPay;
  }
  if (rate !== undefined) {
    const hhmm = /^([01]\d|2[0-3]):[0-5]\d$/;
    if (!hhmm.test(from) || !hhmm.test(to)) {
      return undefined;
    }
    const minutes = minutesBetween(from, to);
    const cents = Math.round((Math.round(Number(rate) * 100) * minutes) / 60);
    return fill(t.schedule.workedPreview, {
      duration: duration(minutes, t),
      rate: money(rate),
      cost: money((cents / 100).toFixed(2)),
    });
  }
  if (pay?.shift_rate !== undefined) {
    return fill(t.schedule.perShift, { amount: money(pay.shift_rate) });
  }
  return t.schedule.noPay;
}

/**
 * A role with its pay when the week carries it (payroll.view): "Barista · €8.00 / h",
 * "Manager · salary", "Barista · €45.00 per shift", "Owner · no pay".
 */
function roleLabel(
  role: WeekEmployee["roles"][number],
  money: Money,
  t: Dictionary,
  short = false,
): string {
  const pay = role.pay;
  if (pay !== undefined && pay.hourly_rate === undefined) {
    if (pay.salary !== undefined) {
      return fill(t.schedule.roleSalary, { role: role.name });
    }
    if (pay.shift_rate !== undefined) {
      return fill(t.schedule.roleShift, {
        role: role.name,
        amount: money(pay.shift_rate),
      });
    }
    return fill(t.schedule.roleNoPay, { role: role.name });
  }
  return role.hourly_rate === undefined
    ? role.name
    : fill(short ? t.schedule.rateShort : t.schedule.roleRate, {
        role: role.name,
        amount: money(role.hourly_rate),
      });
}

/** What a cell holds: the employee's absence, their assignments that day, and Assign. */
function cellOf<A extends { employee_id: string; date: string }>(
  data: { absences: WeekAbsence[]; assignments: A[] },
  employeeId: string,
  day: string,
) {
  const absence = data.absences.find(
    (a) =>
      a.employee_id === employeeId && a.starts_on <= day && day <= a.ends_on,
  );
  const assignments = data.assignments.filter(
    (a) => a.employee_id === employeeId && a.date === day,
  );
  return { absence, assignments };
}

// ---------------------------------------------------------------------------------------------
// Dialogs

/** A refused assignment: what is in the way and how to clear it. */
type InTheWay = { title: string; text?: string };

class Refused extends Error {
  constructor(readonly inTheWay: InTheWay) {
    super("refused");
  }
}

function paramsOf(error: object): Record<string, unknown> {
  return "params" in error &&
    typeof error.params === "object" &&
    error.params !== null
    ? (error.params as Record<string, unknown>)
    : {};
}

function str(v: unknown): string {
  return typeof v === "string" ? v : "";
}

/** Reads a refused assignment: the code's parameters, or the server's words. */
export function assignRefusal(
  error: unknown,
  t: Dictionary = en,
  locale: string = ENGLISH,
): InTheWay {
  if (typeof error === "object" && error !== null) {
    const code = "code" in error ? error.code : undefined;
    const params = paramsOf(error);
    if (code === "shift_overlap") {
      const s = (params.shift ?? {}) as Record<string, unknown>;
      return {
        title: t.schedule.overlapTitle,
        text: fill(t.schedule.overlapText, {
          hours: `${str(s.from)}–${str(s.to)}`,
          point: str(s.point),
          day: dayLabel(str(s.date), locale),
        }),
      };
    }
    if (code === "employee_absent") {
      return { title: t.schedule.absentTitle, text: t.schedule.absentText };
    }
    if (code === "point_closed_that_day") {
      return { title: t.schedule.closedTitle, text: t.schedule.closedText };
    }
    if (code === "shift_time") {
      return { title: t.schedule.timeTitle, text: t.schedule.timeText };
    }
    if (code === "shift_role") {
      return { title: t.schedule.roleTitle, text: t.schedule.roleText };
    }
    // Changing a future shift's times (schedule_details).
    if (code === "shift_start_past") {
      return {
        title: t.schedule.startPastTitle,
        text: t.schedule.startPastText,
      };
    }
    if (code === "shift_started") {
      return { title: t.schedule.shiftStartedChange };
    }
  }
  return { title: explain(error) };
}

function useScheduleChange(orgId: string, pointId: string) {
  const queryClient = useQueryClient();
  // The point's week, and the week of all points, which holds its shifts too.
  return () =>
    Promise.all([
      queryClient.invalidateQueries({
        queryKey: ["orgs", orgId, "points", pointId, "schedule"],
      }),
      queryClient.invalidateQueries({
        queryKey: ["orgs", orgId, "schedule", "all"],
      }),
    ]);
}

/** The only role an employee may be put on a shift with, when there is one. */
function onlyRole(employee: WeekEmployee | undefined) {
  return employee?.roles.length === 1 ? employee.roles[0] : undefined;
}

/**
 * The role filled in when assigning: the only one, or the one the week suggests for the day — that
 * of the employee's last assignment at the point — or none to be chosen.
 * See docs/operations/staff/timesheet.md#an-assignment-names-a-role.
 */
function roleFor(
  employee: WeekEmployee | undefined,
  date: string,
  prefer = "",
): string {
  // The role chosen in the schedule (schedule_one_role), when the employee holds it that day.
  if (
    prefer !== "" &&
    employee?.roles.some(
      (r) => r.id === prefer && (r.dates ?? []).includes(date),
    ) === true
  ) {
    return prefer;
  }
  const only = onlyRole(employee);
  if (only !== undefined) {
    return only.id;
  }
  const suggested = employee?.suggested_roles?.find((s) => s.date === date);
  return employee?.roles.some((r) => r.id === suggested?.role_id) === true
    ? (suggested?.role_id ?? "")
    : "";
}

/**
 * What the shift would be worth by the role's pay, with payroll.view: hours × the hourly rate, the
 * rate per shift, "In the salary" or "No pay"; nothing without it. See docs/web/schedule.md#actions.
 */
function worthPreview(
  role: WeekEmployee["roles"][number] | undefined,
  from: string,
  to: string,
  money: Money,
  t: Dictionary,
  locale: string,
): string | undefined {
  const pay = role?.pay;
  if (pay === undefined || pay.hourly_rate !== undefined) {
    return costPreview(from, to, role?.hourly_rate, money, t, locale);
  }
  if (pay.shift_rate !== undefined) {
    return fill(t.schedule.perShift, { amount: money(pay.shift_rate) });
  }
  return pay.salary !== undefined ? t.schedule.inTheSalary : t.schedule.noPay;
}

/**
 * Assigning: the role filled in when there is one and the time from the point's hours for that
 * day, both editable. A refusal names what is in the way, and Assign stays disabled until the
 * role or the time changes. From a week with no shifts there is no cell to start from, so the
 * employee and the day are chosen in the dialog (`choose`). See docs/web/schedule.md#actions.
 */
function Assign({
  orgId,
  pointId,
  pointName,
  timezone,
  employee: given,
  day: givenDay,
  choose,
  prefer = "",
  onClose,
}: {
  orgId: string;
  pointId: string;
  pointName: string;
  timezone: string;
  employee?: WeekEmployee;
  day: WeekDay;
  // The employees and days to choose from, when the dialog does not start from a cell.
  choose?: { employees: WeekEmployee[]; days: WeekDay[] };
  // The role chosen in the schedule, filled in where the employee holds it that day.
  prefer?: string;
  onClose: () => void;
}) {
  const t = useT();
  const locale = useLocale();
  const money = useMoney();
  const changed = useScheduleChange(orgId, pointId);
  const formId = useId();
  const [employeeId, setEmployeeId] = useState(given?.id ?? "");
  const [date, setDate] = useState(givenDay.date);
  const employee =
    choose === undefined
      ? given
      : choose.employees.find((e) => e.id === employeeId);
  const day =
    choose === undefined
      ? givenDay
      : (choose.days.find((d) => d.date === date) ?? givenDay);
  const only = onlyRole(employee);
  const [roleId, setRoleId] = useState(roleFor(employee, day.date, prefer));
  const [from, setFrom] = useState(day.hours?.open ?? "");
  const [to, setTo] = useState(day.hours?.close ?? "");
  const assign = useMutation({
    mutationFn: async () => {
      if (employee === undefined) {
        throw new Error("no employee chosen");
      }
      const { data, error, response } = await client.POST(
        "/v1/orgs/{org_id}/points/{point_id}/shifts/{date}/assignments",
        {
          params: {
            path: { org_id: orgId, point_id: pointId, date: day.date },
          },
          body: {
            employee_id: employee.id,
            ...(roleId !== "" && { role_id: roleId }),
            from,
            to,
          },
        },
      );
      if (data !== undefined) {
        return data;
      }
      // A conflict, or a role or time the day does not allow, is what is in the way.
      const code =
        typeof error === "object" && error !== null && "code" in error
          ? error.code
          : undefined;
      if (
        response.status === 409 ||
        code === "shift_role" ||
        code === "shift_time"
      ) {
        throw new Refused(assignRefusal(error, t, locale));
      }
      return refused(response, error);
    },
    onSuccess: async () => {
      await changed();
      onClose();
    },
  });
  const blocked =
    assign.error instanceof Refused ? assign.error.inTheWay : null;
  const edited = (f: () => void) => {
    f();
    // A new role or time is asked again.
    assign.reset();
  };
  const timeError = blocked !== null ? " " : undefined;
  const preview = worthPreview(
    employee?.roles.find((r) => r.id === roleId),
    from,
    to,
    money,
    t,
    locale,
  );
  // Another employee starts from their only role; another day from its hours.
  const chooseEmployee = (id: string) =>
    edited(() => {
      setEmployeeId(id);
      setRoleId(
        roleFor(
          choose?.employees.find((e) => e.id === id),
          day.date,
          prefer,
        ),
      );
    });
  const chooseDay = (value: string) =>
    edited(() => {
      const next = choose?.days.find((d) => d.date === value);
      setDate(value);
      setFrom(next?.hours?.open ?? "");
      setTo(next?.hours?.close ?? "");
      // A role suggested for the new day is filled in; one chosen is kept otherwise.
      const suggested = roleFor(employee, value, prefer);
      if (suggested !== "") {
        setRoleId(suggested);
      }
    });
  return (
    <Modal
      title={t.schedule.assignTitle}
      context={
        choose === undefined && employee !== undefined
          ? `${employee.name} · ${dayLabel(day.date, locale)} · ${pointName}`
          : pointName
      }
      onClose={onClose}
      footer={
        <>
          <Button onClick={onClose}>{t.schedule.cancel}</Button>
          <Button
            variant="primary"
            type="submit"
            form={formId}
            disabled={
              assign.isPending ||
              blocked !== null ||
              employee === undefined ||
              roleId === "" ||
              from === "" ||
              to === ""
            }
          >
            {t.schedule.assign}
          </Button>
        </>
      }
    >
      <form
        id={formId}
        className="flex flex-col gap-4"
        onSubmit={(e) => {
          e.preventDefault();
          assign.mutate();
        }}
      >
        {choose !== undefined && (
          <div className="grid grid-cols-2 gap-4">
            <div className="flex flex-col gap-1">
              <label
                htmlFor={`${formId}-employee`}
                className="text-body-strong text-text-primary"
              >
                {t.schedule.employee}
              </label>
              <Select
                id={`${formId}-employee`}
                required
                value={employeeId}
                onChange={(e) => chooseEmployee(e.target.value)}
                placeholder={t.schedule.chooseEmployee}
              >
                {choose.employees.map((e) => (
                  <option key={e.id} value={e.id}>
                    {e.name}
                  </option>
                ))}
              </Select>
            </div>
            <div className="flex flex-col gap-1">
              <label
                htmlFor={`${formId}-day`}
                className="text-body-strong text-text-primary"
              >
                {t.schedule.day}
              </label>
              <Select
                id={`${formId}-day`}
                required
                value={date}
                onChange={(e) => chooseDay(e.target.value)}
              >
                {choose.days.map((d) => (
                  <option key={d.date} value={d.date}>
                    {dayLabel(d.date, locale)}
                  </option>
                ))}
              </Select>
            </div>
          </div>
        )}
        {employee === undefined ? null : only !== undefined ? (
          <Input
            label={t.schedule.role}
            locked
            value={roleLabel(only, money, t)}
            hint={t.schedule.onlyRole}
          />
        ) : (
          <div className="flex flex-col gap-1">
            <label
              htmlFor={`${formId}-role`}
              className="text-body-strong text-text-primary"
            >
              {t.schedule.role}
            </label>
            <Select
              id={`${formId}-role`}
              required
              value={roleId}
              onChange={(e) => edited(() => setRoleId(e.target.value))}
              placeholder={t.schedule.chooseRole}
            >
              {employee.roles.map((r) => (
                <option key={r.id} value={r.id}>
                  {roleLabel(r, money, t)}
                </option>
              ))}
            </Select>
            <span className="text-caption text-text-muted">
              {t.schedule.rolesHint}
            </span>
          </div>
        )}
        <div className="flex flex-col gap-1">
          <div className="grid grid-cols-2 gap-4">
            <Input
              label={t.schedule.from}
              type="time"
              required
              value={from}
              error={timeError}
              onChange={(e) => edited(() => setFrom(e.target.value))}
            />
            <Input
              label={t.schedule.to}
              type="time"
              required
              value={to}
              error={timeError}
              onChange={(e) => edited(() => setTo(e.target.value))}
            />
          </div>
          <span className="text-caption text-text-muted">
            {fill(t.schedule.hintMidnight, {
              hint: fill(
                day.hours === undefined
                  ? t.schedule.hintClosed
                  : t.schedule.hintHours,
                { weekday: t.schedule.weekdaysOn[weekdayOf(day.date)] },
              ),
              timezone,
            })}
          </span>
        </div>
        {preview !== undefined && (
          <p className="text-body text-text-primary tabular-nums">{preview}</p>
        )}
        {blocked !== null && (
          <Banner tone="error" title={blocked.title}>
            {blocked.text !== undefined && <p>{blocked.text}</p>}
          </Banner>
        )}
        {assign.isError && blocked === null && (
          <Banner tone="error">{message(assign.error)}</Banner>
        )}
      </form>
    </Modal>
  );
}

type Happened = "planned" | "late" | "missed" | "agreement";

function happenedOf(a: WeekAssignment): Happened {
  if (a.status === "missed") {
    return "missed";
  }
  if (a.late || a.left_early) {
    return "late";
  }
  if (a.actual_from !== undefined || a.actual_to !== undefined) {
    return "agreement";
  }
  return "planned";
}

/** One answer to "What happened": a radio with its label, and what it asks for under it. */
function Choice({
  name,
  value,
  current,
  label,
  help,
  onChoose,
  children,
}: {
  name: string;
  value: Happened;
  current: Happened;
  label: string;
  help?: string;
  onChoose: (h: Happened) => void;
  children?: ReactNode;
}) {
  const on = current === value;
  return (
    <div
      className={`flex flex-col gap-3 rounded-small-card border px-4 py-3 ${
        on ? "border-accent-default bg-accent-subtle" : "border-border-default"
      }`}
    >
      <label className="flex items-start gap-3">
        <input
          type="radio"
          name={name}
          checked={on}
          onChange={() => onChoose(value)}
          className="mt-0.5 h-4 w-4 accent-accent-default"
        />
        <span className="flex flex-col">
          <span className="text-body text-text-primary">{label}</span>
          {help !== undefined && (
            <span className="text-caption text-text-muted">{help}</span>
          )}
        </span>
      </label>
      {on && children}
    </div>
  );
}

const time =
  "h-9 w-28 rounded-control border border-border-control bg-bg-canvas px-2 text-center text-body text-text-primary focus:border-accent-default focus:ring-2 focus:ring-accent-border focus:outline-none disabled:bg-bg-subtle disabled:text-text-muted";

/**
 * Recording what happened, on the day of the shift or later: as planned; came late or left early,
 * with the actual time, both on one assignment if need be; did not come; or the time changed by
 * agreement, with no fault. See docs/web/schedule.md#actions.
 */
function RecordShift({
  orgId,
  pointId,
  pointName,
  timezone,
  employee,
  assignment: a,
  role,
  onClose,
}: {
  orgId: string;
  pointId: string;
  pointName: string;
  timezone: string;
  employee: string;
  assignment: WeekAssignment;
  // The shift's role with its pay, when the week carries it (payroll.view): what the shift is
  // worth is previewed from the times being recorded.
  role?: WeekEmployee["roles"][number];
  onClose: () => void;
}) {
  const t = useT();
  const locale = useLocale();
  const money = useMoney();
  const changed = useScheduleChange(orgId, pointId);
  const formId = useId();
  const plannedFrom = clock(a.planned_from, timezone);
  const plannedTo = clock(a.planned_to, timezone);
  const [happened, setHappened] = useState<Happened>(happenedOf(a));
  const [late, setLate] = useState(a.late);
  const [leftEarly, setLeftEarly] = useState(a.left_early);
  const [from, setFrom] = useState(
    clock(a.actual_from ?? a.planned_from, timezone),
  );
  const [to, setTo] = useState(clock(a.actual_to ?? a.planned_to, timezone));
  const record = useMutation({
    mutationFn: async () => {
      const form =
        happened === "planned"
          ? { from: plannedFrom, to: plannedTo, late: false, leftEarly: false }
          : happened === "late"
            ? {
                from: late ? from : plannedFrom,
                to: leftEarly ? to : plannedTo,
                late,
                leftEarly,
              }
            : { from, to, late: false, leftEarly: false };
      const { data, error, response } = await client.PUT(
        "/v1/orgs/{org_id}/points/{point_id}/assignments/{assignment_id}/record",
        {
          params: {
            path: { org_id: orgId, point_id: pointId, assignment_id: a.id },
          },
          body: shiftRecord(a, timezone, {
            missed: happened === "missed",
            ...form,
          }),
        },
      );
      return data ?? refused(response, error);
    },
    onSuccess: async () => {
      await changed();
      onClose();
    },
  });
  const radio = `${formId}-happened`;
  const incomplete = happened === "late" && !late && !leftEarly;
  const worked =
    happened === "planned"
      ? { from: plannedFrom, to: plannedTo }
      : happened === "late"
        ? { from: late ? from : plannedFrom, to: leftEarly ? to : plannedTo }
        : { from, to };
  // An incomplete answer (late or left early with neither ticked) previews nothing.
  const preview =
    role === undefined || incomplete
      ? undefined
      : recordPreview(
          role,
          happened === "missed",
          worked.from,
          worked.to,
          money,
          t,
        );
  return (
    <Modal
      title={`${employee} · ${dayLabel(a.date, locale)}`}
      context={`${a.role_name} · ${pointName} · ${fill(t.schedule.planned, { hours: `${plannedFrom}–${plannedTo}` })}`}
      onClose={onClose}
      footer={
        <>
          <Button onClick={onClose}>{t.schedule.cancel}</Button>
          <Button
            variant="primary"
            type="submit"
            form={formId}
            disabled={record.isPending || incomplete}
          >
            {t.schedule.save}
          </Button>
        </>
      }
    >
      <form
        id={formId}
        className="flex flex-col gap-3"
        onSubmit={(e) => {
          e.preventDefault();
          record.mutate();
        }}
      >
        <fieldset className="flex flex-col gap-3">
          <legend className="mb-2 text-body-strong text-text-primary">
            {t.schedule.whatHappened}
          </legend>
          <Choice
            name={radio}
            value="planned"
            current={happened}
            label={t.schedule.asPlanned}
            onChoose={setHappened}
          />
          <Choice
            name={radio}
            value="late"
            current={happened}
            label={t.schedule.lateOrLeftEarly}
            onChoose={setHappened}
          >
            <div className="flex flex-col gap-2 pl-7">
              <div className="flex items-center justify-between gap-3">
                <label className="flex items-center gap-2 text-body text-text-primary">
                  <input
                    type="checkbox"
                    checked={late}
                    onChange={(e) => setLate(e.target.checked)}
                    className="h-4 w-4 accent-accent-default"
                  />
                  {t.schedule.lateCameAt}
                </label>
                <input
                  aria-label={t.schedule.cameAt}
                  type="time"
                  className={time}
                  disabled={!late}
                  value={from}
                  onChange={(e) => setFrom(e.target.value)}
                />
              </div>
              <div className="flex items-center justify-between gap-3">
                <label className="flex items-center gap-2 text-body text-text-primary">
                  <input
                    type="checkbox"
                    checked={leftEarly}
                    onChange={(e) => setLeftEarly(e.target.checked)}
                    className="h-4 w-4 accent-accent-default"
                  />
                  {t.schedule.leftEarlyAt}
                </label>
                <input
                  aria-label={t.schedule.leftAt}
                  type="time"
                  className={time}
                  disabled={!leftEarly}
                  value={to}
                  onChange={(e) => setTo(e.target.value)}
                />
              </div>
            </div>
          </Choice>
          <Choice
            name={radio}
            value="missed"
            current={happened}
            label={t.schedule.didNotCome}
            onChoose={setHappened}
          />
          <Choice
            name={radio}
            value="agreement"
            current={happened}
            label={t.schedule.byAgreement}
            help={t.schedule.byAgreementHelp}
            onChoose={setHappened}
          >
            <div className="flex items-center gap-3 pl-7">
              <input
                aria-label={t.schedule.from}
                type="time"
                className={time}
                value={from}
                onChange={(e) => setFrom(e.target.value)}
              />
              <span className="text-text-muted">–</span>
              <input
                aria-label={t.schedule.to}
                type="time"
                className={time}
                value={to}
                onChange={(e) => setTo(e.target.value)}
              />
            </div>
          </Choice>
        </fieldset>
        {preview !== undefined && (
          <p className="rounded-small-card border border-border-default bg-bg-subtle px-4 py-3 text-body text-text-primary tabular-nums">
            {preview}
          </p>
        )}
        <p className="text-caption text-text-muted">{t.schedule.startedNote}</p>
        {record.isError && (
          <Banner tone="error">{message(record.error)}</Banner>
        )}
      </form>
    </Modal>
  );
}

/**
 * A shift that has not started: removed before it starts, the audit log keeping it. With the
 * schedule's details (`change`) its times are changed in one step too, to a start still to come,
 * and a refusal names what is in the way as assigning does. What happened is recorded from the day
 * of the shift. See docs/web/schedule.md#actions.
 */
function FutureShift({
  orgId,
  pointId,
  pointName,
  timezone,
  employee,
  assignment: a,
  change,
  rate,
  onRecord,
  onClose,
}: {
  orgId: string;
  pointId: string;
  pointName: string;
  timezone: string;
  employee: string;
  assignment: WeekAssignment;
  change: boolean;
  // The employee's rate of the role, when the week carries it: the new times' cost is previewed.
  rate?: string;
  // Today's shift, not started yet, can already be recorded.
  onRecord?: () => void;
  onClose: () => void;
}) {
  const t = useT();
  const locale = useLocale();
  const changed = useScheduleChange(orgId, pointId);
  const formId = useId();
  const [from, setFrom] = useState(clock(a.planned_from, timezone));
  const [to, setTo] = useState(clock(a.planned_to, timezone));
  const save = useMutation({
    mutationFn: async () => {
      const { data, error, response } = await client.PUT(
        "/v1/orgs/{org_id}/points/{point_id}/assignments/{assignment_id}/times",
        {
          params: {
            path: { org_id: orgId, point_id: pointId, assignment_id: a.id },
          },
          body: { from, to },
        },
      );
      if (data !== undefined) {
        return data;
      }
      // What stands in the way is named as when assigning; the shift stays as it was.
      const code =
        typeof error === "object" && error !== null && "code" in error
          ? error.code
          : undefined;
      if (
        response.status === 409 ||
        code === "shift_role" ||
        code === "shift_time"
      ) {
        throw new Refused(assignRefusal(error, t, locale));
      }
      return refused(response, error);
    },
    onSuccess: async () => {
      await changed();
      onClose();
    },
  });
  const blocked = save.error instanceof Refused ? save.error.inTheWay : null;
  const edited = (f: () => void) => {
    f();
    // New times are asked again.
    save.reset();
  };
  const remove = useMutation({
    mutationFn: async () => {
      const { error, response } = await client.DELETE(
        "/v1/orgs/{org_id}/points/{point_id}/assignments/{assignment_id}",
        {
          params: {
            path: { org_id: orgId, point_id: pointId, assignment_id: a.id },
          },
        },
      );
      if (!response.ok) {
        if (
          typeof error === "object" &&
          error !== null &&
          "code" in error &&
          error.code === "shift_started"
        ) {
          throw new Error(t.schedule.shiftStarted);
        }
        refused(response, error);
      }
    },
    onSuccess: async () => {
      await changed();
      onClose();
    },
  });
  const start = clock(a.planned_from, timezone);
  const day = dayLabel(a.date, locale);
  const unchanged = from === start && to === clock(a.planned_to, timezone);
  const money = useMoney();
  const preview = change
    ? costPreview(from, to, rate, money, t, locale)
    : undefined;
  const timeError = blocked !== null ? " " : undefined;
  return (
    <Modal
      kind="confirm"
      title={`${employee} · ${day}`}
      context={`${a.role_name} · ${pointName} · ${fill(t.schedule.planned, { hours: `${start}–${clock(a.planned_to, timezone)}` })}`}
      onClose={onClose}
      footer={
        change ? (
          <>
            <Button
              variant="danger-outline"
              disabled={remove.isPending || save.isPending}
              onClick={() => remove.mutate()}
            >
              {t.schedule.removeShift}
            </Button>
            <Button
              variant="primary"
              type="submit"
              form={formId}
              disabled={
                save.isPending ||
                remove.isPending ||
                blocked !== null ||
                unchanged ||
                from === "" ||
                to === ""
              }
            >
              {t.schedule.save}
            </Button>
          </>
        ) : (
          <>
            <Button onClick={onClose}>{t.schedule.cancel}</Button>
            <Button
              variant="danger-outline"
              disabled={remove.isPending}
              onClick={() => remove.mutate()}
            >
              {t.schedule.removeShift}
            </Button>
          </>
        )
      }
    >
      <div className="flex flex-col gap-3">
        {change && (
          <form
            id={formId}
            onSubmit={(e) => {
              e.preventDefault();
              save.mutate();
            }}
          >
            <div className="grid grid-cols-2 gap-4">
              <Input
                label={t.schedule.from}
                type="time"
                required
                value={from}
                error={timeError}
                onChange={(e) => edited(() => setFrom(e.target.value))}
              />
              <Input
                label={t.schedule.to}
                type="time"
                required
                value={to}
                error={timeError}
                onChange={(e) => edited(() => setTo(e.target.value))}
              />
            </div>
          </form>
        )}
        {preview !== undefined && (
          <p className="text-body text-text-primary tabular-nums">{preview}</p>
        )}
        <p className="text-caption text-text-muted">
          {fill(
            change ? t.schedule.possibleUntilChange : t.schedule.possibleUntil,
            { time: start, day },
          )}
        </p>
        <p className="rounded-small-card border border-border-default bg-bg-subtle px-3 py-2 text-caption text-text-secondary">
          {t.schedule.recordedFromDay}
        </p>
        {onRecord !== undefined && (
          <button
            type="button"
            className="self-start text-small text-accent-text hover:underline"
            onClick={onRecord}
          >
            {t.schedule.recordWhatHappened}
          </button>
        )}
        {blocked !== null && (
          <Banner tone="error" title={blocked.title}>
            {blocked.text !== undefined && <p>{blocked.text}</p>}
          </Banner>
        )}
        {save.isError && blocked === null && (
          <Banner tone="error">{message(save.error)}</Banner>
        )}
        {remove.isError && (
          <Banner tone="error">{message(remove.error)}</Banner>
        )}
      </div>
    </Modal>
  );
}

// ---------------------------------------------------------------------------------------------
// The week

/** The roles of a week's rows, once each, by name: what the choice of one role offers. */
function rolesToChoose(lists: { id: string; name: string }[][]) {
  const seen = new Map<string, string>();
  for (const r of lists.flat()) {
    if (!seen.has(r.id)) {
      seen.set(r.id, r.name);
    }
  }
  return [...seen]
    .map(([id, name]) => ({ id, name }))
    .sort((a, b) => a.name.localeCompare(b.name));
}

/** The query of a schedule's address: its week unless this one, and its role when one is chosen. */
function scheduleQuery(week: string, thisWeek: string, role: string): string {
  const q = new URLSearchParams({
    ...(week !== thisWeek && { week }),
    ...(role !== "" && { role }),
  }).toString();
  return q === "" ? "" : `?${q}`;
}

/**
 * The choice of a point and of the week, at the top of the schedule. "All points" (value "") comes
 * first; with one point to choose from there is no choice of a point.
 */
function Switcher({
  points,
  value,
  onPoint,
  week,
  thisWeek,
  today,
  goTo,
  goToDay,
  roles,
  role = "",
  onRole,
}: {
  points: SchedulePoint[];
  value: string;
  onPoint: (pointId: string) => void;
  week: string;
  thisWeek: string;
  // Today on the page's clock: the calendar marks it and Today goes to it.
  today: string;
  goTo: (monday: string) => void;
  // A day chosen in the calendar: its week opens, and on a phone the day is chosen in the strip.
  goToDay: (day: string) => void;
  // With schedule_one_role: the roles to choose from, "All roles" ("") first.
  roles?: { id: string; name: string }[];
  role?: string;
  onRole?: (roleId: string) => void;
}) {
  const t = useT();
  const locale = useLocale();
  return (
    // On a phone the point, the role and the week stand in one row, as the mock-ups show.
    <div
      className={`flex flex-wrap items-center gap-3 max-md:grid ${roles === undefined ? "max-md:grid-cols-2" : "max-md:grid-cols-3"}`}
    >
      {roles !== undefined && (
        <Select
          aria-label={t.schedule.role}
          className="md:w-48 max-md:order-2"
          value={role}
          onChange={(e) => onRole?.(e.target.value)}
        >
          <option value="">{t.schedule.allRoles}</option>
          {roles.map((r) => (
            <option key={r.id} value={r.id}>
              {r.name}
            </option>
          ))}
        </Select>
      )}
      {points.length > 1 && (
        <Select
          aria-label={t.schedule.point}
          className="md:w-48 max-md:order-1"
          value={value}
          onChange={(e) => onPoint(e.target.value)}
        >
          <option value="">{t.schedule.allPoints}</option>
          {points.map((p) => (
            <option key={p.id} value={p.id}>
              {p.name}
            </option>
          ))}
        </Select>
      )}
      <div className="relative flex h-10 items-center justify-between gap-2 rounded-control border border-border-control bg-bg-canvas px-2 max-md:order-3">
        <button
          type="button"
          aria-label={t.schedule.previousWeek}
          className="rounded-control p-1 text-text-secondary hover:bg-bg-muted"
          onClick={() => goTo(addDays(week, -7))}
        >
          <Icon icon={ChevronLeft} />
        </button>
        <WeekPicker
          week={week}
          label={weekLabel(week, locale)}
          today={today}
          onChoose={goToDay}
        />
        <button
          type="button"
          aria-label={t.schedule.nextWeek}
          className="rounded-control p-1 text-text-secondary hover:bg-bg-muted"
          onClick={() => goTo(addDays(week, 7))}
        >
          <Icon icon={ChevronRight} />
        </button>
      </div>
      {week !== thisWeek && (
        <Button onClick={() => goTo(thisWeek)}>{t.schedule.thisWeek}</Button>
      )}
    </div>
  );
}

type Open =
  | { kind: "assign"; employee: WeekEmployee; day: WeekDay }
  // From a week with no shifts: the employee and the day are chosen in the dialog.
  | { kind: "choose"; day: string }
  | { kind: "shift"; assignment: WeekAssignment }
  | { kind: "record"; assignment: WeekAssignment }
  | null;

/**
 * `/orgs/{org_id}/points/{point_id}/schedule` from the mock-ups: the week as a grid on a desktop
 * and a day at a time on a phone, on the point's clock. A closed day is shaded but can be
 * assigned; an absence fills its cells and blocks them; today is in the accent colour. No shift
 * shows an amount and no day a total; with payroll.view the pay shows under the names and the
 * dialogs preview what a shift is worth. With the schedule's details (`details`, the
 * schedule_details feature) a future shift's times change in one step and a week with no shifts
 * offers "+ Assign". With `pinned` (the schedule_pinned_days feature) the days stay in view while
 * the employees scroll. The choice of a point offers "All points" first. See
 * docs/web/schedule.md.
 */
export function DesignSchedule({
  details = false,
  pinned = false,
  oneRole = false,
}: {
  details?: boolean;
  pinned?: boolean;
  // With schedule_one_role a choice of role stands beside the choice of point.
  oneRole?: boolean;
}) {
  const { orgId = "", pointId = "" } = useParams();
  const navigate = useNavigate();
  const [search, setSearch] = useSearchParams();
  const t = useT();
  const access = useAccess(orgId);
  const points = useSchedulePoints(orgId);
  const point = points.data?.find((p) => p.id === pointId);
  const timezone = point?.timezone ?? browserTimezone();
  const today = todayIn(timezone);
  const thisWeek = mondayOf(today);
  const asked = search.get("week");
  const week =
    asked !== null && /^\d{4}-\d{2}-\d{2}$/.test(asked)
      ? mondayOf(asked)
      : thisWeek;
  const grid = useWeek(orgId, pointId, week, points.data !== undefined);
  const role = oneRole ? (search.get("role") ?? "") : "";
  const money = useMoney();
  const [open, setOpen] = useState<Open>(null);
  // The phone shows one day: today in this week, else the week's Monday.
  const [chosen, setChosen] = useState<string | null>(null);

  const rights =
    access.data === undefined ? [] : rightsAt(access.data, pointId);
  const edit = holds(rights, "shifts", true);
  const choice = points.data ?? [];
  const goTo = (monday: string) => {
    setOpen(null);
    setChosen(null);
    setSearch(new URLSearchParams(scheduleQuery(monday, thisWeek, role)));
  };
  const goToDay = (day: string) => {
    goTo(mondayOf(day));
    setChosen(day);
  };
  const setRole = (id: string) => {
    setOpen(null);
    setSearch(new URLSearchParams(scheduleQuery(week, thisWeek, id)));
  };
  const week0 = grid.data;
  // With one role chosen only the employees holding it stay, with all their shifts.
  const data =
    week0 === undefined || role === ""
      ? week0
      : {
          ...week0,
          employees: week0.employees.filter((e) =>
            e.roles.some((r) => r.id === role),
          ),
        };
  const name = data?.name ?? point?.name ?? "";
  const phoneDay =
    chosen ?? (today >= week && today <= addDays(week, 6) ? today : week);
  const employeeName = (id: string) =>
    data?.employees.find((e) => e.id === id)?.name ?? "";
  // A shift not started yet may be removed; from its day what happened is recorded.
  const openShift = (a: WeekAssignment) => {
    if (!edit) {
      return undefined;
    }
    return () =>
      setOpen(
        Date.parse(a.planned_from) > Date.now()
          ? { kind: "shift", assignment: a }
          : { kind: "record", assignment: a },
      );
  };

  if (points.isError) {
    return (
      <ErrorPanel
        title={t.schedule.scheduleLoadFailed}
        onRetry={() => void points.refetch()}
      />
    );
  }

  const switcher = (
    <Switcher
      points={choice}
      value={pointId}
      onPoint={(id) =>
        void navigate(
          `${id === "" ? `/orgs/${orgId}/schedule` : scheduleAddress(orgId, id)}${scheduleQuery(week, thisWeek, role)}`,
        )
      }
      week={week}
      thisWeek={thisWeek}
      today={today}
      goTo={goTo}
      goToDay={goToDay}
      roles={
        oneRole
          ? rolesToChoose((week0?.employees ?? []).map((e) => e.roles))
          : undefined
      }
      role={role}
      onRole={setRole}
    />
  );

  let body: ReactNode;
  if (grid.isError) {
    body = (
      <ErrorPanel
        title={t.schedule.weekLoadFailed}
        onRetry={() => void grid.refetch()}
      />
    );
  } else if (data === undefined) {
    body = <SkeletonRows rows={5} />;
  } else if (data.employees.length === 0 && role !== "") {
    body = (
      <EmptyState
        title={t.schedule.nobodyRoleTitle}
        help={t.schedule.nobodyRoleHelp}
        action={
          <Button onClick={() => setRole("")}>{t.schedule.allRoles}</Button>
        }
      />
    );
  } else if (data.employees.length === 0) {
    body = (
      <EmptyState title={t.schedule.nobodyTitle} help={t.schedule.nobodyHelp} />
    );
  } else {
    // A week with no shifts has no cell to start from: "+ Assign" chooses the employee and the day.
    const assignFrom = (day: string) =>
      edit && details && data.assignments.length === 0 ? (
        <Button
          variant="primary"
          onClick={() => setOpen({ kind: "choose", day })}
        >
          <Icon icon={Plus} />
          {t.schedule.assign}
        </Button>
      ) : undefined;
    body = (
      <>
        <div className="max-md:hidden">
          {data.assignments.length === 0 && (
            <div className="mb-4">
              <EmptyState
                title={t.schedule.noShiftsWeek}
                help={fill(t.schedule.noShiftsHelp, { name })}
                action={assignFrom(phoneDay)}
              />
            </div>
          )}
          <WeekGrid
            data={data}
            today={today}
            timezone={timezone}
            money={money}
            edit={edit}
            details={details}
            pinned={pinned}
            dim={role}
            openShift={openShift}
            onAssign={(employee, day) =>
              setOpen({ kind: "assign", employee, day })
            }
          />
          <p className="mt-3 text-caption text-text-muted">
            {t.schedule.closedDayNote}
          </p>
          {role !== "" && (
            <p className="mt-1 text-caption text-text-muted">
              {t.schedule.oneRoleNote}
            </p>
          )}
        </div>
        <div className="md:hidden">
          <DayView
            data={data}
            day={phoneDay}
            today={today}
            timezone={timezone}
            edit={edit}
            details={details}
            pinned={pinned}
            dim={role}
            name={name}
            emptyAction={assignFrom(phoneDay)}
            openShift={openShift}
            onChoose={setChosen}
            onAssign={(employee, day) =>
              setOpen({ kind: "assign", employee, day })
            }
          />
        </div>
      </>
    );
  }

  // The day "+ Assign" starts the dialog on.
  const startDay =
    open?.kind === "choose"
      ? (data?.days.find((d) => d.date === open.day) ?? data?.days[0])
      : undefined;

  return (
    <section>
      <div className="mb-6 flex flex-wrap items-start justify-between gap-4">
        <div className="flex flex-col gap-0.5">
          <h1 className="text-h1 text-text-primary">{t.menu.schedule}</h1>
          <p className="text-small text-text-secondary">
            {name !== "" && `${name} · `}
            {fill(t.schedule.subtitle, { timezone })}
          </p>
        </div>
        {switcher}
      </div>
      {body}
      {open?.kind === "assign" && (
        <Assign
          key={`${open.employee.id}/${open.day.date}`}
          orgId={orgId}
          pointId={pointId}
          pointName={name}
          timezone={timezone}
          employee={open.employee}
          day={open.day}
          prefer={role}
          onClose={() => setOpen(null)}
        />
      )}
      {open?.kind === "choose" &&
        data !== undefined &&
        startDay !== undefined && (
          <Assign
            orgId={orgId}
            pointId={pointId}
            pointName={name}
            timezone={timezone}
            day={startDay}
            choose={{ employees: data.employees, days: data.days }}
            prefer={role}
            onClose={() => setOpen(null)}
          />
        )}
      {open?.kind === "shift" && (
        <FutureShift
          orgId={orgId}
          pointId={pointId}
          pointName={name}
          timezone={timezone}
          employee={employeeName(open.assignment.employee_id)}
          assignment={open.assignment}
          change={details}
          rate={
            details
              ? data?.employees
                  .find((e) => e.id === open.assignment.employee_id)
                  ?.roles.find((r) => r.id === open.assignment.role_id)
                  ?.hourly_rate
              : undefined
          }
          onRecord={
            open.assignment.date <= today
              ? () => setOpen({ kind: "record", assignment: open.assignment })
              : undefined
          }
          onClose={() => setOpen(null)}
        />
      )}
      {open?.kind === "record" && (
        <RecordShift
          orgId={orgId}
          pointId={pointId}
          pointName={name}
          timezone={timezone}
          employee={employeeName(open.assignment.employee_id)}
          assignment={open.assignment}
          role={data?.employees
            .find((e) => e.id === open.assignment.employee_id)
            ?.roles.find((r) => r.id === open.assignment.role_id)}
          onClose={() => setOpen(null)}
        />
      )}
    </section>
  );
}

// The days pinned while the employees scroll (schedule_pinned_days), see
// docs/web/schedule.md#a-week-as-a-grid. On the desktop the grid reaches from where it starts to
// the bottom of the window, less the note under it, so whatever stands above it — the title, the
// point and the week, a banner, an empty state — stays in view and the employees scroll inside it;
// the row of days sticks to its top and the employee column to its left. A collapsed border does
// not move with a sticky cell, so the pinned cells draw their own lines.
const gridScroll = "min-h-80 overflow-y-auto";
// Written out whole, so that Tailwind finds the classes.
const pinnedHead =
  "sticky top-0 shadow-[inset_1px_-1px_0_var(--color-border-default)]";
const pinnedCorner =
  "sticky top-0 left-0 z-30 bg-bg-subtle shadow-[inset_-2px_0_0_var(--color-border-control),inset_0_-1px_0_var(--color-border-default)]";
// The column of employees stands out quietly and stays in place when the grid scrolls sideways,
// pinned or not: bg/subtle with a 2 px border/control line on its right (docs/web/schedule.md).
const nameCorner =
  "sticky left-0 z-30 bg-bg-subtle shadow-[inset_-2px_0_0_var(--color-border-control)]";
const nameColumn =
  "sticky left-0 z-10 bg-bg-subtle shadow-[inset_-2px_0_0_var(--color-border-control)]";
// On a phone the strip of days sticks to the top of the window and the day scrolls under it.
const pinnedStrip = "sticky top-0 z-10 -mx-5 bg-bg-canvas px-5 py-2";
// The room kept under the grid for its note and the page's bottom padding.
const belowGrid = 64;

/**
 * The height that brings a pinned grid to the bottom of the window from where it starts, kept as
 * the window or the content above the grid changes; none while it is not pinned.
 */
function useWindowHeight(on: boolean) {
  // A callback ref: the grid's element is state, so nothing reads a ref while rendering.
  const [element, setElement] = useState<HTMLDivElement | null>(null);
  const [height, setHeight] = useState<number | undefined>(undefined);
  useEffect(() => {
    if (!on || element === null) {
      return;
    }
    const measure = () => {
      const top = element.getBoundingClientRect().top + window.scrollY;
      setHeight(Math.max(0, Math.floor(window.innerHeight - top - belowGrid)));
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
  return { setElement, height: on ? height : undefined };
}

function WeekGrid({
  data,
  today,
  timezone,
  money,
  edit,
  details = false,
  pinned = false,
  dim = "",
  openShift,
  onAssign,
}: {
  data: PointWeek;
  today: string;
  timezone: string;
  money: Money;
  edit: boolean;
  // With one role chosen: its id; a shift under another role is paler.
  dim?: string;
  // With the schedule's details: rates under the names, events marked, an absence one block.
  details?: boolean;
  // With schedule_pinned_days: the employees scroll inside the grid under the pinned days.
  pinned?: boolean;
  openShift: (a: WeekAssignment) => (() => void) | undefined;
  onAssign: (employee: WeekEmployee, day: WeekDay) => void;
}) {
  const t = useT();
  const locale = useLocale();
  const { setElement, height } = useWindowHeight(pinned);
  // With the details an absence is one block across its days of the week: the cell of its first
  // day spans them, and the cells it covers are not drawn.
  const span = (employeeId: string, i: number): number => {
    const day = data.days[i]?.date ?? "";
    const { absence } = cellOf(data, employeeId, day);
    if (!details || absence === undefined) {
      return 1;
    }
    const previous = data.days[i - 1]?.date;
    if (previous !== undefined && previous >= absence.starts_on) {
      return 0;
    }
    return data.days.filter((d) => d.date >= day && d.date <= absence.ends_on)
      .length;
  };
  return (
    <div
      ref={setElement}
      style={height === undefined ? undefined : { maxHeight: height }}
      className={`overflow-x-auto rounded-card border border-border-default ${pinned ? gridScroll : ""}`}
    >
      <table className="w-full min-w-[960px] table-fixed border-collapse text-small">
        <thead className="bg-bg-subtle">
          <tr>
            <th
              scope="col"
              className={`w-44 border-b border-border-default px-4 py-3 text-left align-top text-caption font-semibold text-text-muted ${
                pinned ? pinnedCorner : nameCorner
              }`}
            >
              {t.schedule.employee}
            </th>
            {data.days.map((d) => {
              const isToday = d.date === today;
              return (
                <th
                  key={d.date}
                  scope="col"
                  aria-current={isToday ? "date" : undefined}
                  className={`border-b border-l border-border-default px-3 py-3 text-left align-top font-normal ${
                    // Today is tinted in the row of days, a closed today too.
                    isToday
                      ? "bg-accent-subtle"
                      : d.hours === undefined
                        ? "bg-status-closed-bg"
                        : pinned
                          ? "bg-bg-subtle"
                          : ""
                  } ${pinned ? `${pinnedHead} z-20` : ""}`}
                >
                  <span
                    className={`block text-body ${isToday ? "text-accent-text" : "text-text-primary"}`}
                  >
                    {date(d.date, { weekday: "short", day: "numeric" }, locale)}
                    {isToday && ` · ${t.schedule.today}`}
                  </span>
                  <span className="block text-caption text-text-secondary">
                    {hoursText(d, t)}
                  </span>
                  <span className="block text-caption text-text-muted">
                    {shiftText(d, timezone, t)}
                  </span>
                </th>
              );
            })}
          </tr>
        </thead>
        <tbody>
          {data.employees.map((e) => (
            <tr key={e.id} className="border-b border-border-default">
              <th
                scope="row"
                className={`px-4 py-2 text-left align-top font-normal ${nameColumn}`}
              >
                <span className="block text-body text-text-primary">
                  {e.name}
                </span>
                <span className="block text-caption text-text-muted">
                  {e.roles
                    .map((r) =>
                      details ? roleLabel(r, money, t, true) : r.name,
                    )
                    .join(" · ")}
                </span>
              </th>
              {data.days.map((d, i) => {
                const { absence } = cellOf(data, e.id, d.date);
                const cols = span(e.id, i);
                if (cols === 0) {
                  return null;
                }
                // A spanning block holds what lies on all its days.
                const covered = data.days.slice(i, i + cols).map((x) => x.date);
                const assignments = data.assignments.filter(
                  (a) => a.employee_id === e.id && covered.includes(a.date),
                );
                // Every event on the block's days, once each, with its time on the day it starts.
                const events = details
                  ? [
                      ...new Set(
                        covered.flatMap((x) =>
                          eventsOf(data, e.id, x, timezone),
                        ),
                      ),
                    ]
                  : [];
                return (
                  <td
                    key={d.date}
                    colSpan={cols > 1 ? cols : undefined}
                    className={`group border-l border-border-default p-1.5 align-top ${
                      cols !== 1
                        ? ""
                        : d.hours === undefined
                          ? "bg-status-closed-bg"
                          : d.date === today
                            ? "bg-accent-today"
                            : ""
                    }`}
                  >
                    <div className="flex flex-col gap-1">
                      {events.map((ev, n) => (
                        <EventMark
                          key={`${ev.starts_at}/${n}`}
                          event={ev}
                          day={
                            covered.includes(dayOf(ev.starts_at, timezone))
                              ? dayOf(ev.starts_at, timezone)
                              : d.date
                          }
                          timezone={timezone}
                        />
                      ))}
                      {absence !== undefined && (
                        <AbsenceBox absence={absence} details={details} />
                      )}
                      {assignments.map((a) => (
                        <ShiftCard
                          key={a.id}
                          a={a}
                          employee={e.name}
                          timezone={timezone}
                          today={a.date === today}
                          faded={dim !== "" && a.role_id !== dim}
                          onOpen={openShift(a)}
                        />
                      ))}
                      {/* Assign shows only while the pointer is over the cell or its button has
                          keyboard focus, empty cell or not, so a week stays readable; hidden, it
                          stays in the tab order. A cell with only an event is empty. See
                          docs/web/schedule.md#actions. */}
                      {edit && absence === undefined && (
                        <div className="opacity-0 group-hover:opacity-100 group-focus-within:opacity-100">
                          <AssignButton
                            label={fill(t.schedule.assignLabel, {
                              name: e.name,
                              day: dayLabel(d.date, locale),
                            })}
                            onClick={() => onAssign(e, d)}
                          />
                        </div>
                      )}
                    </div>
                  </td>
                );
              })}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

function DayView({
  data,
  day,
  today,
  timezone,
  edit,
  name,
  emptyAction,
  details = false,
  pinned = false,
  dim = "",
  openShift,
  onChoose,
  onAssign,
}: {
  data: PointWeek;
  day: string;
  today: string;
  timezone: string;
  edit: boolean;
  name: string;
  details?: boolean;
  // With schedule_pinned_days: the strip of days stays pinned at the top.
  pinned?: boolean;
  dim?: string;
  emptyAction?: ReactNode;
  openShift: (a: WeekAssignment) => (() => void) | undefined;
  onChoose: (day: string) => void;
  onAssign: (employee: WeekEmployee, day: WeekDay) => void;
}) {
  const t = useT();
  const locale = useLocale();
  const d = data.days.find((x) => x.date === day) ?? data.days[0];
  if (d === undefined) {
    return null;
  }
  const none = !data.assignments.some((a) => a.date === d.date);
  return (
    <div className="flex flex-col gap-4">
      <div
        role="tablist"
        aria-label={t.schedule.day}
        className={`grid grid-cols-7 gap-1 ${pinned ? pinnedStrip : ""}`}
      >
        {data.days.map((x) => {
          const on = x.date === d.date;
          const isToday = x.date === today;
          return (
            <button
              key={x.date}
              type="button"
              role="tab"
              aria-selected={on}
              aria-label={dayLabel(x.date, locale)}
              onClick={() => onChoose(x.date)}
              className={`flex flex-col items-center rounded-small-card py-1.5 ${
                on
                  ? "bg-accent-default text-bg-canvas"
                  : x.hours === undefined
                    ? `bg-status-closed-bg ${isToday ? "text-accent-text" : "text-text-secondary"}`
                    : isToday
                      ? "text-accent-text"
                      : "text-text-secondary"
              }`}
            >
              <span className="text-caption">
                {date(x.date, { weekday: "short" }, locale)}
              </span>
              <span className="text-h3">
                {date(x.date, { day: "numeric" }, locale)}
              </span>
            </button>
          );
        })}
      </div>
      <div className="flex flex-col gap-0.5 rounded-small-card border border-border-default bg-bg-subtle px-4 py-3">
        <span className="text-body-strong text-text-primary">
          {dayLabel(d.date, locale)}
          {d.date === today && ` · ${t.schedule.today}`}
        </span>
        <span className="text-caption text-text-secondary">
          {hoursText(d, t)} · {shiftText(d, timezone, t)} · {timezone}
        </span>
      </div>
      {none && (
        <EmptyState
          title={t.schedule.noShiftsDay}
          help={fill(t.schedule.noShiftsHelp, { name })}
          action={emptyAction}
        />
      )}
      <ul className="flex flex-col gap-4">
        {data.employees.map((e) => {
          const { absence, assignments } = cellOf(data, e.id, d.date);
          return (
            <li key={e.id} className="flex flex-col gap-2">
              <span className="text-body text-text-primary">{e.name}</span>
              {details &&
                eventsOf(data, e.id, d.date, timezone).map((ev, i) => (
                  <EventMark
                    key={`${ev.starts_at}/${i}`}
                    event={ev}
                    day={d.date}
                    timezone={timezone}
                  />
                ))}
              {absence !== undefined && (
                <AbsenceBox absence={absence} details={details} />
              )}
              {assignments.map((a) => (
                <ShiftCard
                  key={a.id}
                  a={a}
                  employee={e.name}
                  timezone={timezone}
                  faded={dim !== "" && a.role_id !== dim}
                  onOpen={openShift(a)}
                />
              ))}
              {edit && absence === undefined && (
                <AssignButton
                  wide
                  label={fill(t.schedule.assignLabel, {
                    name: e.name,
                    day: dayLabel(d.date, locale),
                  })}
                  onClick={() => onAssign(e, d)}
                />
              )}
            </li>
          );
        })}
      </ul>
    </div>
  );
}

// ---------------------------------------------------------------------------------------------
// The week of all points

type OpenShift =
  | { kind: "shift" | "record"; assignment: OrgWeekAssignment }
  | { kind: "assign"; employee: OrgWeekEmployee; date: string }
  // From a week with no shifts: the employee and the day are chosen in the dialog.
  | { kind: "choose"; date: string };

/** The seven days of the week from its Monday. */
function daysOf(monday: string): string[] {
  return Array.from({ length: 7 }, (_, i) => addDays(monday, i));
}

/** An employee's roles at every point, once each, as their row shows them. */
function rolesOf(e: OrgWeekEmployee) {
  const seen = new Set<string>();
  return e.points
    .flatMap((p) => p.roles)
    .filter((r) => {
      const fresh = !seen.has(r.id);
      seen.add(r.id);
      return fresh;
    });
}

/**
 * `/orgs/{org_id}/schedule`: the week of every point where the person
 * holds shifts in one list of employees, a grid on a desktop and a day at a time on a phone. Each
 * shift names its point and is on its point's clock, on the day it has there; events and today are
 * on the browser's clock; the days carry no hours and no span. With one point the point's own
 * schedule opens. A shift opens to be changed or recorded only with shifts.edit at its point, with
 * its point's endpoints. See docs/web/schedule.md#all-points.
 */
export function DesignAllPoints({
  details = false,
  pinned = false,
  oneRole = false,
}: {
  details?: boolean;
  pinned?: boolean;
  // With schedule_one_role a choice of role stands beside the choice of point.
  oneRole?: boolean;
}) {
  const { orgId = "" } = useParams();
  const navigate = useNavigate();
  const [search, setSearch] = useSearchParams();
  const t = useT();
  const access = useAccess(orgId);
  const points = useSchedulePoints(orgId);
  const timezone = browserTimezone();
  const today = todayIn(timezone);
  const thisWeek = mondayOf(today);
  const asked = search.get("week");
  const week =
    asked !== null && /^\d{4}-\d{2}-\d{2}$/.test(asked)
      ? mondayOf(asked)
      : thisWeek;
  const many = (points.data?.length ?? 0) > 1;
  const grid = useOrgWeek(orgId, week, timezone, many);
  const role = oneRole ? (search.get("role") ?? "") : "";
  const money = useMoney();
  const [open, setOpen] = useState<OpenShift | null>(null);
  const [chosen, setChosen] = useState<string | null>(null);

  const header = (switcher?: ReactNode) => (
    <div className="mb-6 flex flex-wrap items-start justify-between gap-4">
      <div className="flex flex-col gap-0.5">
        <h1 className="text-h1 text-text-primary">{t.menu.schedule}</h1>
        <p className="text-small text-text-secondary">
          {t.schedule.subtitleAll}
        </p>
      </div>
      {switcher}
    </div>
  );
  if (points.isError) {
    return (
      <section>
        {header()}
        <ErrorPanel
          title={t.schedule.pointsLoadFailed}
          onRetry={() => void points.refetch()}
        />
      </section>
    );
  }
  if (points.data === undefined) {
    return <SkeletonRows rows={3} />;
  }
  const only = points.data.length === 1 ? points.data[0] : undefined;
  if (only !== undefined) {
    return (
      <Navigate
        replace
        to={`${scheduleAddress(orgId, only.id)}${scheduleQuery(week, thisWeek, role)}`}
      />
    );
  }
  if (points.data.length === 0) {
    return (
      <section>
        {header()}
        <EmptyState
          title={t.schedule.noScheduleTitle}
          help={t.schedule.noScheduleHelp}
        />
      </section>
    );
  }

  const goTo = (monday: string) => {
    setOpen(null);
    setChosen(null);
    setSearch(new URLSearchParams(scheduleQuery(monday, thisWeek, role)));
  };
  const goToDay = (day: string) => {
    goTo(mondayOf(day));
    setChosen(day);
  };
  const setRole = (id: string) => {
    setOpen(null);
    setSearch(new URLSearchParams(scheduleQuery(week, thisWeek, id)));
  };
  const week0 = grid.data;
  const switcher = (
    <Switcher
      points={points.data}
      value=""
      onPoint={(id) =>
        void navigate(
          `${scheduleAddress(orgId, id)}${scheduleQuery(week, thisWeek, role)}`,
        )
      }
      week={week}
      thisWeek={thisWeek}
      today={today}
      goTo={goTo}
      goToDay={goToDay}
      roles={
        oneRole
          ? rolesToChoose(
              (week0?.employees ?? []).flatMap((e) =>
                e.points.map((p) => p.roles),
              ),
            )
          : undefined
      }
      role={role}
      onRole={setRole}
    />
  );
  // With one role chosen only the employees holding it at some point stay, with all their shifts.
  const data =
    week0 === undefined || role === ""
      ? week0
      : {
          ...week0,
          employees: week0.employees.filter((e) =>
            e.points.some((p) => p.roles.some((r) => r.id === role)),
          ),
        };
  const pointOf = (id: string) => data?.points.find((p) => p.id === id);
  // A shift opens only with shifts.edit at its point: not started yet, it is changed or removed;
  // from its start what happened is recorded.
  const openShift = (a: OrgWeekAssignment) => {
    if (
      access.data === undefined ||
      !holds(rightsAt(access.data, a.point_id), "shifts", true)
    ) {
      return undefined;
    }
    return () =>
      setOpen({
        kind: Date.parse(a.planned_from) > Date.now() ? "shift" : "record",
        assignment: a,
      });
  };
  const phoneDay =
    chosen ?? (today >= week && today <= addDays(week, 6) ? today : week);

  let body: ReactNode;
  if (grid.isError) {
    body = (
      <ErrorPanel
        title={t.schedule.weekLoadFailed}
        onRetry={() => void grid.refetch()}
      />
    );
  } else if (data === undefined) {
    body = <SkeletonRows rows={5} />;
  } else if (data.employees.length === 0 && role !== "") {
    body = (
      <EmptyState
        title={t.schedule.nobodyRoleTitle}
        help={t.schedule.nobodyRoleHelp}
        action={
          <Button onClick={() => setRole("")}>{t.schedule.allRoles}</Button>
        }
      />
    );
  } else if (data.employees.length === 0) {
    body = (
      <EmptyState title={t.schedule.nobodyTitle} help={t.schedule.nobodyHelp} />
    );
  } else {
    // "+ Assign" shows only where a point is left to offer; a week with no shifts offers its own.
    const anyOffer = data.employees.some((e) => e.days.length > 0);
    const assignFrom = (day: string) =>
      details && anyOffer && data.assignments.length === 0 ? (
        <Button
          variant="primary"
          onClick={() => setOpen({ kind: "choose", date: day })}
        >
          <Icon icon={Plus} />
          {t.schedule.assign}
        </Button>
      ) : undefined;
    const onAssign = (employee: OrgWeekEmployee, date: string) =>
      setOpen({ kind: "assign", employee, date });
    body = (
      <>
        <div className="max-md:hidden">
          {data.assignments.length === 0 && (
            <div className="mb-4">
              <EmptyState
                title={t.schedule.noShiftsWeek}
                help={t.schedule.noShiftsAll}
                action={assignFrom(phoneDay)}
              />
            </div>
          )}
          <AllWeekGrid
            data={data}
            week={week}
            today={today}
            timezone={timezone}
            money={money}
            details={details}
            pinned={pinned}
            dim={role}
            openShift={openShift}
            onAssign={onAssign}
          />
          <p className="mt-3 text-caption text-text-muted">
            {role === "" ? t.schedule.allPointsNote : t.schedule.oneRoleNote}
          </p>
        </div>
        <div className="md:hidden">
          <AllDayView
            data={data}
            week={week}
            day={phoneDay}
            today={today}
            timezone={timezone}
            details={details}
            pinned={pinned}
            dim={role}
            openShift={openShift}
            onAssign={onAssign}
            emptyAction={assignFrom(phoneDay)}
            onChoose={setChosen}
          />
        </div>
      </>
    );
  }

  const a =
    open?.kind === "shift" || open?.kind === "record"
      ? open.assignment
      : undefined;
  const point = a === undefined ? undefined : pointOf(a.point_id);
  const employee =
    a === undefined
      ? undefined
      : data?.employees.find((e) => e.id === a.employee_id);
  const shiftRole =
    a === undefined
      ? undefined
      : employee?.points
          .find((p) => p.point_id === a.point_id)
          ?.roles.find((r) => r.id === a.role_id);
  return (
    <section>
      {header(switcher)}
      {body}
      {open?.kind === "shift" && a !== undefined && point !== undefined && (
        <FutureShift
          orgId={orgId}
          pointId={point.id}
          pointName={point.name}
          timezone={point.timezone}
          employee={employee?.name ?? ""}
          assignment={a}
          change={details}
          rate={details ? shiftRole?.hourly_rate : undefined}
          onRecord={
            a.date <= todayIn(point.timezone)
              ? () => setOpen({ kind: "record", assignment: a })
              : undefined
          }
          onClose={() => setOpen(null)}
        />
      )}
      {open?.kind === "record" && a !== undefined && point !== undefined && (
        <RecordShift
          orgId={orgId}
          pointId={point.id}
          pointName={point.name}
          timezone={point.timezone}
          employee={employee?.name ?? ""}
          assignment={a}
          role={shiftRole}
          onClose={() => setOpen(null)}
        />
      )}
      {open?.kind === "assign" && data !== undefined && (
        <AssignAll
          key={`${open.employee.id}/${open.date}`}
          orgId={orgId}
          data={data}
          week={week}
          employee={open.employee}
          date={open.date}
          prefer={role}
          onClose={() => setOpen(null)}
        />
      )}
      {open?.kind === "choose" && data !== undefined && (
        <AssignAll
          key={`choose/${open.date}`}
          orgId={orgId}
          data={data}
          week={week}
          date={open.date}
          choose
          prefer={role}
          onClose={() => setOpen(null)}
        />
      )}
    </section>
  );
}

/**
 * The week of all points as a grid: the seven days with no hours, no span and no shading, today on
 * the browser's clock; a row for each employee with their roles; each shift with its point, on its
 * point's clock and on the day it has there; events on the browser's clock.
 */
function AllWeekGrid({
  data,
  week,
  today,
  timezone,
  money,
  details,
  pinned,
  dim = "",
  openShift,
  onAssign,
}: {
  data: OrgWeek;
  week: string;
  today: string;
  timezone: string;
  money: Money;
  details: boolean;
  pinned: boolean;
  // With one role chosen: its id; a shift under another role is paler.
  dim?: string;
  openShift: (a: OrgWeekAssignment) => (() => void) | undefined;
  onAssign: (employee: OrgWeekEmployee, date: string) => void;
}) {
  const t = useT();
  const locale = useLocale();
  const days = daysOf(week);
  const { setElement, height } = useWindowHeight(pinned);
  const pointOf = (id: string) => data.points.find((p) => p.id === id);
  // With the details an absence is one block across its days of the week, as on one point.
  const span = (employeeId: string, i: number): number => {
    const day = days[i] ?? "";
    const { absence } = cellOf(data, employeeId, day);
    if (!details || absence === undefined) {
      return 1;
    }
    const previous = days[i - 1];
    if (previous !== undefined && previous >= absence.starts_on) {
      return 0;
    }
    return days.filter((d) => d >= day && d <= absence.ends_on).length;
  };
  return (
    <div
      ref={setElement}
      style={height === undefined ? undefined : { maxHeight: height }}
      className={`overflow-x-auto rounded-card border border-border-default ${pinned ? gridScroll : ""}`}
    >
      <table className="w-full min-w-[960px] table-fixed border-collapse text-small">
        <thead className="bg-bg-subtle">
          <tr>
            <th
              scope="col"
              className={`w-44 border-b border-border-default px-4 py-3 text-left align-top text-caption font-semibold text-text-muted ${
                pinned ? pinnedCorner : nameCorner
              }`}
            >
              {t.schedule.employee}
            </th>
            {days.map((d) => {
              const isToday = d === today;
              return (
                <th
                  key={d}
                  scope="col"
                  aria-current={isToday ? "date" : undefined}
                  className={`border-b border-l border-border-default px-3 py-3 text-left align-top font-normal ${
                    isToday ? "bg-accent-subtle" : pinned ? "bg-bg-subtle" : ""
                  } ${pinned ? `${pinnedHead} z-20` : ""}`}
                >
                  <span
                    className={`block text-body ${isToday ? "text-accent-text" : "text-text-primary"}`}
                  >
                    {date(d, { weekday: "short", day: "numeric" }, locale)}
                    {isToday && ` · ${t.schedule.today}`}
                  </span>
                </th>
              );
            })}
          </tr>
        </thead>
        <tbody>
          {data.employees.map((e) => (
            <tr key={e.id} className="border-b border-border-default">
              <th
                scope="row"
                className={`px-4 py-2 text-left align-top font-normal ${nameColumn}`}
              >
                <span className="block text-body text-text-primary">
                  {e.name}
                </span>
                <span className="block text-caption text-text-muted">
                  {rolesOf(e)
                    .map((r) =>
                      details ? roleLabel(r, money, t, true) : r.name,
                    )
                    .join(" · ")}
                </span>
              </th>
              {days.map((d, i) => {
                const { absence } = cellOf(data, e.id, d);
                const cols = span(e.id, i);
                if (cols === 0) {
                  return null;
                }
                const covered = days.slice(i, i + cols);
                const assignments = data.assignments.filter(
                  (a) => a.employee_id === e.id && covered.includes(a.date),
                );
                // Events, as on one point, come with the schedule's details.
                const events = details
                  ? [
                      ...new Set(
                        covered.flatMap((x) =>
                          eventsOf(data, e.id, x, timezone),
                        ),
                      ),
                    ]
                  : [];
                return (
                  <td
                    key={d}
                    colSpan={cols > 1 ? cols : undefined}
                    className={`group border-l border-border-default p-1.5 align-top ${
                      cols === 1 && d === today ? "bg-accent-today" : ""
                    }`}
                  >
                    <div className="flex flex-col gap-1">
                      {events.map((ev, n) => (
                        <EventMark
                          key={`${ev.starts_at}/${n}`}
                          event={ev}
                          day={
                            covered.includes(dayOf(ev.starts_at, timezone))
                              ? dayOf(ev.starts_at, timezone)
                              : d
                          }
                          timezone={timezone}
                        />
                      ))}
                      {absence !== undefined && (
                        <AbsenceBox absence={absence} details={details} />
                      )}
                      {assignments.map((a) => {
                        const point = pointOf(a.point_id);
                        return (
                          <ShiftCard
                            key={a.id}
                            a={a}
                            employee={e.name}
                            timezone={point?.timezone ?? timezone}
                            point={point?.name ?? ""}
                            today={a.date === today}
                            faded={dim !== "" && a.role_id !== dim}
                            onOpen={openShift(a)}
                          />
                        );
                      })}
                      {/* As on one point, on hover or keyboard focus — only where a point is left
                          to offer. */}
                      {e.days.some((x) => x.date === d) && (
                        <div className="opacity-0 group-hover:opacity-100 group-focus-within:opacity-100">
                          <AssignButton
                            label={fill(t.schedule.assignLabel, {
                              name: e.name,
                              day: dayLabel(d, locale),
                            })}
                            onClick={() => onAssign(e, d)}
                          />
                        </div>
                      )}
                    </div>
                  </td>
                );
              })}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

/** The week of all points on a phone: the chosen day, each shift with its point. */
function AllDayView({
  data,
  week,
  day,
  today,
  timezone,
  details,
  pinned,
  dim = "",
  openShift,
  onAssign,
  emptyAction,
  onChoose,
}: {
  data: OrgWeek;
  week: string;
  day: string;
  today: string;
  timezone: string;
  details: boolean;
  pinned: boolean;
  // With one role chosen: its id; a shift under another role is paler.
  dim?: string;
  openShift: (a: OrgWeekAssignment) => (() => void) | undefined;
  onAssign: (employee: OrgWeekEmployee, date: string) => void;
  emptyAction?: ReactNode;
  onChoose: (day: string) => void;
}) {
  const t = useT();
  const locale = useLocale();
  const days = daysOf(week);
  const d = days.includes(day) ? day : week;
  const pointOf = (id: string) => data.points.find((p) => p.id === id);
  return (
    <div className="flex flex-col gap-4">
      <div
        role="tablist"
        aria-label={t.schedule.day}
        className={`grid grid-cols-7 gap-1 ${pinned ? pinnedStrip : ""}`}
      >
        {days.map((x) => {
          const on = x === d;
          return (
            <button
              key={x}
              type="button"
              role="tab"
              aria-selected={on}
              aria-label={dayLabel(x, locale)}
              onClick={() => onChoose(x)}
              className={`flex flex-col items-center rounded-small-card py-1.5 ${
                on
                  ? "bg-accent-default text-bg-canvas"
                  : x === today
                    ? "text-accent-text"
                    : "text-text-secondary"
              }`}
            >
              <span className="text-caption">
                {date(x, { weekday: "short" }, locale)}
              </span>
              <span className="text-h3">
                {date(x, { day: "numeric" }, locale)}
              </span>
            </button>
          );
        })}
      </div>
      <div className="flex flex-col gap-0.5 rounded-small-card border border-border-default bg-bg-subtle px-4 py-3">
        <span className="text-body-strong text-text-primary">
          {dayLabel(d, locale)}
          {d === today && ` · ${t.schedule.today}`}
        </span>
        <span className="text-caption text-text-secondary">
          {t.schedule.subtitleAll}
        </span>
      </div>
      {!data.assignments.some((a) => a.date === d) && (
        <EmptyState
          title={t.schedule.noShiftsDay}
          help={t.schedule.noShiftsAll}
          action={emptyAction}
        />
      )}
      <ul className="flex flex-col gap-4">
        {data.employees.map((e) => {
          const { absence, assignments } = cellOf(data, e.id, d);
          return (
            <li key={e.id} className="flex flex-col gap-2">
              <span className="text-body text-text-primary">{e.name}</span>
              {details &&
                eventsOf(data, e.id, d, timezone).map((ev, i) => (
                  <EventMark
                    key={`${ev.starts_at}/${i}`}
                    event={ev}
                    day={d}
                    timezone={timezone}
                  />
                ))}
              {absence !== undefined && (
                <AbsenceBox absence={absence} details={details} />
              )}
              {assignments.map((a) => {
                const point = pointOf(a.point_id);
                return (
                  <ShiftCard
                    key={a.id}
                    a={a}
                    employee={e.name}
                    timezone={point?.timezone ?? timezone}
                    point={point?.name ?? ""}
                    faded={dim !== "" && a.role_id !== dim}
                    onOpen={openShift(a)}
                  />
                );
              })}
              {e.days.some((x) => x.date === d) && (
                <AssignButton
                  wide
                  label={fill(t.schedule.assignLabel, {
                    name: e.name,
                    day: dayLabel(d, locale),
                  })}
                  onClick={() => onAssign(e, d)}
                />
              )}
            </li>
          );
        })}
      </ul>
    </div>
  );
}

/**
 * Assigning from the week of all points: the point comes before the role, offering only the row's
 * points for that day as the week carries them; the only one is filled in, with several the point
 * to fill in, or none to be chosen. The time comes from the chosen point's hours that day and the
 * role from the rule for one point; both follow when the point is changed. From a week with no
 * shifts (`choose`) the employee and the day are chosen too, among those with a point to offer. A
 * refusal names what is in the way as on one point. See docs/web/schedule.md#all-points.
 */
function AssignAll({
  orgId,
  data,
  week,
  employee: given,
  date: givenDate,
  choose = false,
  prefer = "",
  onClose,
}: {
  orgId: string;
  data: OrgWeek;
  week: string;
  // The role chosen in the schedule, filled in where the employee holds it at the point that day.
  prefer?: string;
  employee?: OrgWeekEmployee;
  date: string;
  choose?: boolean;
  onClose: () => void;
}) {
  const t = useT();
  const locale = useLocale();
  const money = useMoney();
  const formId = useId();
  const choosable = data.employees.filter((e) => e.days.length > 0);
  const [employeeId, setEmployeeId] = useState(given?.id ?? "");
  const [date, setDate] = useState(givenDate);
  const employee = choose ? choosable.find((e) => e.id === employeeId) : given;
  const offersOn = (e: OrgWeekEmployee | undefined, d: string) =>
    e?.days.find((x) => x.date === d);
  const pointOf = (id: string): OrgWeekPoint | undefined =>
    data.points.find((p) => p.id === id);
  const rolesAt = (e: OrgWeekEmployee | undefined, pointId: string) =>
    e?.points.find((p) => p.point_id === pointId)?.roles ?? [];
  const hoursAt = (pointId: string, d: string) =>
    pointOf(pointId)?.days.find((x) => x.date === d)?.hours;
  // What a point fills in: its role to fill in, the only role there, or none; its hours that day.
  const filled = (
    e: OrgWeekEmployee | undefined,
    d: string,
    pointId: string,
  ) => {
    const offer = offersOn(e, d)?.points.find((o) => o.point_id === pointId);
    const roles = rolesAt(e, pointId);
    const hours = hoursAt(pointId, d);
    // The role chosen in the schedule, when the employee holds it at the point that day.
    const held = roles.some(
      (r) => r.id === prefer && (r.dates ?? []).includes(d),
    );
    return {
      roleId: held
        ? prefer
        : (offer?.role_id ?? (roles.length === 1 ? (roles[0]?.id ?? "") : "")),
      from: hours?.open ?? "",
      to: hours?.close ?? "",
    };
  };
  // The point filled in: the only one offered, the point to fill in, or none.
  const pointFor = (e: OrgWeekEmployee | undefined, d: string) => {
    const day = offersOn(e, d);
    if (day === undefined) {
      return "";
    }
    return day.points.length === 1
      ? (day.points[0]?.point_id ?? "")
      : (day.point_id ?? "");
  };
  const start = pointFor(employee, date);
  const first = filled(employee, date, start);
  const [pointId, setPointId] = useState(start);
  const [roleId, setRoleId] = useState(first.roleId);
  const [from, setFrom] = useState(first.from);
  const [to, setTo] = useState(first.to);
  const point = pointOf(pointId);
  const changed = useScheduleChange(orgId, pointId);
  const offers = offersOn(employee, date)?.points ?? [];
  const roles = rolesAt(employee, pointId);
  const assign = useMutation({
    mutationFn: async () => {
      if (employee === undefined || pointId === "") {
        throw new Error("no employee or point chosen");
      }
      const {
        data: made,
        error,
        response,
      } = await client.POST(
        "/v1/orgs/{org_id}/points/{point_id}/shifts/{date}/assignments",
        {
          params: { path: { org_id: orgId, point_id: pointId, date } },
          body: {
            employee_id: employee.id,
            ...(roleId !== "" && { role_id: roleId }),
            from,
            to,
          },
        },
      );
      if (made !== undefined) {
        return made;
      }
      // A conflict, or a role or time the day does not allow, is what is in the way — an overlap
      // with a shift at a point the reader does not see included.
      const code =
        typeof error === "object" && error !== null && "code" in error
          ? error.code
          : undefined;
      if (
        response.status === 409 ||
        code === "shift_role" ||
        code === "shift_time"
      ) {
        throw new Refused(assignRefusal(error, t, locale));
      }
      return refused(response, error);
    },
    onSuccess: async () => {
      await changed();
      onClose();
    },
  });
  const blocked =
    assign.error instanceof Refused ? assign.error.inTheWay : null;
  const edited = (f: () => void) => {
    f();
    // A new point, role or time is asked again.
    assign.reset();
  };
  // Another point, employee or day fills in its own role and time.
  const fillFrom = (e: OrgWeekEmployee | undefined, d: string, p: string) => {
    const f = filled(e, d, p);
    setPointId(p);
    setRoleId(f.roleId);
    setFrom(f.from);
    setTo(f.to);
  };
  const choosePoint = (p: string) => edited(() => fillFrom(employee, date, p));
  const chooseEmployee = (id: string) =>
    edited(() => {
      const e = choosable.find((x) => x.id === id);
      // A day with no point to offer them moves to their first one.
      const d =
        e === undefined || offersOn(e, date) !== undefined
          ? date
          : (e.days[0]?.date ?? date);
      setEmployeeId(id);
      setDate(d);
      fillFrom(e, d, pointFor(e, d));
    });
  const chooseDay = (d: string) =>
    edited(() => {
      setDate(d);
      fillFrom(employee, d, pointFor(employee, d));
    });
  const timeError = blocked !== null ? " " : undefined;
  const preview = worthPreview(
    roles.find((r) => r.id === roleId),
    from,
    to,
    money,
    t,
    locale,
  );
  const days = daysOf(week);
  const hours = point === undefined ? undefined : hoursAt(point.id, date);
  return (
    <Modal
      title={t.schedule.assignTitle}
      context={
        !choose && employee !== undefined
          ? `${employee.name} · ${dayLabel(date, locale)}`
          : undefined
      }
      onClose={onClose}
      footer={
        <>
          <Button onClick={onClose}>{t.schedule.cancel}</Button>
          <Button
            variant="primary"
            type="submit"
            form={formId}
            disabled={
              assign.isPending ||
              blocked !== null ||
              employee === undefined ||
              pointId === "" ||
              roleId === "" ||
              from === "" ||
              to === ""
            }
          >
            {t.schedule.assign}
          </Button>
        </>
      }
    >
      <form
        id={formId}
        className="flex flex-col gap-4"
        onSubmit={(e) => {
          e.preventDefault();
          assign.mutate();
        }}
      >
        {choose && (
          <div className="grid grid-cols-2 gap-4">
            <div className="flex flex-col gap-1">
              <label
                htmlFor={`${formId}-employee`}
                className="text-body-strong text-text-primary"
              >
                {t.schedule.employee}
              </label>
              <Select
                id={`${formId}-employee`}
                required
                value={employeeId}
                onChange={(e) => chooseEmployee(e.target.value)}
                placeholder={t.schedule.chooseEmployee}
              >
                {choosable.map((e) => (
                  <option key={e.id} value={e.id}>
                    {e.name}
                  </option>
                ))}
              </Select>
            </div>
            <div className="flex flex-col gap-1">
              <label
                htmlFor={`${formId}-day`}
                className="text-body-strong text-text-primary"
              >
                {t.schedule.day}
              </label>
              <Select
                id={`${formId}-day`}
                required
                value={date}
                onChange={(e) => chooseDay(e.target.value)}
              >
                {days
                  .filter(
                    (d) => employee === undefined || offersOn(employee, d),
                  )
                  .map((d) => (
                    <option key={d} value={d}>
                      {dayLabel(d, locale)}
                    </option>
                  ))}
              </Select>
            </div>
          </div>
        )}
        {employee !== undefined && offers.length > 0 && (
          <div className="flex flex-col gap-1">
            <label
              htmlFor={`${formId}-point`}
              className="text-body-strong text-text-primary"
            >
              {t.schedule.point}
            </label>
            <Select
              id={`${formId}-point`}
              required
              value={pointId}
              onChange={(e) => choosePoint(e.target.value)}
              placeholder={
                offers.length > 1 ? t.schedule.choosePoint : undefined
              }
            >
              {offers.map((o) => (
                <option key={o.point_id} value={o.point_id}>
                  {pointOf(o.point_id)?.name ?? ""}
                </option>
              ))}
            </Select>
            <span className="text-caption text-text-muted">
              {t.schedule.pointsHint}
            </span>
          </div>
        )}
        {employee !== undefined && point !== undefined && (
          <>
            {roles.length === 1 && roles[0] !== undefined ? (
              <Input
                label={t.schedule.role}
                locked
                value={roleLabel(roles[0], money, t)}
                hint={t.schedule.onlyRole}
              />
            ) : (
              <div className="flex flex-col gap-1">
                <label
                  htmlFor={`${formId}-role`}
                  className="text-body-strong text-text-primary"
                >
                  {t.schedule.role}
                </label>
                <Select
                  id={`${formId}-role`}
                  required
                  value={roleId}
                  onChange={(e) => edited(() => setRoleId(e.target.value))}
                  placeholder={t.schedule.chooseRole}
                >
                  {roles.map((r) => (
                    <option key={r.id} value={r.id}>
                      {roleLabel(r, money, t)}
                    </option>
                  ))}
                </Select>
                <span className="text-caption text-text-muted">
                  {t.schedule.rolesHint}
                </span>
              </div>
            )}
            <div className="flex flex-col gap-1">
              <div className="grid grid-cols-2 gap-4">
                <Input
                  label={t.schedule.from}
                  type="time"
                  required
                  value={from}
                  error={timeError}
                  onChange={(e) => edited(() => setFrom(e.target.value))}
                />
                <Input
                  label={t.schedule.to}
                  type="time"
                  required
                  value={to}
                  error={timeError}
                  onChange={(e) => edited(() => setTo(e.target.value))}
                />
              </div>
              <span className="text-caption text-text-muted">
                {fill(t.schedule.hintMidnight, {
                  hint: fill(
                    hours === undefined
                      ? t.schedule.hintClosed
                      : t.schedule.hintHours,
                    { weekday: t.schedule.weekdaysOn[weekdayOf(date)] },
                  ),
                  timezone: point.timezone,
                })}
              </span>
            </div>
            {preview !== undefined && (
              <p className="text-body text-text-primary tabular-nums">
                {preview}
              </p>
            )}
          </>
        )}
        {blocked !== null && (
          <Banner tone="error" title={blocked.title}>
            {blocked.text !== undefined && <p>{blocked.text}</p>}
          </Banner>
        )}
        {assign.isError && blocked === null && (
          <Banner tone="error">{message(assign.error)}</Banner>
        )}
      </form>
    </Modal>
  );
}
