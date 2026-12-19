import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { type FormEvent, useState } from "react";
import {
  Link,
  Navigate,
  useNavigate,
  useParams,
  useSearchParams,
} from "react-router";

import type { components } from "../api/schema";
import { client } from "../lib/client";
import { bare, type Money, useMoney } from "../lib/money";
import { browserTimezone, todayIn } from "../lib/hours";
import { useAccess } from "../lib/queries";
import { input, message, primary, refused } from "./Staff";

type MyAccess = components["schemas"]["MyAccess"];
type SchedulePoint = components["schemas"]["SchedulePoint"];
type PointWeek = components["schemas"]["PointWeek"];
type WeekDay = components["schemas"]["WeekDay"];
type WeekEmployee = components["schemas"]["WeekEmployee"];
type WeekAssignment = components["schemas"]["WeekAssignment"];
type ShiftRecord = components["schemas"]["ShiftRecord"];
type WeekAbsence = components["schemas"]["WeekAbsence"];

/** Whether an absence of the employee covers the day: it fills the cell and blocks it. */
export function absentOn(
  absences: WeekAbsence[],
  employeeId: string,
  date: string,
): boolean {
  return absences.some(
    (a) =>
      a.employee_id === employeeId && a.starts_on <= date && date <= a.ends_on,
  );
}

// A right is `<level>.<feature>.<view|edit>`; `edit` lists its `view` too. See
// docs/operations/access/rights-and-roles.md#rights.
export function rightsAt(access: MyAccess, pointId: string): string[] {
  return [
    ...access.rights.map((r) => r.right),
    ...(access.points.find((p) => p.point_id === pointId)?.rights ?? []),
  ];
}

export function holds(
  rights: string[],
  feature: string,
  edit = false,
): boolean {
  return rights.some((r) => {
    const [, f, action] = r.split(".");
    return f === feature && (!edit || action === "edit");
  });
}

/**
 * The points whose schedule the person may see: every point where they hold `shifts`, through a
 * role at the point or an organisation role, with its name, hours and timezone — no points.view
 * needed. See docs/web/schedule.md#a-points-schedule.
 */
export function useSchedulePoints(orgId: string) {
  return useQuery({
    queryKey: ["orgs", orgId, "schedule", "points"],
    queryFn: async (): Promise<SchedulePoint[]> => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/schedule/points",
        { params: { path: { org_id: orgId } } },
      );
      return data ?? refused(response, error);
    },
  });
}

/** `YYYY-MM-DD` moved by whole days. */
export function addDays(date: string, days: number): string {
  const d = new Date(`${date}T00:00:00Z`);
  d.setUTCDate(d.getUTCDate() + days);
  return d.toISOString().slice(0, 10);
}

/** The Monday of the week a day belongs to. */
export function mondayOf(date: string): string {
  const weekday = (new Date(`${date}T00:00:00Z`).getUTCDay() + 6) % 7;
  return addDays(date, -weekday);
}

function dayLabel(date: string): string {
  return new Intl.DateTimeFormat("en-GB", {
    weekday: "short",
    day: "numeric",
    month: "short",
    timeZone: "UTC",
  }).format(new Date(`${date}T00:00:00Z`));
}

/** A moment as the point's clock shows it, `HH:MM`. */
export function clock(moment: string, timezone: string): string {
  const options: Intl.DateTimeFormatOptions = {
    hour: "2-digit",
    minute: "2-digit",
    hourCycle: "h23",
  };
  try {
    return new Intl.DateTimeFormat("en-GB", {
      ...options,
      timeZone: timezone,
    }).format(new Date(moment));
  } catch {
    return new Intl.DateTimeFormat("en-GB", options).format(new Date(moment));
  }
}

/** The offset of a timezone from UTC at a moment, in milliseconds. */
function offsetAt(moment: number, timezone: string): number {
  const parts = new Intl.DateTimeFormat("en-US", {
    timeZone: timezone,
    hourCycle: "h23",
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
    second: "2-digit",
  }).formatToParts(new Date(moment));
  const part = (type: string) =>
    Number(parts.find((p) => p.type === type)?.value ?? 0);
  const wall = Date.UTC(
    part("year"),
    part("month") - 1,
    part("day"),
    part("hour"),
    part("minute"),
    part("second"),
  );
  return wall - moment;
}

