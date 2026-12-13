import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Navigate, useNavigate } from "react-router";

import { client } from "../lib/client";
import { signOut, token } from "../lib/session";

/** The user's menu in the top bar, with sign-out. */
function UserMenu() {
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  return (
    <header className="flex justify-end border-b border-gray-200 p-3">
      <button
        className="text-sm text-gray-700 underline"
        type="button"
        onClick={async () => {
          try {
            await signOut();
          } finally {
            // Nothing of the previous user stays on a shared device.
            queryClient.clear();
            navigate("/sign-in", { replace: true });
          }
        }}
      >
        Sign out
      </button>
    </header>
  );
}

/**
 * Where a sign-in lands. Without a session it sends the person to sign in; a user with no
 * organisation and no platform role is told to ask their manager for an invitation. Landing in an
 * organisation and choosing one come with that screen.
 */
export function Home() {
  const session = useQuery({
    queryKey: ["session"],
    queryFn: async () => (await token()) !== null,
  });
  const mine = useQuery({
    queryKey: ["me", "organisations"],
    enabled: session.data === true,
    queryFn: async () => {
      const { data } = await client.GET("/v1/me/organisations");
      if (data === undefined) {
        throw new Error("organisations request failed");
      }
      return data;
    },
  });

  if (session.data === false) {
    return <Navigate to="/sign-in" replace />;
  }
  if (session.data !== true) {
    return <p className="p-6 text-sm text-gray-500">Loading…</p>;
  }
  // The user's menu, with sign-out, is there whatever the organisations request answers.
  const none =
    mine.data !== undefined &&
    !mine.data.platform &&
    mine.data.organisations.length === 0;
  return (
    <div className="min-h-svh">
      <UserMenu />
      <main className="mx-auto max-w-xl p-6">
        {mine.isError && <p>Something went wrong.</p>}
        {mine.isPending && <p className="text-sm text-gray-500">Loading…</p>}
        {none && (
          <p>
            You have access to no organisation yet. Ask your manager for an
            invitation.
          </p>
        )}
      </main>
    </div>
  );
}
