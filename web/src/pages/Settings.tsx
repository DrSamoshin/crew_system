import { useQuery } from "@tanstack/react-query";

import type { components } from "../api/schema";
import { client } from "../lib/client";

export type OrganisationSettings =
  components["schemas"]["OrganisationSettings"];

/** Today as the UTC day: an organisation has no timezone. */
export function utcToday(now = new Date()): string {
  return now.toISOString().slice(0, 10);
}

// A refused request and what it says: the code's sentence in the interface's language, or the
// server's text while the languages feature is off. See lib/errors.ts.
import { message, refused } from "../lib/errors";

export { message, refused };

export function useSettings(orgId: string, enabled: boolean) {
  return useQuery({
    queryKey: ["orgs", orgId, "settings"],
    enabled,
    queryFn: async () => {
      const { data } = await client.GET("/v1/orgs/{org_id}/settings", {
        params: { path: { org_id: orgId } },
      });
      if (data === undefined) {
        throw new Error("settings request failed");
      }
      return data;
    },
  });
}