/** The moment a point's clock shows `HH:MM` on a day, as an ISO timestamp. */
export function instant(date: string, time: string, timezone: string): string {
  const wall = Date.parse(`${date}T${time}:00Z`);
  let moment = wall;
  try {
    moment = wall - offsetAt(wall, timezone);
    moment = wall - offsetAt(moment, timezone);
  } catch {
    // An unknown timezone reads as UTC.
  }
  return new Date(moment).toISOString();
}

/**
 * The moment a point's clock shows `HH:MM` nearest to a reference moment: the day before, the day
 * itself or the day after, so a time just past midnight on a shift running past it lands on the
 * next day.
 */
export function nearest(
  date: string,
  time: string,
  timezone: string,
  reference: string,
): string {
  const target = Date.parse(reference);
  const candidates = [-1, 0, 1, 2].map((d) =>
    instant(addDays(date, d), time, timezone),
  );
  return candidates.reduce((best, c) =>
    Math.abs(Date.parse(c) - target) < Math.abs(Date.parse(best) - target)
      ? c
      : best,
  );
}

export function scheduleAddress(orgId: string, pointId: string): string {
  return `/orgs/${orgId}/points/${pointId}/schedule`;
}

/**
 * `/orgs/{org_id}/schedule`: the choice of a point among those where the person holds `shifts`,
 * straight to the point when there is only one. See docs/web/_index.md#addresses.
 */
export function ChooseSchedule() {
  const { orgId = "" } = useParams();
  const points = useSchedulePoints(orgId);

  if (points.isError) {
    return <p>The schedule is not available.</p>;
  }
  if (points.data === undefined) {
    return <p>Loading…</p>;
  }
  const choice = points.data;
  const only = choice.length === 1 ? choice[0] : undefined;
  if (only !== undefined) {
    return <Navigate replace to={scheduleAddress(orgId, only.id)} />;
  }
  return (
    <div className="flex flex-col gap-3">
      <h1 className="text-xl font-semibold">Schedule</h1>
      {choice.length === 0 && <p>No point whose schedule you can see.</p>}
      <ul className="flex flex-col gap-1">
        {choice.map((p) => (
          <li key={p.id}>
            <Link className="underline" to={scheduleAddress(orgId, p.id)}>
              {p.name}
            </Link>
          </li>
        ))}
      </ul>
    </div>
  );
}

export function useWeek(
  orgId: string,
  pointId: string,
  week: string,
  enabled: boolean,
) {
  return useQuery({
    queryKey: ["orgs", orgId, "points", pointId, "schedule", week],
    enabled,
    queryFn: async (): Promise<PointWeek> => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/points/{point_id}/schedule",
        {
          params: {
            path: { org_id: orgId, point_id: pointId },
            query: { week },
          },
        },
      );
      return data ?? refused(response, error);
    },
  });
}

/** Which cell is being assigned: an employee on a day. */
interface Cell {
  employee: WeekEmployee;
  day: WeekDay;
}

/**
 * Assigning: the role filled in when there is one and the time from the point's hours for that
 * day, both editable. A refusal shows the server's reason. See docs/web/schedule.md#actions.
 */
function Assign({
  orgId,
  pointId,
  cell,
  onDone,
}: {
  orgId: string;
  pointId: string;
  cell: Cell;
  onDone: () => void;
}) {
  const queryClient = useQueryClient();
  const { employee, day } = cell;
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
      return data ?? refused(response, error);
    },
    onSuccess: async () => {
      await queryClient.invalidateQueries({
        queryKey: ["orgs", orgId, "points", pointId, "schedule"],
      });
      onDone();
    },
  });

  function submit(event: FormEvent) {
    event.preventDefault();
    assign.mutate();
  }

  return (
    <form
      aria-label="Assign"
      className="flex flex-col gap-2 rounded-lg border border-gray-200 p-3 text-sm"
      onSubmit={submit}
    >
      <h2 className="font-semibold">
        {employee.name}, {dayLabel(day.date)}
      </h2>
      {employee.roles.length > 1 && (
        <label className="flex flex-col gap-1">
          Role
          <select
            className={input}
            required
            value={roleId}
            onChange={(e) => setRoleId(e.target.value)}
          >
            <option value="">Choose a role</option>
            {employee.roles.map((r) => (
              <option key={r.id} value={r.id}>
                {r.name}
              </option>
            ))}
          </select>
        </label>
      )}
      {only !== undefined && <p>Role: {only.name}</p>}
      <div className="flex flex-wrap gap-3">
        <label className="flex flex-col gap-1">
          From
          <input
            className={input}
            required
            type="time"
            value={from}
            onChange={(e) => setFrom(e.target.value)}
          />
        </label>
        <label className="flex flex-col gap-1">
          To
          <input
            className={input}
            required
            type="time"
            value={to}
            onChange={(e) => setTo(e.target.value)}
          />
        </label>
      </div>
      <p className="text-gray-600">
        An end at or before the start runs past midnight.
      </p>
      <div className="flex gap-3">
        <button className={primary} disabled={assign.isPending} type="submit">
          Assign
        </button>
        <button className="underline" type="button" onClick={onDone}>
          Cancel
        </button>
      </div>
      {assign.isError && <p role="alert">{message(assign.error)}</p>}
    </form>
  );
}

