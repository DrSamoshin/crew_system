import { useQuery } from "@tanstack/react-query";
import { type ReactNode, useState } from "react";
import { Link, useParams } from "react-router";

import type { components } from "../api/schema";
import { client } from "../lib/client";
import { bare, type Money, useMoney } from "../lib/money";
import { useAccess } from "../lib/queries";
import { AbsenceDialog } from "./AbsenceDialog";
import { EventDialog } from "./EventDialog";
import { kinds, MineNav, useMonth } from "./Pay";
import { clock } from "./Schedule";
import { input, message, refused } from "./Staff";

type EmployeeCalendar = components["schemas"]["EmployeeCalendar"];
type CalendarShift = components["schemas"]["CalendarShift"];
type CalendarEvent = components["schemas"]["CalendarEvent"];
type Absence = components["schemas"]["Absence"];
type MyAccess = components["schemas"]["MyAccess"];

/** The days of a month, `YYYY-MM-DD`. */
export function monthDays(month: string): string[] {
  const [year, m] = month.split("-").map(Number) as [number, number];
  const count = new Date(Date.UTC(year, m, 0)).getUTCDate();
  return Array.from(
    { length: count },
    (_, i) => `${month}-${String(i + 1).padStart(2, "0")}`,
  );
}

/** How many days of the week before the month's first day, Monday first. */
export function leadingDays(month: string): number {
  return (new Date(`${month}-01T00:00:00Z`).getUTCDay() + 6) % 7;
}

/** A moment's day on the browser's clock, `YYYY-MM-DD`. */
function localDay(moment: string): string {
  return new Date(moment).toLocaleDateString("en-CA");
}

/** Whether an event meets the day on the browser's clock. */
export function eventOn(e: CalendarEvent, date: string): boolean {
  return localDay(e.starts_at) <= date && date <= localDay(e.ends_at);
}

/** A shift as the calendar shows it: point, role, time on the point's clock, marks and amount. */
export function shiftText(s: CalendarShift, money: Money = bare): string {
  const parts = [
    `${s.point_name}: ${s.role_name} ${clock(s.planned_from, s.timezone)}–${clock(s.planned_to, s.timezone)}`,
  ];
  if (s.status === "missed") {
    parts.push("did not come");
  } else {
    if (s.actual_from !== undefined || s.actual_to !== undefined) {
      parts.push(
        `actual ${clock(s.actual_from ?? s.planned_from, s.timezone)}–${clock(s.actual_to ?? s.planned_to, s.timezone)}`,
      );
    }
    if (s.late) {
      parts.push("late");
    }
    if (s.left_early) {
      parts.push("left early");
    }
  }
  if (s.amount !== undefined) {
    parts.push(money(s.amount));
  }
  return parts.join(" · ");
}

/** An absence: its kind, and its amount or that it waits for one when amounts are shown. */
export function absenceText(a: Absence, money: Money = bare): string {
  const parts = [kinds[a.kind]];
  if (a.waiting === true) {
    parts.push("waiting for an amount");
  } else if (a.amount !== undefined) {
    parts.push(money(a.amount));
  }
  return parts.join(" · ");
}

/** An event: name, time on the browser's clock — with the dates when it spans days — and address. */
export function eventText(e: CalendarEvent): string {
  const time = (m: string) =>
    new Date(m).toLocaleTimeString("en-GB", {
      hour: "2-digit",
      minute: "2-digit",
      hourCycle: "h23",
    });
  const at = (m: string) =>
    localDay(e.starts_at) === localDay(e.ends_at)
      ? time(m)
      : `${localDay(m)} ${time(m)}`;
  return [
    e.name,
    `${at(e.starts_at)}–${at(e.ends_at)}`,
    ...(e.address !== undefined ? [e.address] : []),
  ].join(" · ");
}

