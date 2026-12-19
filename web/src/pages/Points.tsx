import { useQuery } from "@tanstack/react-query";

import type { components } from "../api/schema";
import { client } from "../lib/client";
import { type WeekHours } from "../lib/hours";
import { useAccess } from "../lib/queries";

export type Point = components["schemas"]["Point"];

// A refused request and what it says: the code's sentence in the interface's language, or the
// server's text while the languages feature is off. See lib/errors.ts.
import { message, refused } from "../lib/errors";

export { message, refused };

export function usePoints(orgId: string) {
  return useQuery({
    queryKey: ["orgs", orgId, "points"],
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
 * Whether the user holds org.points.view and org.points.edit. Without view the screen shows
 * nothing: the list would carry no status, and the card's hours need it. The server checks every
 * change.
 */
export function useRights(orgId: string): { view: boolean; edit: boolean } {
  const access = useAccess(orgId);
  const held = (r: string) =>
    access.data?.rights.some((e) => e.right === r) ?? false;
  return { view: held("org.points.view"), edit: held("org.points.edit") };
}

/** The day after a `YYYY-MM-DD` day. */
export function dayAfter(d: string): string {
  const t = new Date(`${d}T00:00:00Z`);
  t.setUTCDate(t.getUTCDate() + 1);
  return t.toISOString().slice(0, 10);
}

function status(p: Point): string {
  switch (p.status) {
    case "opens":
      return `opens on ${p.opens_on ?? ""}`;
    case "closed":
      return `closed since ${p.closes_on ?? ""}`;
    default:
      return "working";
  }
}

export const weekdaysOpen: WeekHours = {
  monday: { open: "08:00", close: "20:00" },
  tuesday: { open: "08:00", close: "20:00" },
  wednesday: { open: "08:00", close: "20:00" },
  thursday: { open: "08:00", close: "20:00" },
  friday: { open: "08:00", close: "20:00" },
};

export function useHours(orgId: string, pointId: string) {
  return useQuery({
    queryKey: ["orgs", orgId, "points", pointId, "hours"],
    queryFn: async () => {
      const { data } = await client.GET(
        "/v1/orgs/{org_id}/points/{point_id}/hours",
        { params: { path: { org_id: orgId, point_id: pointId } } },
      );
      if (data === undefined) {
        throw new Error("hours request failed");
      }
      return data;
    },
  });
}