/**
 * The record of an assignment from the form: Did not come takes nothing else; a time equal to the
 * plan is left out, since the plan is the fact unless corrected. Each time is the moment nearest
 * to its planned one, so shifts past midnight read right; an end still at or before the start
 * runs a day later. See docs/operations/staff/shifts.md#shift_assignments.
 */
export function shiftRecord(
  a: WeekAssignment,
  timezone: string,
  form: {
    missed: boolean;
    from: string;
    to: string;
    late: boolean;
    leftEarly: boolean;
  },
): ShiftRecord {
  if (form.missed) {
    return { missed: true };
  }
  const from = nearest(a.date, form.from, timezone, a.planned_from);
  let to = nearest(a.date, form.to, timezone, a.planned_to);
  while (Date.parse(to) <= Date.parse(from)) {
    to = new Date(Date.parse(to) + 24 * 60 * 60 * 1000).toISOString();
  }
  const same = (x: string, y: string) => Date.parse(x) === Date.parse(y);
  return {
    ...(!same(from, a.planned_from) && { actual_from: from }),
    ...(!same(to, a.planned_to) && { actual_to: to }),
    ...(form.late && { late: true }),
    ...(form.leftEarly && { left_early: true }),
  };
}

/**
 * Recording what happened, on the day of the shift or later: Late and Left early with the actual
 * time, both on one assignment if need be; Did not come; or a changed time with no mark. A refusal
 * shows the server's reason. See docs/web/schedule.md#actions.
 */
function RecordForm({
  orgId,
  pointId,
  assignment,
  employee,
  timezone,
  onDone,
}: {
  orgId: string;
  pointId: string;
  assignment: WeekAssignment;
  employee: string;
  timezone: string;
  onDone: () => void;
}) {
  const queryClient = useQueryClient();
  const a = assignment;
  const [missed, setMissed] = useState(a.status === "missed");
  const [from, setFrom] = useState(
    clock(a.actual_from ?? a.planned_from, timezone),
  );
  const [to, setTo] = useState(clock(a.actual_to ?? a.planned_to, timezone));
  const [late, setLate] = useState(a.late);
  const [leftEarly, setLeftEarly] = useState(a.left_early);
  const record = useMutation({
    mutationFn: async () => {
      const { data, error, response } = await client.PUT(
        "/v1/orgs/{org_id}/points/{point_id}/assignments/{assignment_id}/record",
        {
          params: {
            path: { org_id: orgId, point_id: pointId, assignment_id: a.id },
          },
          body: shiftRecord(a, timezone, {
            missed,
            from,
            to,
            late,
            leftEarly,
          }),
        },
      );
      return data ?? refused(response, error);
    },
    onSuccess: async () => {
      await queryClient.invalidateQueries({
        queryKey: ["orgs", orgId, "points", pointId, "schedule"],
      });
      onDone();
    },
  });

  function submit(event: FormEvent) {
    event.preventDefault();
    record.mutate();
  }

  return (
    <form
      aria-label="Record what happened"
      className="flex flex-col gap-2 rounded-lg border border-gray-200 p-3 text-sm"
      onSubmit={submit}
    >
      <h2 className="font-semibold">
        {employee}, {dayLabel(a.date)}, {a.role_name}
      </h2>
      <p>
        Planned {clock(a.planned_from, timezone)}–
        {clock(a.planned_to, timezone)}
      </p>
      <label className="flex items-center gap-2">
        <input
          checked={missed}
          type="checkbox"
          onChange={(e) => setMissed(e.target.checked)}
        />
        Did not come
      </label>
      {!missed && (
        <>
          <div className="flex flex-wrap gap-3">
            <label className="flex flex-col gap-1">
              Actual start
              <input
                className={input}
                required
                type="time"
                value={from}
                onChange={(e) => setFrom(e.target.value)}
              />
            </label>
            <label className="flex flex-col gap-1">
              Actual end
              <input
                className={input}
                required
                type="time"
                value={to}
                onChange={(e) => setTo(e.target.value)}
              />
            </label>
          </div>
          <label className="flex items-center gap-2">
            <input
              checked={late}
              type="checkbox"
              onChange={(e) => setLate(e.target.checked)}
            />
            Late — came after the planned start
          </label>
          <label className="flex items-center gap-2">
            <input
              checked={leftEarly}
              type="checkbox"
              onChange={(e) => setLeftEarly(e.target.checked)}
            />
            Left early — left before the planned end
          </label>
          <p className="text-gray-600">
            A changed time with no mark is a change by agreement.
          </p>
        </>
      )}
      <div className="flex gap-3">
        <button className={primary} disabled={record.isPending} type="submit">
          Record
        </button>
        <button className="underline" type="button" onClick={onDone}>
          Cancel
        </button>
      </div>
      {record.isError && <p role="alert">{message(record.error)}</p>}
    </form>
  );
}