/** A day's entries: salary days, shifts, absences and events; absences and events open when they may change. */
function Day({
  data,
  date,
  onAbsence,
  onEvent,
}: {
  data: EmployeeCalendar;
  date: string;
  onAbsence?: ((a: Absence) => void) | undefined;
  onEvent?: ((e: CalendarEvent) => void) | undefined;
}) {
  const money = useMoney();
  const entries: {
    key: string;
    text: string;
    tone: string;
    open?: () => void;
  }[] = [
    ...data.absences
      .filter((a) => a.starts_on <= date && date <= a.ends_on)
      .map((a) => ({
        key: a.id,
        text: absenceText(a, money),
        tone: "bg-amber-100",
        ...(onAbsence !== undefined && { open: () => onAbsence(a) }),
      })),
    ...data.salary_days
      .filter((s) => s.date === date)
      .map((s) => ({
        key: `${s.date}-${s.role_id}`,
        text: `${s.role_name} ${s.starts_at}–${s.ends_at}`,
        tone: "bg-gray-100",
      })),
    ...data.shifts
      .filter((s) => s.date === date)
      .map((s) => ({
        key: s.id,
        text: shiftText(s, money),
        tone: s.status === "missed" ? "bg-red-50" : "bg-blue-50",
      })),
    ...data.events
      .filter((e) => eventOn(e, date))
      .map((e) => ({
        key: e.id,
        text: eventText(e),
        tone: "bg-green-50",
        // The server sends the participants only to whoever may change the event.
        ...(onEvent !== undefined &&
          e.participants !== undefined && { open: () => onEvent(e) }),
      })),
  ];
  const label = new Intl.DateTimeFormat("en-GB", {
    weekday: "short",
    day: "numeric",
    timeZone: "UTC",
  }).format(new Date(`${date}T00:00:00Z`));
  return (
    <li
      aria-label={label}
      className={`flex min-h-16 flex-col gap-1 rounded border border-gray-200 p-1 text-xs ${entries.length === 0 ? "hidden sm:flex" : ""}`}
    >
      <span className="font-medium">{label}</span>
      {entries.map((x) =>
        x.open !== undefined ? (
          <button
            key={x.key}
            className={`rounded px-1 text-left underline ${x.tone}`}
            type="button"
            onClick={x.open}
          >
            {x.text}
          </button>
        ) : (
          <span key={x.key} className={`rounded px-1 ${x.tone}`}>
            {x.text}
          </span>
        ),
      )}
    </li>
  );
}

/**
 * A month as a grid: one column on a phone, with only the days that hold something; seven columns
 * from a small screen up, Monday first. See docs/web/calendar.md#an-employees-calendar.
 */
function Month({
  data,
  month,
  setMonth,
  onAbsence,
  onEvent,
}: {
  data: EmployeeCalendar | undefined;
  month: string;
  setMonth: (month: string) => void;
  onAbsence?: ((a: Absence) => void) | undefined;
  onEvent?: ((e: CalendarEvent) => void) | undefined;
}) {
  return (
    <div className="flex flex-col gap-3">
      <label className="flex items-center gap-2 text-sm">
        Month
        <input
          className={input}
          type="month"
          value={month}
          onChange={(e) => {
            if (e.target.value !== "") {
              setMonth(e.target.value);
            }
          }}
        />
      </label>
      {data !== undefined && (
        <ul className="grid grid-cols-1 gap-1 sm:grid-cols-7">
          {Array.from({ length: leadingDays(month) }, (_, i) => (
            <li key={`lead${i}`} aria-hidden className="hidden sm:block" />
          ))}
          {monthDays(month).map((date) => (
            <Day
              key={date}
              data={data}
              date={date}
              onAbsence={onAbsence}
              onEvent={onEvent}
            />
          ))}
        </ul>
      )}
    </div>
  );
}

function useCalendar(
  key: string[],
  fetch: () => Promise<EmployeeCalendar>,
  enabled = true,
) {
  return useQuery({ queryKey: key, queryFn: fetch, enabled });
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

/**
 * The header of an employee's calendar: the vacation balance with absences.view, since it holds no
 * money, and the month's calculation with payroll.view. The server decides both; a balance it
 * refuses — while absences are not released, for one — is simply left out.
 */
function Header({
  orgId,
  employeeId,
  month,
  access,
}: {
  orgId: string;
  employeeId: string;
  month: string;
  access: MyAccess | undefined;
}) {
  const absences = holdsAnywhere(access, "absences");
  const balance = useQuery({
    queryKey: ["orgs", orgId, "staff", employeeId, "vacation-balance"],
    enabled: absences,
    retry: false,
    queryFn: async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/staff/{employee_id}/vacation-balance",
        { params: { path: { org_id: orgId, employee_id: employeeId } } },
      );
      return data ?? refused(response, error);
    },
  });
  const parts: ReactNode[] = [];
  if (balance.data !== undefined) {
    const b = balance.data;
    parts.push(
      <p key="balance">
        Vacation: {b.accrued} accrued, {b.used} used, {b.balance} left
      </p>,
    );
  }
  if (holdsAnywhere(access, "payroll")) {
    parts.push(
      <Link
        key="pay"
        className="underline"
        to={`/orgs/${orgId}/staff/${employeeId}/payroll?month=${month}`}
      >
        Calculation for {month}
      </Link>,
    );
  }
  return <div className="flex flex-col gap-1 text-sm">{parts}</div>;
}

