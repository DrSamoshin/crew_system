import { useQuery } from "@tanstack/react-query";

import type { components } from "../api/schema";
import { client } from "../lib/client";
import { refused } from "./Staff";

type MyAccess = components["schemas"]["MyAccess"];
type SchedulePoint = components["schemas"]["SchedulePoint"];
type PointWeek = components["schemas"]["PointWeek"];
type OrgWeek = components["schemas"]["OrgWeek"];
type WeekAssignment = components["schemas"]["WeekAssignment"];
type ShiftRecord = components["schemas"]["ShiftRecord"];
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

/**
 * The week of every point where the person holds shifts, in one list of employees (the
 * schedule_all_points feature); its events are chosen on the reader's clock, `timezone`. See
 * docs/web/schedule.md#all-points.
 */
export function useOrgWeek(
  orgId: string,
  week: string,
  timezone: string,
  enabled: boolean,
) {
  return useQuery({
    queryKey: ["orgs", orgId, "schedule", "all", week, timezone],
    enabled,
    queryFn: async (): Promise<OrgWeek> => {
      const { data, error, response } = await client.GET(
        "/v1/orgs/{org_id}/schedule",
        { params: { path: { org_id: orgId }, query: { week, timezone } } },
      );
      return data ?? refused(response, error);
    },
  });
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
