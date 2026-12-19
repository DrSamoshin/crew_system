import { useQuery } from "@tanstack/react-query";

import type { components } from "../api/schema";
import { client } from "../lib/client";

export type Role = components["schemas"]["Role"];
export type RightsFeature = components["schemas"]["RightsFeature"];
export type Level = Role["level"];
export type Grant = "none" | "view" | "edit";

// A refused request and what it says: the code's sentence in the interface's language, or the
// server's text while the languages feature is off. See lib/errors.ts.
import { message, refused } from "../lib/errors";

export { message, refused };

export function useRoles(orgId: string, enabled: boolean) {
  return useQuery({
    queryKey: ["orgs", orgId, "roles"],
    enabled,
    queryFn: async () => {
      const { data } = await client.GET("/v1/orgs/{org_id}/roles", {
        params: { path: { org_id: orgId } },
      });
      if (data === undefined) {
        throw new Error("roles request failed");
      }
      return data;
    },
  });
}

export function useCatalogue(orgId: string, enabled: boolean) {
  return useQuery({
    queryKey: ["orgs", orgId, "rights"],
    enabled,
    queryFn: async () => {
      const { data } = await client.GET("/v1/orgs/{org_id}/rights", {
        params: { path: { org_id: orgId } },
      });
      if (data === undefined) {
        throw new Error("rights request failed");
      }
      return data;
    },
  });
}

/** A feature's grant in a set of rights: edit lists its view too. */
export function grantOf(f: RightsFeature, rights: Set<string>): Grant {
  const [view, edit] = f.rights;
  if (edit !== undefined && rights.has(edit)) {
    return "edit";
  }
  return view !== undefined && rights.has(view) ? "view" : "none";
}

/** The rights of a grant: view, or view and edit. */
export function rightsOf(f: RightsFeature, g: Grant): string[] {
  const [view, edit] = f.rights;
  if (g === "none" || view === undefined) {
    return [];
  }
  return g === "edit" && edit !== undefined ? [view, edit] : [view];
}
