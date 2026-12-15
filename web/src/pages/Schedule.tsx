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
import { browserTimezone, todayIn } from "../lib/hours";
import { useAccess } from "../lib/queries";
import { input, message, primary, refused, usePoints } from "./Staff";

type MyAccess = components["schemas"]["MyAccess"];
type Point = components["schemas"]["Point"];
type PointWeek = components["schemas"]["PointWeek"];
type WeekDay = components["schemas"]["WeekDay"];
type WeekEmployee = components["schemas"]["WeekEmployee"];
type WeekAssignment = components["schemas"]["WeekAssignment"];

// A right is `<level>.<feature>.<view|edit>`; `edit` lists its `view` too. See
// docs/operations/access/rights-and-roles.md#rights.
function rightsAt(access: MyAccess, pointId: string): string[] {
  return [
    ...access.rights.map((r) => r.right),
    ...(access.points.find((p) => p.point_id === pointId)?.rights ?? []),
  ];
}

function holds(rights: string[], feature: string, edit = false): boolean {
  return rights.some((r) => {
    const [, f, action] = r.split(".");
    return f === feature && (!edit || action === "edit");
  });
}

/** The points whose schedule the person may see: where they hold `shifts`. */
function schedulePoints(access: MyAccess, points: Point[]): Point[] {
  return points.filter((p) => holds(rightsAt(access, p.id), "shifts"));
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

function scheduleAddress(orgId: string, pointId: string): string {
  return `/orgs/${orgId}/points/${pointId}/schedule`;
}

/**
 * `/orgs/{org_id}/schedule`: the choice of a point among those where the person holds `shifts`,
 * straight to the point when there is only one. See docs/web/_index.md#addresses.
 */
export function ChooseSchedule() {
  const { orgId = "" } = useParams();
  const access = useAccess(orgId);
  const points = usePoints(orgId, true);

  if (access.isError || points.isError) {
    return <p>The schedule is not available.</p>;
  }
  if (access.data === undefined || points.data === undefined) {
    return <p>Loading…</p>;
  }
  const choice = schedulePoints(access.data, points.data);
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

function useWeek(orgId: string, pointId: string, week: string) {
  return useQuery({
    queryKey: ["orgs", orgId, "points", pointId, "schedule", week],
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

// What happened — marks and actual times — is shown with recording it (#138).
function assignmentText(a: WeekAssignment, timezone: string): string {
  return [
    `${clock(a.planned_from, timezone)}–${clock(a.planned_to, timezone)} ${a.role_name}`,
    ...(a.cost !== undefined ? [a.cost] : []),
  ].join(" · ");
}

/**
 * `/orgs/{org_id}/points/{point_id}/schedule`: a point's week as a grid. Columns are the seven
 * days with the hours in force and the shift's span; a closed day is shaded but can be assigned.
 * Amounts come only with payroll.view, which the server decides. Past weeks are editable. See
 * docs/web/schedule.md.
 */
export function Schedule() {
  const { orgId = "", pointId = "" } = useParams();
  const navigate = useNavigate();
  const [search, setSearch] = useSearchParams();
  const access = useAccess(orgId);
  const points = usePoints(orgId, true);
  const point = points.data?.find((p) => p.id === pointId);
  const timezone = point?.timezone ?? browserTimezone();
  const thisWeek = mondayOf(todayIn(timezone));
  const asked = search.get("week");
  const week =
    asked !== null && /^\d{4}-\d{2}-\d{2}$/.test(asked)
      ? mondayOf(asked)
      : thisWeek;
  const grid = useWeek(orgId, pointId, week);
  const [cell, setCell] = useState<Cell | undefined>();

  const rights =
    access.data === undefined ? [] : rightsAt(access.data, pointId);
  const edit = holds(rights, "shifts", true);
  const choice =
    access.data === undefined || points.data === undefined
      ? []
      : schedulePoints(access.data, points.data);

  function goTo(monday: string) {
    setCell(undefined);
    setSearch(monday === thisWeek ? {} : { week: monday });
  }

  const data = grid.data;
  const totals = data?.days.some((d) => d.total !== undefined) ?? false;

  return (
    <div className="flex flex-col gap-3">
      <h1 className="text-xl font-semibold">
        Schedule{point !== undefined && ` — ${point.name}`}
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

      {grid.isError && <p role="alert">{message(grid.error)}</p>}
      {grid.isPending && <p>Loading…</p>}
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
                  {data.days.map((d) => (
                    <td
                      key={d.date}
                      className={`p-2 align-top ${d.hours === undefined ? "bg-gray-100" : ""}`}
                    >
                      <ul className="flex flex-col gap-1">
                        {data.assignments
                          .filter(
                            (a) => a.employee_id === e.id && a.date === d.date,
                          )
                          .map((a) => (
                            <li key={a.id}>{assignmentText(a, timezone)}</li>
                          ))}
                      </ul>
                      {edit && (
                        <button
                          aria-label={`Assign ${e.name} on ${dayLabel(d.date)}`}
                          className="text-gray-600 underline"
                          type="button"
                          onClick={() => setCell({ employee: e, day: d })}
                        >
                          +
                        </button>
                      )}
                    </td>
                  ))}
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
                      {d.total}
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
    </div>
  );
}
