import { keepPreviousData, useQuery } from "@tanstack/react-query";

import type { components } from "../api/schema";
import { client } from "../lib/client";

type Organisation = components["schemas"]["PlatformOrganisation"];
type Invitation = components["schemas"]["RegistrationInvitation"];

/** The platform's organisations, or null without a platform role that sees them. */
export function usePlatformOrganisations(enabled: boolean, search: string) {
  return useQuery({
    queryKey: ["platform", "organisations", search],
    enabled,
    // While a search is typed the previous list stays.
    placeholderData: keepPreviousData,
    queryFn: async (): Promise<Organisation[] | null> => {
      const { data, response } = await client.GET(
        "/v1/platform/organisations",
        { params: { query: search === "" ? {} : { search } } },
      );
      if (data !== undefined) {
        return data;
      }
      if (response.status === 404) {
        return null;
      }
      throw new Error("organisations request failed");
    },
  });
}

/**
 * The registration invitations, or null without orgs.edit: the list needs that right, so its
 * answer also says whether the user may change organisations. The server checks every action.
 */
export function useInvitations(enabled: boolean) {
  return useQuery({
    queryKey: ["platform", "registration-invitations"],
    enabled,
    queryFn: async (): Promise<Invitation[] | null> => {
      const { data, response } = await client.GET(
        "/v1/platform/registration-invitations",
      );
      if (data !== undefined) {
        return data;
      }
      if (response.status === 404) {
        return null;
      }
      throw new Error("invitations request failed");
    },
  });
}
