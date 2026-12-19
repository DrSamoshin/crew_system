import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect, useRef } from "react";
import { Navigate, useParams } from "react-router";

import type { components } from "../api/schema";
import { client } from "../lib/client";
import { useSession } from "../lib/queries";
import { SignInButtons } from "./SignIn";

export type Info = components["schemas"]["EmployeeInvitationInfo"];
export type Refusal = components["schemas"]["InvitationRefusal"]["status"];

// Each failure has its own plain message, with no technical detail. See
// docs/web/sign-in.md#an-employees-invitation.
const failures: Record<Refusal, string> = {
  expired: "This invitation has expired. Ask for a new invitation.",
  used: "This invitation has been used.",
  revoked: "This invitation has been withdrawn. Ask for a new invitation.",
  deactivated: "This organisation is not available.",
  linked: "This employee is already linked to an account.",
  other_employee:
    "This account is already another employee of the organisation. Sign in with another account or ask the manager.",
};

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

/** After signing in the user is linked at once, then lands as after an ordinary sign-in. */
function Accept({ code }: { code: string }) {
  const accept = useAcceptOnce(code);
  if (accept.data?.kind === "linked") {
    return <Navigate to="/" replace />;
  }
  if (accept.data?.kind === "refused") {
    return <p>{failures[accept.data.status]}</p>;
  }
  if (accept.isError) {
    return <p>Something went wrong. Try again later.</p>;
  }
  return <p className="text-sm text-gray-500">Linking your account…</p>;
}

/**
 * `/invite/{code}`: links a user to an employee. Before signing in it says where it leads, with
 * the sign-in buttons; after, the user is linked and lands in the organisation. Built for a phone
 * first. See docs/web/sign-in.md#an-employees-invitation.
 */
export function Invite() {
  const { code = "" } = useParams();
  const session = useSession();
  const invitation = useInvitation(code);

  let body;
  if (invitation.isError || session.isError) {
    body = <p>Something went wrong.</p>;
  } else if (invitation.data === undefined || session.data === undefined) {
    body = <p className="text-sm text-gray-500">Loading…</p>;
  } else if (invitation.data === null) {
    body = <p>This invitation link is not valid.</p>;
  } else if (invitation.data.status !== "valid") {
    body = <p>{failures[invitation.data.status]}</p>;
  } else if (!session.data) {
    body = (
      <>
        <p>
          {invitation.data.organisation} invites you as{" "}
          {invitation.data.employee}
        </p>
        <SignInButtons page={`/invite/${code}`} />
      </>
    );
  } else {
    body = <Accept code={code} />;
  }

  return (
    <main className="mx-auto flex min-h-svh max-w-sm flex-col justify-center gap-4 p-6">
      <h1 className="text-2xl font-semibold">Invitation</h1>
      {body}
    </main>
  );
}
