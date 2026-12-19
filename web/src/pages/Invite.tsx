import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect, useRef } from "react";

import type { components } from "../api/schema";
import { client } from "../lib/client";

export type Info = components["schemas"]["EmployeeInvitationInfo"];
export type Refusal = components["schemas"]["InvitationRefusal"]["status"];

/**
 * The invitation's refusal from a 409's body: its status, or with the languages feature its code
 * (`invitation_expired` and so on). See docs/web/languages.md#errors-from-the-server.
 */
export function invitationRefusal(body: unknown): Refusal | undefined {
  if (typeof body !== "object" || body === null) {
    return undefined;
  }
  if ("status" in body && typeof body.status === "string") {
    return body.status as Refusal;
  }
  if (
    "code" in body &&
    typeof body.code === "string" &&
    body.code.startsWith("invitation_")
  ) {
    const status = body.code.slice("invitation_".length);
    return (REFUSALS as readonly string[]).includes(status)
      ? (status as Refusal)
      : undefined;
  }
  return undefined;
}

const REFUSALS: readonly Refusal[] = [
  "expired",
  "used",
  "revoked",
  "deactivated",
  "linked",
  "other_employee",
];

/** The invitation as its code says; null when there is no such code. */
export function useInvitation(code: string) {
  return useQuery({
    queryKey: ["invitations", code],
    queryFn: async (): Promise<Info | null> => {
      const { data, response } = await client.GET("/v1/invitations/{code}", {
        params: { path: { code } },
      });
      if (data !== undefined) {
        return data;
      }
      if (response.status === 404) {
        return null;
      }
      throw new Error("invitation request failed");
    },
  });
}

type Result = { kind: "linked" } | { kind: "refused"; status: Refusal };

/** Accepts the invitation once, as soon as it is called: an invitation is single use. */
export function useAcceptOnce(code: string) {
  const queryClient = useQueryClient();
  const accept = useMutation({
    mutationFn: async (): Promise<Result> => {
      const { data, error, response } = await client.POST(
        "/v1/invitations/{code}/accept",
        { params: { path: { code } } },
      );
      if (data !== undefined) {
        return { kind: "linked" };
      }
      const refusal = invitationRefusal(error);
      if (response.status === 409 && refusal !== undefined) {
        return { kind: "refused", status: refusal };
      }
      throw new Error("accepting failed");
    },
    onSuccess: async (result) => {
      if (result.kind === "linked") {
        // The organisation is among the user's from now on.
        await queryClient.invalidateQueries({ queryKey: ["me"] });
      }
    },
  });
  // An invitation is single use: it is sent once, even when an effect runs twice.
  const sent = useRef(false);
  const { mutate } = accept;
  useEffect(() => {
    if (!sent.current) {
      sent.current = true;
      mutate();
    }
  }, [mutate]);
  return accept;
}
