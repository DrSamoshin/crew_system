import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";

import type { components } from "../api/schema";
import { client } from "../lib/client";
import { userId } from "../lib/session";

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

/** The signed-in user's id, to never offer removing oneself. */
function useMe() {
  return useQuery({ queryKey: ["me", "id"], queryFn: userId });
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

function who(u: User): string {
  return u.email === undefined ? u.name : `${u.name} · ${u.email}`;
}

/** Appoint: search users by name or email; a user exists only after signing in once. */
function Appoint({ current }: { current: User[] }) {
  const [search, setSearch] = useState("");
  const users = useUsers(search.trim());
  const queryClient = useQueryClient();
  const appoint = useMutation({
    mutationFn: async (id: string) => {
      const { response } = await client.POST("/v1/platform/administrators", {
        body: { user_id: id },
      });
      // 409: already an administrator; the list is read again either way.
      if (!response.ok && response.status !== 409) {
        throw new Error("appoint failed");
      }
    },
    onSuccess: () => setSearch(""),
    onSettled: () =>
      queryClient.invalidateQueries({
        queryKey: ["platform", "administrators"],
      }),
  });
  const appointed = new Set(current.map((u) => u.id));

  return (
    <div className="flex flex-col gap-2">
      <input
        aria-label="Search users by name or email"
        className="w-full rounded border border-gray-300 px-3 py-2"
        placeholder="Appoint: search by name or email"
        type="search"
        value={search}
        onChange={(e) => setSearch(e.target.value)}
      />
      <p className="text-sm text-gray-500">
        A person appears here only after signing in once.
      </p>
      {users.isError && <p>Something went wrong.</p>}
      {appoint.isError && <p role="alert">Something went wrong. Try again.</p>}
      <ul className="flex flex-col gap-2">
        {users.data
          ?.filter((u) => !appointed.has(u.id))
          .map((u) => (
            <li
              key={u.id}
              aria-label={u.name}
              className="flex items-baseline justify-between gap-3 text-sm"
            >
              <span>{who(u)}</span>
              <button
                className="underline"
                disabled={appoint.isPending}
                type="button"
                onClick={() => appoint.mutate(u.id)}
              >
                Appoint
              </button>
            </li>
          ))}
      </ul>
    </div>
  );
}

/**
 * The platform's administrators: the list, Appoint, and Remove — never offered for oneself or
 * the last administrator, or the platform is left with nobody to run it. Hidden without
 * admins.view; the server checks every action. See docs/web/platform.md#administrators.
 */
export function Administrators() {
  const list = useAdministrators();
  const me = useMe();
  const queryClient = useQueryClient();
  const remove = useMutation({
    mutationFn: async (id: string) => {
      const { response } = await client.DELETE(
        "/v1/platform/administrators/{user_id}",
        { params: { path: { user_id: id } } },
      );
      if (!response.ok) {
        throw new Error("remove failed");
      }
    },
    onSettled: () =>
      queryClient.invalidateQueries({
        queryKey: ["platform", "administrators"],
      }),
  });

  if (list.data === null) {
    return null;
  }
  const admins = list.data ?? [];
  const last = admins.length <= 1;
  return (
    <section className="flex flex-col gap-3">
      <h2 className="text-lg font-semibold">Administrators</h2>
      {list.isError && <p>Something went wrong.</p>}
      {list.isPending && <p className="text-sm text-gray-500">Loading…</p>}
      {remove.isError && <p role="alert">Something went wrong. Try again.</p>}
      <ul className="flex flex-col gap-2">
        {admins.map((u) => (
          <li
            key={u.id}
            aria-label={u.name}
            className="flex items-baseline justify-between gap-3 rounded-lg border border-gray-200 p-3 text-sm"
          >
            <span>{who(u)}</span>
            {!last && typeof me.data === "string" && me.data !== u.id && (
              <button
                className="text-red-700 underline"
                disabled={remove.isPending}
                type="button"
                onClick={() => remove.mutate(u.id)}
              >
                Remove
              </button>
            )}
          </li>
        ))}
      </ul>
      {list.data !== undefined && <Appoint current={admins} />}
    </section>
  );
}
