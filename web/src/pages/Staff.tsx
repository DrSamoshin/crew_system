import { useQuery } from "@tanstack/react-query";

import type { components } from "../api/schema";
import { client } from "../lib/client";

type MyAccess = components["schemas"]["MyAccess"];

// A refused request and what it says: the code's sentence in the interface's language. See
// lib/errors.ts.
import { message, refused } from "../lib/errors";

export { message, refused };

/** The list's filters: a point, a role, and former employees alone or the others. */
export interface Filter {
  pointId: string;
  roleId: string;
  former: boolean;
}

export function useEmployees(orgId: string, filter: Filter, enabled: boolean) {
  return useQuery({
    queryKey: ["orgs", orgId, "staff", filter],
    enabled,
    // While a filter changes the previous list stays, and the filters with it; former employees and
    // the others are never shown for each other.
    placeholderData: (previous, query) =>
      (query?.queryKey[3] as Filter | undefined)?.former === filter.former
        ? previous
        : undefined,
    queryFn: async () => {
      const { data } = await client.GET("/v1/orgs/{org_id}/staff", {
        params: {
          path: { org_id: orgId },
          query: {
            ...(filter.pointId !== "" && { point_id: filter.pointId }),
            ...(filter.roleId !== "" && { role_id: filter.roleId }),
            ...(filter.former && { former: true }),
          },
        },
      });
      if (data === undefined) {
        throw new Error("staff request failed");
      }
      return data;
    },
  });
}

export function usePoints(orgId: string, enabled: boolean) {
  return useQuery({
    queryKey: ["orgs", orgId, "points"],
    enabled,
    queryFn: async () => {
      const { data } = await client.GET("/v1/orgs/{org_id}/points", {
        params: { path: { org_id: orgId } },
      });
      if (data === undefined) {
        throw new Error("points request failed");
      }
      return data;
    },
  });
}

/**
 * Whether the user may see and change employees: staff.view or staff.edit for the organisation or
 * at any point. The server checks every request and narrows the list to the user's scope.
 */
export function staffRights(access: MyAccess | undefined): {
  view: boolean;
  edit: boolean;
} {
  const held = new Set([
    ...(access?.rights.map((r) => r.right) ?? []),
    ...(access?.points.flatMap((p) => p.rights) ?? []),
  ]);
  return {
    view: held.has("org.staff.view") || held.has("point.staff.view"),
    edit: held.has("org.staff.edit") || held.has("point.staff.edit"),
  };
}
