import { useQuery, useQueryClient } from "@tanstack/react-query";

import type { components } from "../api/schema";
import { client } from "../lib/client";

type MyAccess = components["schemas"]["MyAccess"];

export function useCard(orgId: string, employeeId: string, enabled: boolean) {
  return useQuery({
    queryKey: ["orgs", orgId, "staff", employeeId, "card"],
    enabled,
    queryFn: async () => {
      const { data } = await client.GET(
        "/v1/orgs/{org_id}/staff/{employee_id}",
        { params: { path: { org_id: orgId, employee_id: employeeId } } },
      );
      if (data === undefined) {
        throw new Error("employee request failed");
      }
      return data;
    },
  });
}

/** Every right the user holds for the organisation, and those of their point roles by point. */
export function rightsOf(access: MyAccess | undefined) {
  const org = new Set(access?.rights.map((r) => r.right) ?? []);
  const points = new Map(
    (access?.points ?? []).map((p) => [p.point_id, new Set(p.rights)]),
  );
  const at = (right: string, pointId: string) =>
    org.has(right) || (points.get(pointId)?.has(right) ?? false);
  const anywhere = (right: string) =>
    org.has(right) || [...points.values()].some((s) => s.has(right));
  return { org, at, anywhere };
}

/**
 * Whether pay may be set: payroll.edit in the role's scope — org.payroll.edit for an organisation
 * role, point.payroll.edit at every point of a point role. See docs/web/staff.md#rights-on-this-screen.
 */
export function payEditable(
  access: MyAccess | undefined,
  level: "org" | "point",
  points: string[],
): boolean {
  const r = rightsOf(access);
  if (r.org.has("org.payroll.edit")) {
    return true;
  }
  return (
    level === "point" &&
    points.length > 0 &&
    points.every((p) => r.at("point.payroll.edit", p))
  );
}

/** Invalidates the employees list and every card after a change. */
export function useStaffChange(orgId: string) {
  const queryClient = useQueryClient();
  return () =>
    queryClient.invalidateQueries({ queryKey: ["orgs", orgId, "staff"] });
}