/** Whether the user holds an organisation right. */
function holdsOrg(access: MyAccess | undefined, right: string): boolean {
  return access?.rights.some((r) => r.right === right) ?? false;
}

/**
 * `/orgs/{org_id}/staff/{employee_id}/calendar`: an employee's month with salary days, shifts with
 * marks, absences and events; amounts only where the server sends them, with payroll.view. With
 * the absences feature and org.absences.edit, absences are added, changed and deleted here; with
 * org.events.edit, events too. See
 * docs/web/calendar.md#an-employees-calendar.
 */
export function EmployeeCalendarPage({ absences }: { absences: boolean }) {
  const { orgId = "", employeeId = "" } = useParams();
  const [month, setMonth] = useMonth();
  const access = useAccess(orgId);
  // undefined: closed; null: adding; an absence: changing it.
  const [dialog, setDialog] = useState<Absence | null | undefined>();
  const absencesEdit = absences && holdsOrg(access.data, "org.absences.edit");
  // undefined: closed; null: adding; an event: changing it.
  const [eventDialog, setEventDialog] = useState<
    CalendarEvent | null | undefined
  >();
  const eventsEdit = holdsOrg(access.data, "org.events.edit");
  const calendar = useCalendar(
    ["orgs", orgId, "staff", employeeId, "calendar", month],
    async () => {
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
  );
  return (
    <div className="flex flex-col gap-3">
      <h1 className="text-xl font-semibold">
        {calendar.data?.name ?? "Calendar"}
      </h1>
      <Header
        access={access.data}
        employeeId={employeeId}
        month={month}
        orgId={orgId}
      />
      {absencesEdit && dialog === undefined && (
        <button
          className="self-start underline"
          type="button"
          onClick={() => setDialog(null)}
        >
          Add an absence
        </button>
      )}
      {absencesEdit && dialog !== undefined && (
        <AbsenceDialog
          key={dialog?.id ?? "new"}
          absence={dialog ?? undefined}
          employeeId={employeeId}
          orgId={orgId}
          payrollEdit={holdsOrg(access.data, "org.payroll.edit")}
          onDone={() => setDialog(undefined)}
        />
      )}
      {eventsEdit && eventDialog === undefined && (
        <button
          className="self-start underline"
          type="button"
          onClick={() => setEventDialog(null)}
        >
          Add an event
        </button>
      )}
      {eventsEdit && eventDialog !== undefined && (
        <EventDialog
          key={eventDialog?.id ?? "new"}
          employeeId={employeeId}
          event={eventDialog ?? undefined}
          orgId={orgId}
          onDone={() => setEventDialog(undefined)}
        />
      )}
      {calendar.isError && <p role="alert">{message(calendar.error)}</p>}
      <Month
        data={calendar.data}
        month={month}
        setMonth={setMonth}
        onAbsence={absencesEdit ? setDialog : undefined}
        onEvent={eventsEdit ? setEventDialog : undefined}
      />
    </div>
  );
}

/**
 * `/orgs/{org_id}/me/calendar`, in Mine: the same view with no actions and always with amounts,
 * for every employee with no right. Built for a phone first. See docs/web/calendar.md#my-calendar.
 */
export function MyCalendar() {
  const { orgId = "" } = useParams();
  const [month, setMonth] = useMonth();
  const calendar = useCalendar(
    ["orgs", orgId, "me", "calendar", month],
    async () => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/me/calendar",
        { params: { path: { org_id: orgId }, query: { month } } },
      );
      return data ?? refused(response, error);
    },
  );
  return (
    <div className="flex flex-col gap-3">
      <MineNav />
      <h1 className="text-xl font-semibold">My calendar</h1>
      {calendar.isError && <p role="alert">{message(calendar.error)}</p>}
      <Month data={calendar.data} month={month} setMonth={setMonth} />
    </div>
  );
}
