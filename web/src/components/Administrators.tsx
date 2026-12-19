import { useQuery } from "@tanstack/react-query";

import type { components } from "../api/schema";
import { client } from "../lib/client";

type User = components["schemas"]["PlatformUser"];

/** The current administrators, or null without admins.view. */
export function useAdministrators() {
  return useQuery({
    queryKey: ["platform", "administrators"],
    queryFn: async (): Promise<User[] | null> => {
      const { data, response } = await client.GET(
        "/v1/platform/administrators",
      );
      if (data !== undefined) {
        return data;
      }
      if (response.status === 404) {
        return null;
      }
      throw new Error("administrators request failed");
    },
  });
}

export function useUsers(search: string) {
  return useQuery({
    queryKey: ["platform", "users", search],
    enabled: search !== "",
    queryFn: async () => {
      const { data } = await client.GET("/v1/platform/users", {
        params: { query: { search } },
      });
      if (data === undefined) {
        throw new Error("users request failed");
      }
      return data;
    },
  });
}