/** An assignment in the grid: the plan, the role, what happened, and the amount. */
export function assignmentText(
  a: WeekAssignment,
  timezone: string,
  money: Money = bare,
): string {
  const marks: string[] = [];
  if (a.status === "missed") {
    marks.push("did not come");
  } else {
    if (a.actual_from !== undefined || a.actual_to !== undefined) {
      marks.push(
        `actual ${clock(a.actual_from ?? a.planned_from, timezone)}–${clock(a.actual_to ?? a.planned_to, timezone)}`,
      );
    }
    if (a.late) {
      marks.push("late");
    }
    if (a.left_early) {
      marks.push("left early");
    }
  }
  return [
    `${clock(a.planned_from, timezone)}–${clock(a.planned_to, timezone)} ${a.role_name}`,
    ...marks,
    ...(a.cost !== undefined ? [money(a.cost)] : []),
  ].join(" · ");
}

/** Marked in the grid: did not come, late or left early. */
function marked(a: WeekAssignment): boolean {
  return a.status === "missed" || a.late || a.left_early;
}

/**
 * `/orgs/{org_id}/points/{point_id}/schedule`: a point's week as a grid. Columns are the seven
 * days with the hours in force and the shift's span; a closed day is shaded but can be assigned.
 * An absence fills the employee's cell and blocks assigning there.
 * Amounts come only with payroll.view, which the server decides. Past weeks are editable. See
 * docs/web/schedule.md.
 */
