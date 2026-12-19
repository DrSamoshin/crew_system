import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { Navigate, useParams } from "react-router";

import { client } from "../lib/client";
import { useSession } from "../lib/queries";
import { invitationRefusal } from "./Invite";
import { SignInButtons } from "./SignIn";

export type Status = "valid" | "used" | "expired" | "revoked";

// Each failure has its own plain message, with no technical detail. See
// docs/web/sign-in.md#an-employees-invitation.
const failures: Record<Exclude<Status, "valid">, string> = {
  expired: "This invitation has expired. Ask for a new invitation.",
  used: "This invitation has been used.",
  revoked: "This invitation has been withdrawn. Ask for a new invitation.",
};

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

/** After signing in: one field, the organisation's name, and Create. */
function CreateOrganisation({ code }: { code: string }) {
  const [name, setName] = useState("");
  const create = useCreateOrganisation(code);

  const result = create.data;
  if (result?.kind === "created") {
    // The owner lands in the Organisation section, to create the first point.
    return <Navigate to={`/orgs/${result.id}/points`} replace />;
  }
  if (result?.kind === "failed") {
    return <p>{failures[result.status]}</p>;
  }
  return (
    <form
      className="flex flex-col gap-4"
      onSubmit={(e) => {
        e.preventDefault();
        create.mutate(name);
      }}
    >
      <label className="flex flex-col gap-1">
        <span className="font-medium">Organisation name</span>
        <input
          className="rounded-lg border border-gray-300 px-3 py-2"
          maxLength={100}
          required
          value={name}
          onChange={(e) => setName(e.target.value)}
        />
      </label>
      {result?.kind === "name" && <p>Enter a name of up to 100 characters.</p>}
      {create.isError && <p>Something went wrong. Try again.</p>}
      <button
        className="rounded-lg bg-black px-4 py-3 font-medium text-white disabled:opacity-50"
        disabled={create.isPending || name.trim() === ""}
        type="submit"
      >
        Create
      </button>
    </form>
  );
}

/**
 * `/register/{code}`: creates an organisation. Before signing in it invites the person to create
 * one, with the sign-in buttons; after, one field and Create. Built for a phone first.
 * See docs/web/sign-in.md#registering-an-organisation.
 */
export function Register() {
  const { code = "" } = useParams();
  const session = useSession();
  const invitation = useRegistration(code);

  let body;
  if (invitation.isError || session.isError) {
    body = <p>Something went wrong.</p>;
  } else if (invitation.data === undefined || session.data === undefined) {
    body = <p className="text-sm text-gray-500">Loading…</p>;
  } else if (invitation.data === null) {
    body = <p>This invitation link is not valid.</p>;
  } else if (invitation.data !== "valid") {
    body = <p>{failures[invitation.data]}</p>;
  } else if (!session.data) {
    body = (
      <>
        <p>
          You are invited to create your organisation in Crew System. Sign in to
          start.
        </p>
        <SignInButtons page={`/register/${code}`} />
      </>
    );
  } else {
    body = <CreateOrganisation code={code} />;
  }

  return (
    <main className="mx-auto flex min-h-svh max-w-sm flex-col justify-center gap-4 p-6">
      <h1 className="text-2xl font-semibold">Create an organisation</h1>
      {body}
    </main>
  );
}
