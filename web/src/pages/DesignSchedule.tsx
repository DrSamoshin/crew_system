import { useMutation, useQueryClient } from "@tanstack/react-query";
import { ChevronLeft, ChevronRight, Plus } from "lucide-react";
import { type ReactNode, useId, useState } from "react";
import {
  Link,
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
import { ErrorPanel, SkeletonRows } from "../components/ui/States";
import { ENGLISH } from "../lib/format";
import { browserTimezone, todayIn, type Weekday, weekdays } from "../lib/hours";
import { type Money, useMoney } from "../lib/money";
import { useAccess } from "../lib/queries";
import { client } from "../lib/client";
import {
  addDays,
  clock,
  holds,
  mondayOf,
  rightsAt,
  scheduleAddress,
  shiftRecord,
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

const WEEKDAY_NAMES: Record<Weekday, string> = {
  monday: "Monday",
  tuesday: "Tuesday",
  wednesday: "Wednesday",
  thursday: "Thursday",
  friday: "Friday",
  saturday: "Saturday",
  sunday: "Sunday",
};

function date(d: string, options: Intl.DateTimeFormatOptions): string {
  return new Intl.DateTimeFormat(ENGLISH, {
    ...options,
    timeZone: "UTC",
  }).format(new Date(`${d}T00:00:00Z`));
}

/** `Thu 17 Dec`. */
function dayLabel(d: string): string {
  return date(d, { weekday: "short", day: "numeric", month: "short" });
}

/** `17 Dec`. */
function shortDay(d: string): string {
  return date(d, { day: "numeric", month: "short" });
}

/** The weekday of a `YYYY-MM-DD` day. */
function weekdayOf(d: string): Weekday {
  const i = (new Date(`${d}T00:00:00Z`).getUTCDay() + 6) % 7;
  return weekdays[i] ?? "monday";
}

/** The week as the switcher writes it: `14 – 20 Dec 2026`, or across months `28 Dec – 3 Jan 2027`. */
function weekLabel(monday: string): string {
  const sunday = addDays(monday, 6);
  const sameMonth = monday.slice(0, 7) === sunday.slice(0, 7);
  const first = sameMonth ? date(monday, { day: "numeric" }) : shortDay(monday);
  return `${first} – ${date(sunday, { day: "numeric", month: "short", year: "numeric" })}`;
}

function hoursText(day: WeekDay): string {
  return day.hours === undefined
    ? "Hours Closed"
    : `Hours ${day.hours.open}–${day.hours.close}`;
}

function shiftText(day: WeekDay, timezone: string): string {
  return day.shift === undefined
    ? "No shift"
    : `Shift ${clock(day.shift.starts_at, timezone)}–${clock(day.shift.ends_at, timezone)}`;
}

const select =
  "h-10 rounded-control border border-border-control bg-bg-canvas px-3 text-body text-text-primary focus:border-accent-default focus:ring-2 focus:ring-accent-border focus:outline-none";

// ---------------------------------------------------------------------------------------------
// Choosing a point

/**
 * `/orgs/{org_id}/schedule` from the mock-ups: the points where the person holds shifts as cards,
 * each with today's hours; with one point the schedule opens straight away. See
 * docs/web/schedule.md.
 */
export function DesignChooseSchedule() {
  const { orgId = "" } = useParams();
  const points = useSchedulePoints(orgId);
  const header = (
    <div className="mb-6 flex flex-col gap-0.5">
      <h1 className="text-h1 text-text-primary">Schedule</h1>
      <p className="text-small text-text-secondary">Choose a point</p>
    </div>
  );
  if (points.isError) {
    return (
      <section>
        {header}
        <ErrorPanel
          title="The points could not be loaded"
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
    return <Navigate replace to={scheduleAddress(orgId, only.id)} />;
  }
  if (points.data.length === 0) {
    return (
      <section>
        {header}
        <EmptyState
          title="No schedule to show"
          help="You hold shifts at no point. A role with shifts at a point opens its schedule."
        />
      </section>
    );
  }
  return (
    <section>
      {header}
      <ul className="grid gap-4 md:grid-cols-2">
        {points.data.map((p) => (
          <li key={p.id}>
            <Link
              to={scheduleAddress(orgId, p.id)}
              className="flex items-center justify-between gap-3 rounded-card border border-border-default bg-bg-canvas px-5 py-4 hover:bg-bg-subtle"
            >
              <span className="flex flex-col gap-1">
                <span className="text-h3 text-text-primary">{p.name}</span>
                <span className="text-small text-text-secondary">
                  {todayHours(p)}
                </span>
              </span>
              <span className="text-text-muted">
                <Icon icon={ChevronRight} />
              </span>
            </Link>
          </li>
        ))}
      </ul>
      <p className="mt-4 text-caption text-text-muted">
        Points where you hold shifts. With one point the schedule opens straight
        away
      </p>
    </section>
  );
}

/** Today's hours on the point's own clock: `Today 07:30–19:00`, or closed. */
function todayHours(p: SchedulePoint): string {
  const h = p.hours[weekdayOf(todayIn(p.timezone))];
  return h === undefined ? "Closed today" : `Today ${h.open}–${h.close}`;
}

// ---------------------------------------------------------------------------------------------
// Shifts and cells

/** What happened on an assignment, as its card's second line: `Late 11:25`, `Left 10:30`. */
function marks(a: WeekAssignment, timezone: string): string[] {
  if (a.status === "missed") {
    return ["Did not come"];
  }
  const out: string[] = [];
  if (a.late) {
    out.push(`Late ${clock(a.actual_from ?? a.planned_from, timezone)}`);
  }
  if (a.left_early) {
    out.push(`Left ${clock(a.actual_to ?? a.planned_to, timezone)}`);
  }
  if (
    !a.late &&
    !a.left_early &&
    (a.actual_from !== undefined || a.actual_to !== undefined)
  ) {
    out.push(
      `Changed ${clock(a.actual_from ?? a.planned_from, timezone)}–${clock(a.actual_to ?? a.planned_to, timezone)}`,
    );
  }
  return out;
}

/** An assignment as a card: its planned time, role, what happened and its cost. */
function ShiftCard({
  a,
  employee,
  timezone,
  money,
  onOpen,
}: {
  a: WeekAssignment;
  employee: string;
  timezone: string;
  money: Money;
  onOpen?: () => void;
}) {
  const missed = a.status === "missed";
  const flagged = marks(a, timezone);
  const time = `${clock(a.planned_from, timezone)}–${clock(a.planned_to, timezone)}`;
  const content = (
    <>
      <span
        className={`text-body-strong ${missed ? "text-status-missed-text line-through" : "text-text-primary"}`}
      >
        {time}
      </span>
      <span className="text-caption text-text-secondary">{a.role_name}</span>
      {(flagged.length > 0 || a.cost !== undefined) && (
        <span className="text-caption">
          {flagged.length > 0 && (
            <span
              className={
                missed ? "text-status-missed-text" : "text-status-absence-text"
              }
            >
              {flagged.join(" · ")}
            </span>
          )}
          {flagged.length > 0 && a.cost !== undefined && (
            <span className="text-text-muted"> · </span>
          )}
          {a.cost !== undefined && (
            <span className="text-text-muted tabular-nums">
              {money(a.cost)}
            </span>
          )}
        </span>
      )}
    </>
  );
  const box = `flex w-full flex-col items-start rounded-control border px-2 py-1.5 text-left ${
    missed
      ? "border-status-danger-border bg-status-missed-bg"
      : "border-accent-border bg-accent-subtle"
  }`;
  if (onOpen === undefined) {
    return <div className={box}>{content}</div>;
  }
  return (
    <button
      type="button"
      aria-label={`${employee} on ${dayLabel(a.date)}, ${a.role_name} ${time}`}
      className={`${box} hover:border-accent-default focus-visible:outline-2 focus-visible:outline-accent-default`}
      onClick={onOpen}
    >
      {content}
    </button>
  );
}

function AbsenceBox({ absence }: { absence: WeekAbsence }) {
  return (
    <div className="flex w-full flex-col rounded-control border border-status-warning-border bg-status-absence-bg px-2 py-1.5">
      <span className="text-body-strong text-status-absence-text">Absent</span>
      <span className="text-caption text-status-absence-text">
        {absence.starts_on === absence.ends_on
          ? shortDay(absence.starts_on)
          : `${shortDay(absence.starts_on)} – ${shortDay(absence.ends_on)}`}{" "}
        · shifts blocked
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
      Assign
    </button>
  );
}

/** What a cell holds: the employee's absence, their assignments that day, and Assign. */
function cellOf(data: PointWeek, employeeId: string, day: string) {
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
export function assignRefusal(error: unknown): InTheWay {
  if (typeof error === "object" && error !== null) {
    const code = "code" in error ? error.code : undefined;
    const params = paramsOf(error);
    if (code === "shift_overlap") {
      const s = (params.shift ?? {}) as Record<string, unknown>;
      return {
        title: "They already work then",
        text: `Overlaps their shift ${str(s.from)}–${str(s.to)} at ${str(s.point)} on ${dayLabel(str(s.date))}. Change the time or that shift`,
      };
    }
    if (code === "salary_hours") {
      const s = (params.salary_hours ?? {}) as Record<string, unknown>;
      return {
        title: "It meets their salary hours",
        text: `Overlaps their salary hours ${str(s.from)}–${str(s.to)} as ${str(s.role)}. Change the time`,
      };
    }
    if (code === "employee_absent") {
      return {
        title: "They are absent that day",
        text: "An absence blocks the day. Change the absence in their calendar or choose another day",
      };
    }
    if (code === "point_closed_that_day") {
      return {
        title: "The point is closed that day",
        text: "A closed point takes no shifts from its closing date",
      };
    }
    if (code === "shift_time") {
      return {
        title: "The time is missing",
        text: "The point has no hours that weekday, so give a start and an end",
      };
    }
    if (code === "shift_role") {
      return {
        title: "No role to work with that day",
        text: "They hold no role with an hourly rate at this point valid that day",
      };
    }
    if ("error" in error && typeof error.error === "string") {
      return { title: error.error };
    }
  }
  return { title: "Something went wrong." };
}

function useScheduleChange(orgId: string, pointId: string) {
  const queryClient = useQueryClient();
  return () =>
    queryClient.invalidateQueries({
      queryKey: ["orgs", orgId, "points", pointId, "schedule"],
    });
}

/**
 * Assigning: the role filled in when there is one and the time from the point's hours for that
 * day, both editable. A refusal names what is in the way, and Assign stays disabled until the
 * role or the time changes. See docs/web/schedule.md#actions.
 */
function Assign({
  orgId,
  pointId,
  pointName,
  timezone,
  employee,
  day,
  onClose,
}: {
  orgId: string;
  pointId: string;
  pointName: string;
  timezone: string;
  employee: WeekEmployee;
  day: WeekDay;
  onClose: () => void;
}) {
  const changed = useScheduleChange(orgId, pointId);
  const formId = useId();
  const only = employee.roles.length === 1 ? employee.roles[0] : undefined;
  const [roleId, setRoleId] = useState(only?.id ?? "");
  const [from, setFrom] = useState(day.hours?.open ?? "");
  const [to, setTo] = useState(day.hours?.close ?? "");
  const assign = useMutation({
    mutationFn: async () => {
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
        throw new Refused(assignRefusal(error));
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
  return (
    <Modal
      title="Assign a shift"
      context={`${employee.name} · ${dayLabel(day.date)} · ${pointName}`}
      onClose={onClose}
      footer={
        <>
          <Button onClick={onClose}>Cancel</Button>
          <Button
            variant="primary"
            type="submit"
            form={formId}
            disabled={
              assign.isPending ||
              blocked !== null ||
              roleId === "" ||
              from === "" ||
              to === ""
            }
          >
            Assign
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
        {only !== undefined ? (
          <Input
            label="Role"
            locked
            value={only.name}
            hint="Their only role with an hourly rate at this point"
          />
        ) : (
          <div className="flex flex-col gap-1">
            <label
              htmlFor={`${formId}-role`}
              className="text-body-strong text-text-primary"
            >
              Role
            </label>
            <select
              id={`${formId}-role`}
              className={select}
              required
              value={roleId}
              onChange={(e) => edited(() => setRoleId(e.target.value))}
            >
              <option value="">Choose a role</option>
              {employee.roles.map((r) => (
                <option key={r.id} value={r.id}>
                  {r.name}
                </option>
              ))}
            </select>
            <span className="text-caption text-text-muted">
              Only their roles with an hourly rate at this point
            </span>
          </div>
        )}
        <div className="flex flex-col gap-1">
          <div className="grid grid-cols-2 gap-4">
            <Input
              label="From"
              type="time"
              required
              value={from}
              error={timeError}
              onChange={(e) => edited(() => setFrom(e.target.value))}
            />
            <Input
              label="To"
              type="time"
              required
              value={to}
              error={timeError}
              onChange={(e) => edited(() => setTo(e.target.value))}
            />
          </div>
          <span className="text-caption text-text-muted">
            {day.hours === undefined
              ? `The point is closed on ${WEEKDAY_NAMES[weekdayOf(day.date)]} — hours only suggest a time`
              : `From the point’s hours on ${WEEKDAY_NAMES[weekdayOf(day.date)]}`}{" "}
            · {timezone}. An end at or before the start runs past midnight
          </span>
        </div>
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
  onClose,
}: {
  orgId: string;
  pointId: string;
  pointName: string;
  timezone: string;
  employee: string;
  assignment: WeekAssignment;
  onClose: () => void;
}) {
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
  return (
    <Modal
      title={`${employee} · ${dayLabel(a.date)}`}
      context={`${a.role_name} · ${pointName} · planned ${plannedFrom}–${plannedTo}`}
      onClose={onClose}
      footer={
        <>
          <Button onClick={onClose}>Cancel</Button>
          <Button
            variant="primary"
            type="submit"
            form={formId}
            disabled={record.isPending || incomplete}
          >
            Save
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
            What happened
          </legend>
          <Choice
            name={radio}
            value="planned"
            current={happened}
            label="As planned"
            onChoose={setHappened}
          />
          <Choice
            name={radio}
            value="late"
            current={happened}
            label="Came late or left early"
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
                  Late — came at
                </label>
                <input
                  aria-label="Came at"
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
                  Left early — left at
                </label>
                <input
                  aria-label="Left at"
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
            label="Did not come"
            onChoose={setHappened}
          />
          <Choice
            name={radio}
            value="agreement"
            current={happened}
            label="Time changed by agreement"
            help="Started later or ended earlier at the manager’s request — no fault"
            onChoose={setHappened}
          >
            <div className="flex items-center gap-3 pl-7">
              <input
                aria-label="From"
                type="time"
                className={time}
                value={from}
                onChange={(e) => setFrom(e.target.value)}
              />
              <span className="text-text-muted">–</span>
              <input
                aria-label="To"
                type="time"
                className={time}
                value={to}
                onChange={(e) => setTo(e.target.value)}
              />
            </div>
          </Choice>
        </fieldset>
        <p className="text-caption text-text-muted">
          A started shift cannot be removed — only what happened is recorded
        </p>
        {record.isError && (
          <Banner tone="error">{message(record.error)}</Banner>
        )}
      </form>
    </Modal>
  );
}

/**
 * A shift that has not started: removed before it starts, the audit log keeping it. What happened
 * is recorded from the day of the shift.
 */
function FutureShift({
  orgId,
  pointId,
  pointName,
  timezone,
  employee,
  assignment: a,
  onRecord,
  onClose,
}: {
  orgId: string;
  pointId: string;
  pointName: string;
  timezone: string;
  employee: string;
  assignment: WeekAssignment;
  // Today's shift, not started yet, can already be recorded.
  onRecord?: () => void;
  onClose: () => void;
}) {
  const changed = useScheduleChange(orgId, pointId);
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
          throw new Error(
            "The shift has started: it can no longer be removed, only what happened recorded.",
          );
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
  return (
    <Modal
      kind="confirm"
      title={`${employee} · ${dayLabel(a.date)}`}
      context={`${a.role_name} · ${pointName} · planned ${start}–${clock(a.planned_to, timezone)}`}
      onClose={onClose}
      footer={
        <>
          <Button onClick={onClose}>Cancel</Button>
          <Button
            variant="danger-outline"
            disabled={remove.isPending}
            onClick={() => remove.mutate()}
          >
            Remove shift
          </Button>
        </>
      }
    >
      <div className="flex flex-col gap-3">
        <p className="text-caption text-text-muted">
          Possible until {start} on {dayLabel(a.date)}, when the shift starts.
          The audit log keeps it
        </p>
        <p className="rounded-small-card border border-border-default bg-bg-subtle px-3 py-2 text-caption text-text-secondary">
          Late, left early and did not come are recorded from the day of the
          shift
        </p>
        {onRecord !== undefined && (
          <button
            type="button"
            className="self-start text-small text-accent-text hover:underline"
            onClick={onRecord}
          >
            Record what happened
          </button>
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

type Open =
  | { kind: "assign"; employee: WeekEmployee; day: WeekDay }
  | { kind: "shift"; assignment: WeekAssignment }
  | { kind: "record"; assignment: WeekAssignment }
  | null;

/**
 * `/orgs/{org_id}/points/{point_id}/schedule` from the mock-ups: the week as a grid on a desktop
 * and a day at a time on a phone, on the point's clock. A closed day is shaded but can be
 * assigned; an absence fills its cells and blocks them; today is in the accent colour. Amounts and
 * the day's total come only with payroll.view, which the server decides. See docs/web/schedule.md.
 */
export function DesignSchedule() {
  const { orgId = "", pointId = "" } = useParams();
  const navigate = useNavigate();
  const [search, setSearch] = useSearchParams();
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
    setSearch(monday === thisWeek ? {} : { week: monday });
  };
  const data = grid.data;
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
        title="The schedule could not be loaded"
        onRetry={() => void points.refetch()}
      />
    );
  }

  const switcher = (
    <div className="flex flex-wrap items-center gap-3 max-md:grid max-md:grid-cols-2">
      {choice.length > 1 && (
        <select
          aria-label="Point"
          className={`${select} md:w-48`}
          value={pointId}
          onChange={(e) =>
            void navigate(
              `${scheduleAddress(orgId, e.target.value)}${week === thisWeek ? "" : `?week=${week}`}`,
            )
          }
        >
          {choice.map((p) => (
            <option key={p.id} value={p.id}>
              {p.name}
            </option>
          ))}
        </select>
      )}
      <div className="flex h-10 items-center justify-between gap-2 rounded-control border border-border-control bg-bg-canvas px-2">
        <button
          type="button"
          aria-label="Previous week"
          className="rounded-control p-1 text-text-secondary hover:bg-bg-muted"
          onClick={() => goTo(addDays(week, -7))}
        >
          <Icon icon={ChevronLeft} />
        </button>
        <span className="text-body text-text-primary tabular-nums">
          {weekLabel(week)}
        </span>
        <button
          type="button"
          aria-label="Next week"
          className="rounded-control p-1 text-text-secondary hover:bg-bg-muted"
          onClick={() => goTo(addDays(week, 7))}
        >
          <Icon icon={ChevronRight} />
        </button>
      </div>
      {week !== thisWeek && (
        <Button onClick={() => goTo(thisWeek)}>This week</Button>
      )}
    </div>
  );

  let body: ReactNode;
  if (grid.isError) {
    body = (
      <ErrorPanel
        title="The week could not be loaded"
        onRetry={() => void grid.refetch()}
      />
    );
  } else if (data === undefined) {
    body = <SkeletonRows rows={5} />;
  } else if (data.employees.length === 0) {
    body = (
      <EmptyState
        title="Nobody can work here this week"
        help="Give a role with an hourly rate at this point on an employee’s card."
      />
    );
  } else {
    body = (
      <>
        <div className="max-md:hidden">
          {data.assignments.length === 0 && (
            <div className="mb-4">
              <EmptyState
                title="No shifts this week yet"
                help={`Assign people who can work at ${name}. Times come from the point’s hours.`}
              />
            </div>
          )}
          <WeekGrid
            data={data}
            today={today}
            timezone={timezone}
            money={money}
            edit={edit}
            openShift={openShift}
            onAssign={(employee, day) =>
              setOpen({ kind: "assign", employee, day })
            }
          />
          <p className="mt-3 text-caption text-text-muted">
            A closed day can still be assigned — hours only suggest a time.
          </p>
        </div>
        <div className="md:hidden">
          <DayView
            data={data}
            day={phoneDay}
            today={today}
            timezone={timezone}
            money={money}
            edit={edit}
            name={name}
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

  return (
    <section>
      <div className="mb-6 flex flex-wrap items-start justify-between gap-4">
        <div className="flex flex-col gap-0.5">
          <h1 className="text-h1 text-text-primary">Schedule</h1>
          <p className="text-small text-text-secondary">
            {name !== "" && `${name} · `}Times on the point’s clock · {timezone}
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
          onClose={() => setOpen(null)}
        />
      )}
    </section>
  );
}

function WeekGrid({
  data,
  today,
  timezone,
  money,
  edit,
  openShift,
  onAssign,
}: {
  data: PointWeek;
  today: string;
  timezone: string;
  money: Money;
  edit: boolean;
  openShift: (a: WeekAssignment) => (() => void) | undefined;
  onAssign: (employee: WeekEmployee, day: WeekDay) => void;
}) {
  const totals = data.days.some((d) => d.total !== undefined);
  return (
    <div className="overflow-x-auto rounded-card border border-border-default">
      <table className="w-full min-w-[960px] table-fixed border-collapse text-small">
        <thead className="bg-bg-subtle">
          <tr>
            <th
              scope="col"
              className="w-44 border-b border-border-default px-4 py-3 text-left align-top text-caption font-semibold text-text-muted"
            >
              Employee
            </th>
            {data.days.map((d) => {
              const isToday = d.date === today;
              return (
                <th
                  key={d.date}
                  scope="col"
                  aria-current={isToday ? "date" : undefined}
                  className={`border-b border-l border-border-default px-3 py-3 text-left align-top font-normal ${
                    d.hours === undefined ? "bg-status-closed-bg" : ""
                  }`}
                >
                  <span
                    className={`block text-body ${isToday ? "text-accent-text" : "text-text-primary"}`}
                  >
                    {date(d.date, { weekday: "short", day: "numeric" })}
                    {isToday && " · Today"}
                  </span>
                  <span className="block text-caption text-text-secondary">
                    {hoursText(d)}
                  </span>
                  <span className="block text-caption text-text-muted">
                    {shiftText(d, timezone)}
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
                className="px-4 py-2 text-left align-top font-normal"
              >
                <span className="block text-body text-text-primary">
                  {e.name}
                </span>
                <span className="block text-caption text-text-muted">
                  {e.roles.map((r) => r.name).join(" · ")}
                </span>
              </th>
              {data.days.map((d) => {
                const { absence, assignments } = cellOf(data, e.id, d.date);
                return (
                  <td
                    key={d.date}
                    className={`group border-l border-border-default p-1.5 align-top ${
                      d.hours === undefined ? "bg-status-closed-bg" : ""
                    }`}
                  >
                    <div className="flex flex-col gap-1">
                      {absence !== undefined && (
                        <AbsenceBox absence={absence} />
                      )}
                      {assignments.map((a) => (
                        <ShiftCard
                          key={a.id}
                          a={a}
                          employee={e.name}
                          timezone={timezone}
                          money={money}
                          onOpen={openShift(a)}
                        />
                      ))}
                      {/* An empty cell offers Assign; a filled one on hover or focus. */}
                      {edit && absence === undefined && (
                        <div
                          className={
                            assignments.length > 0
                              ? "opacity-0 group-hover:opacity-100 focus-within:opacity-100"
                              : undefined
                          }
                        >
                          <AssignButton
                            label={`Assign ${e.name} on ${dayLabel(d.date)}`}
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
        {totals && (
          <tfoot>
            <tr>
              <th
                scope="row"
                className="px-4 py-3 text-left text-small font-normal text-text-secondary"
              >
                Day total
              </th>
              {data.days.map((d) => (
                <td
                  key={d.date}
                  className="border-l border-border-default px-3 py-3 text-right text-body-strong text-text-primary tabular-nums"
                >
                  {d.total === undefined ? "—" : money(d.total)}
                </td>
              ))}
            </tr>
          </tfoot>
        )}
      </table>
    </div>
  );
}

function DayView({
  data,
  day,
  today,
  timezone,
  money,
  edit,
  name,
  openShift,
  onChoose,
  onAssign,
}: {
  data: PointWeek;
  day: string;
  today: string;
  timezone: string;
  money: Money;
  edit: boolean;
  name: string;
  openShift: (a: WeekAssignment) => (() => void) | undefined;
  onChoose: (day: string) => void;
  onAssign: (employee: WeekEmployee, day: WeekDay) => void;
}) {
  const d = data.days.find((x) => x.date === day) ?? data.days[0];
  if (d === undefined) {
    return null;
  }
  const none = !data.assignments.some((a) => a.date === d.date);
  return (
    <div className="flex flex-col gap-4">
      <div role="tablist" aria-label="Day" className="grid grid-cols-7 gap-1">
        {data.days.map((x) => {
          const on = x.date === d.date;
          const isToday = x.date === today;
          return (
            <button
              key={x.date}
              type="button"
              role="tab"
              aria-selected={on}
              aria-label={dayLabel(x.date)}
              onClick={() => onChoose(x.date)}
              className={`flex flex-col items-center rounded-small-card py-1.5 ${
                on
                  ? "bg-accent-default text-bg-canvas"
                  : x.hours === undefined
                    ? "bg-status-closed-bg text-text-secondary"
                    : isToday
                      ? "text-accent-text"
                      : "text-text-secondary"
              }`}
            >
              <span className="text-caption">
                {date(x.date, { weekday: "short" })}
              </span>
              <span className="text-h3">
                {date(x.date, { day: "numeric" })}
              </span>
            </button>
          );
        })}
      </div>
      <div className="flex flex-col gap-0.5 rounded-small-card border border-border-default bg-bg-subtle px-4 py-3">
        <div className="flex items-center justify-between gap-3">
          <span className="text-body-strong text-text-primary">
            {dayLabel(d.date)}
            {d.date === today && " · Today"}
          </span>
          {d.total !== undefined && (
            <span className="text-body-strong text-text-primary tabular-nums">
              {money(d.total)}
            </span>
          )}
        </div>
        <span className="text-caption text-text-secondary">
          {hoursText(d)} · {shiftText(d, timezone)} · {timezone}
        </span>
      </div>
      {none && (
        <EmptyState
          title="No shifts this day yet"
          help={`Assign people who can work at ${name}. Times come from the point’s hours.`}
        />
      )}
      <ul className="flex flex-col gap-4">
        {data.employees.map((e) => {
          const { absence, assignments } = cellOf(data, e.id, d.date);
          return (
            <li key={e.id} className="flex flex-col gap-2">
              <span className="text-body text-text-primary">{e.name}</span>
              {absence !== undefined && <AbsenceBox absence={absence} />}
              {assignments.map((a) => (
                <ShiftCard
                  key={a.id}
                  a={a}
                  employee={e.name}
                  timezone={timezone}
                  money={money}
                  onOpen={openShift(a)}
                />
              ))}
              {edit && absence === undefined && (
                <AssignButton
                  wide
                  label={`Assign ${e.name} on ${dayLabel(d.date)}`}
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
