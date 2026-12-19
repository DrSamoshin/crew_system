import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import { client } from "../lib/client";
import { invitationRefusal } from "./Invite";

export type Status = "valid" | "used" | "expired" | "revoked";

/** The invitation's status; null when there is no such code. */
export function useRegistration(code: string) {
  return useQuery({
    queryKey: ["registration-invitations", code],
    queryFn: async (): Promise<Status | null> => {
      const { data, response } = await client.GET(
        "/v1/registration-invitations/{code}",
        { params: { path: { code } } },
      );
      if (data !== undefined) {
        return data.status;
      }
      if (response.status === 404) {
        return null;
      }
      throw new Error("invitation request failed");
    },
  });
}

type Result =
  | { kind: "created"; id: string }
  | { kind: "failed"; status: Exclude<Status, "valid"> }
  | { kind: "name" };

/** Creates the organisation with the invitation: the name goes in when it is called. */
export function useCreateOrganisation(code: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (name: string): Promise<Result> => {
      const { data, error, response } = await client.POST(
        "/v1/registration-invitations/{code}/accept",
        { params: { path: { code } }, body: { name: name.trim() } },
      );
      if (data !== undefined) {
        return { kind: "created", id: data.id };
      }
      const status = invitationRefusal(error);
      if (
        response.status === 409 &&
        (status === "used" || status === "expired" || status === "revoked")
      ) {
        return { kind: "failed", status };
      }
      if (response.status === 400) {
        return { kind: "name" };
      }
      throw new Error("registration failed");
    },
    onSuccess: async (result) => {
      if (result.kind === "created") {
        // The new organisation is among the user's from now on.
        await queryClient.invalidateQueries({ queryKey: ["me"] });
      }
    },
  });
}