export function Schedule() {
  const { orgId = "", pointId = "" } = useParams();
  const navigate = useNavigate();
  const [search, setSearch] = useSearchParams();
  const access = useAccess(orgId);
  const points = useSchedulePoints(orgId);
  const point = points.data?.find((p) => p.id === pointId);
  // Every time is on the point's clock, never the browser's: "this week" waits for the point.
  const timezone = point?.timezone ?? browserTimezone();
  const thisWeek = mondayOf(todayIn(timezone));
  const asked = search.get("week");
  const week =
    asked !== null && /^\d{4}-\d{2}-\d{2}$/.test(asked)
      ? mondayOf(asked)
      : thisWeek;
  const grid = useWeek(orgId, pointId, week, points.data !== undefined);
  const [cell, setCell] = useState<Cell | undefined>();
  const [recording, setRecording] = useState<WeekAssignment | undefined>();
  const today = todayIn(timezone);

  const rights =
    access.data === undefined ? [] : rightsAt(access.data, pointId);
  const edit = holds(rights, "shifts", true);
  const choice = points.data ?? [];

  function goTo(monday: string) {
    setCell(undefined);
    setRecording(undefined);
    setSearch(monday === thisWeek ? {} : { week: monday });
  }

  const money = useMoney();
  const data = grid.data;
  const totals = data?.days.some((d) => d.total !== undefined) ?? false;

  return (
    <div className="flex flex-col gap-3">
      <h1 className="text-xl font-semibold">
        Schedule
        {(grid.data?.name ?? point?.name) !== undefined &&
          ` — ${grid.data?.name ?? point?.name}`}
      </h1>
      {choice.length > 1 && (
        <label className="flex items-center gap-2 text-sm">
          Point
          <select
            className={input}
            value={pointId}
            onChange={(e) =>
              navigate(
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
        </label>
      )}
      <div className="flex flex-wrap items-center gap-3 text-sm">
        <button
          className="underline"
          type="button"
          onClick={() => goTo(addDays(week, -7))}
        >
          Previous week
        </button>
        <span>
          {dayLabel(week)} – {dayLabel(addDays(week, 6))}
        </span>
        <button
          className="underline"
          type="button"
          onClick={() => goTo(addDays(week, 7))}
        >
          Next week
        </button>
        {week !== thisWeek && (
          <button
            className="underline"
            type="button"
            onClick={() => goTo(thisWeek)}
          >
            This week
          </button>
        )}
      </div>

      {points.isError && <p role="alert">{message(points.error)}</p>}
      {grid.isError && <p role="alert">{message(grid.error)}</p>}
      {grid.isPending && !points.isError && <p>Loading…</p>}
      {data !== undefined && (
        <div className="overflow-x-auto">
          <table className="min-w-full border-collapse text-sm">
            <thead>
              <tr>
                <th className="p-2 text-left">Employee</th>
                {data.days.map((d) => (
                  <th
                    key={d.date}
                    className={`p-2 text-left align-top ${d.hours === undefined ? "bg-gray-100" : ""}`}
                    scope="col"
                  >
                    <div>{dayLabel(d.date)}</div>
                    <div className="font-normal">
                      {d.hours === undefined
                        ? "closed"
                        : `${d.hours.open}–${d.hours.close}`}
                    </div>
                    {d.shift !== undefined && (
                      <div className="font-normal text-gray-600">
                        Shift {clock(d.shift.starts_at, timezone)}–
                        {clock(d.shift.ends_at, timezone)}
                      </div>
                    )}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {data.employees.length === 0 && (
                <tr>
                  <td className="p-2" colSpan={data.days.length + 1}>
                    Nobody holds a role with an hourly rate at this point this
                    week.
                  </td>
                </tr>
              )}
              {data.employees.map((e) => (
                <tr key={e.id} className="border-t border-gray-200">
                  <th className="p-2 text-left align-top" scope="row">
                    {e.name}
                  </th>
                  {data.days.map((d) => {
                    const absent = absentOn(data.absences, e.id, d.date);
                    return (
                      <td
                        key={d.date}
                        className={`p-2 align-top ${absent ? "bg-amber-100" : d.hours === undefined ? "bg-gray-100" : ""}`}
                      >
                        {absent && <p className="font-medium">Absent</p>}
                        <ul className="flex flex-col gap-1">
                          {data.assignments
                            .filter(
                              (a) =>
                                a.employee_id === e.id && a.date === d.date,
                            )
                            .map((a) => (
                              <li
                                key={a.id}
                                className={
                                  marked(a) ? "font-medium text-red-700" : ""
                                }
                              >
                                {assignmentText(a, timezone, money)}
                                {edit && a.date <= today && (
                                  <>
                                    {" "}
                                    <button
                                      aria-label={`Record ${e.name} on ${dayLabel(d.date)}, ${a.role_name} ${clock(a.planned_from, timezone)}`}
                                      className="text-gray-600 underline"
                                      type="button"
                                      onClick={() => {
                                        setCell(undefined);
                                        setRecording(a);
                                      }}
                                    >
                                      Record
                                    </button>
                                  </>
                                )}
                              </li>
                            ))}
                        </ul>
                        {edit && !absent && (
                          <button
                            aria-label={`Assign ${e.name} on ${dayLabel(d.date)}`}
                            className="text-gray-600 underline"
                            type="button"
                            onClick={() => {
                              setRecording(undefined);
                              setCell({ employee: e, day: d });
                            }}
                          >
                            +
                          </button>
                        )}
                      </td>
                    );
                  })}
                </tr>
              ))}
            </tbody>
            {totals && (
              <tfoot>
                <tr className="border-t border-gray-200">
                  <th className="p-2 text-left" scope="row">
                    Total
                  </th>
                  {data.days.map((d) => (
                    <td key={d.date} className="p-2">
                      {money(d.total)}
                    </td>
                  ))}
                </tr>
              </tfoot>
            )}
          </table>
        </div>
      )}
      {edit && cell !== undefined && (
        <Assign
          key={`${cell.employee.id}/${cell.day.date}`}
          cell={cell}
          orgId={orgId}
          pointId={pointId}
          onDone={() => setCell(undefined)}
        />
      )}
      {edit && recording !== undefined && (
        <RecordForm
          key={recording.id}
          assignment={recording}
          employee={
            data?.employees.find((e) => e.id === recording.employee_id)?.name ??
            ""
          }
          orgId={orgId}
          pointId={pointId}
          timezone={timezone}
          onDone={() => setRecording(undefined)}
        />
      )}
    </div>
  );
}
