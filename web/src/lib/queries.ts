import { keepPreviousData, useQuery } from "@tanstack/react-query";

import type { components } from "../api/schema";
import { client } from "./client";
import { refused } from "./errors";
import { token } from "./session";

/** Whether there is a session: true, false, or undefined while it is being checked. */
export function useSession() {
  return useQuery({
    queryKey: ["session"],
    queryFn: async () => (await token()) !== null,
  });
}

/** The sign-in providers that are on, Google first; public, read before signing in. */
export function useSignInProviders() {
  return useQuery({
    queryKey: ["auth", "providers"],
    staleTime: Infinity,
    queryFn: async () => {
      const { data } = await client.GET("/v1/auth/providers");
      if (data === undefined) {
        throw new Error("providers request failed");
      }
      return data;
    },
  });
}

/** The organisations the user may enter; an administrator may narrow them by name. */
export function useMyOrganisations(enabled = true, search = "") {
  return useQuery({
    queryKey: ["me", "organisations", search],
    enabled,
    // While a search is typed the previous list stays.
    placeholderData: keepPreviousData,
    queryFn: async () => {
      const { data } = await client.GET("/v1/me/organisations", {
        params: { query: search === "" ? {} : { search } },
      });
      if (data === undefined) {
        throw new Error("organisations request failed");
      }
      return data;
    },
  });
}

/** What the user may do in the organisation, for hiding what they cannot do. */
export function useAccess(orgId: string, enabled = true) {
  return useQuery({
    queryKey: ["orgs", orgId, "me", "access"],
    enabled,
    queryFn: async () => {
      const { data } = await client.GET("/v1/orgs/{org_id}/me/access", {
        params: { path: { org_id: orgId } },
      });
      if (data === undefined) {
        throw new Error("access request failed");
      }
      return data;
    },
  });
}

/**
 * Who is signed in: the user's id, display name and, with the me_email feature, email; the same in
 * every organisation.
 */
export function useMe(enabled = true) {
  return useQuery({
    queryKey: ["me"],
    enabled,
    queryFn: async () => {
      const { data } = await client.GET("/v1/me");
      if (data === undefined) {
        throw new Error("me request failed");
      }
      return data;
    },
  });
}

/**
 * The user's live connections, or null when Claude is not theirs: claude held in no organisation
 * answers 404. The user's menu shows Claude only while it is theirs.
 */
export function useMyClaude(enabled = true) {
  return useQuery({
    queryKey: ["me", "claude"],
    enabled,
    queryFn: async (): Promise<
      components["schemas"]["ClaudeConnection"][] | null
    > => {
      const { data, error, response } = await client.GET("/v1/me/claude");
      if (response.status === 404) {
        return null;
      }
      return data ?? refused(response, error);
    },
  });
}
