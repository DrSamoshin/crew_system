import {
  keepPreviousData,
  useMutation,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query";
import { useState } from "react";
import { Link, useParams } from "react-router";

import type { components } from "../api/schema";
import { client } from "../lib/client";
import { useAccess } from "../lib/queries";

type Employee = components["schemas"]["Employee"];
type EmployeeRole = components["schemas"]["EmployeeRole"];
type MyAccess = components["schemas"]["MyAccess"];

export const input = "rounded border border-gray-300 px-2 py-1";
export const primary =
  "self-start rounded-lg bg-black px-4 py-2 text-white disabled:opacity-50";

const accounts: Record<Employee["account"], string> = {
  linked: "linked",
  invited: "invitation sent",
  none: "no account",
};

/** The server's plain message from a refused request. */
export function refused(response: Response, error: unknown): never {
  const text =
    typeof error === "object" &&
    error !== null &&
    "error" in error &&
    typeof error.error === "string"
      ? error.error
      : `Something went wrong (${response.status}).`;
  throw new Error(text);
}

export function message(error: unknown): string {
  return error instanceof Error ? error.message : "Something went wrong.";
}

/** The list's filters: a point, a role, and whether former employees are shown. */
export interface Filter {
  pointId: string;
  roleId: string;
  former: boolean;
}

export function useEmployees(orgId: string, filter: Filter, enabled: boolean) {
  return useQuery({
    queryKey: ["orgs", orgId, "staff", filter],
    enabled,
    // While a filter changes the previous list stays, and the filters with it.
    placeholderData: keepPreviousData,
    queryFn: async () => {
      const { data } = await client.GET("/v1/orgs/{org_id}/staff", {
        params: {
          path: { org_id: orgId },
          query: {
            ...(filter.pointId !== "" && { point_id: filter.pointId }),
            ...(filter.roleId !== "" && { role_id: filter.roleId }),
            ...(filter.former && { former: true }),
          },
        },
      });
      if (data === undefined) {
        throw new Error("staff request failed");
      }
      return data;
    },
  });
}

export function usePoints(orgId: string, enabled: boolean) {
  return useQuery({
    queryKey: ["orgs", orgId, "points"],
    enabled,
    queryFn: async () => {
      const { data } = await client.GET("/v1/orgs/{org_id}/points", {
        params: { path: { org_id: orgId } },
      });
      if (data === undefined) {
        throw new Error("points request failed");
      }
      return data;
    },
  });
}

/**
 * Whether the user may see and change employees: staff.view or staff.edit for the organisation or
 * at any point. The server checks every request and narrows the list to the user's scope.
 */
export function staffRights(access: MyAccess | undefined): {
  view: boolean;
  edit: boolean;
} {
  const held = new Set([
    ...(access?.rights.map((r) => r.right) ?? []),
    ...(access?.points.flatMap((p) => p.rights) ?? []),
  ]);
  return {
    view: held.has("org.staff.view") || held.has("point.staff.view"),
    edit: held.has("org.staff.edit") || held.has("point.staff.edit"),
  };
}

/** A role as listed: its name and, for a point role, its points; a later start is named. */
function roleText(
  r: EmployeeRole,
  pointName: (id: string) => string,
  today: string,
): string {
  const where =
    r.level === "org" ? "" : ` at ${r.points.map(pointName).join(", ")}`;
  const from = r.starts_on > today ? ` from ${r.starts_on}` : "";
  const until = r.ends_on !== undefined ? ` until ${r.ends_on}` : "";
  return `${r.name}${where}${from}${until}`;
}

/** Creating an employee takes only a name; roles are given on the card. */
function Create({ orgId, onDone }: { orgId: string; onDone: () => void }) {
  const queryClient = useQueryClient();
  const [name, setName] = useState("");
  const create = useMutation({
    mutationFn: async () => {
      const { data, error, response } = await client.POST(
        "/v1/orgs/{org_id}/staff",
        {
          params: { path: { org_id: orgId } },
          body: { name: name.trim() },
        },
      );
      return data ?? refused(response, error);
    },
    onSuccess: async () => {
      await queryClient.invalidateQueries({
        queryKey: ["orgs", orgId, "staff"],
      });
      onDone();
    },
  });
  return (
    <form
      aria-label="New employee"
      className="flex flex-col gap-3 rounded-lg border border-gray-200 p-3"
      onSubmit={(e) => {
        e.preventDefault();
        create.mutate();
      }}
    >
      <label className="flex flex-col gap-1 text-sm">
        Name
        <input
          className={input}
          maxLength={100}
          required
          value={name}
          onChange={(e) => setName(e.target.value)}
        />
      </label>
      <p className="text-sm text-gray-500">
        Roles are given on the employee's card.
      </p>
      {create.isError && <p role="alert">{message(create.error)}</p>}
      <div className="flex gap-3">
        <button
          className={primary}
          disabled={create.isPending || name.trim() === ""}
          type="submit"
        >
          Create
        </button>
        <button className="text-sm underline" type="button" onClick={onDone}>
          Cancel
        </button>
      </div>
    </form>
  );
}

/**
 * `/orgs/{org_id}/staff`: the list — name, roles with their points, account — filtered by point
 * and by role, former employees hidden unless asked for; creating takes only a name. staff.view
 * to see, staff.edit to create. See docs/web/staff.md#the-list.
 */
export function Staff() {
  const { orgId = "" } = useParams();
  const access = useAccess(orgId);
  const rights = staffRights(access.data);
  const [filter, setFilter] = useState<Filter>({
    pointId: "",
    roleId: "",
    former: false,
  });
  const employees = useEmployees(orgId, filter, rights.view);
  // The role filter offers every role anyone listed holds now or later, whatever is filtered: the
  // list carries no ended roles, and listing roles needs org.roles.view, which staff.view lacks.
  const everyone = useEmployees(
    orgId,
    { pointId: "", roleId: "", former: true },
    rights.view,
  );
  const points = usePoints(orgId, rights.view);
  const [creating, setCreating] = useState(false);

  if (access.data !== undefined && !rights.view) {
    return <p>You may not see the organisation's employees.</p>;
  }
  if (employees.isError) {
    return <p>Something went wrong.</p>;
  }
  if (employees.data === undefined) {
    return <p className="text-sm text-gray-500">Loading…</p>;
  }
  const names = new Map((points.data ?? []).map((p) => [p.id, p.name]));
  const pointName = (id: string) => names.get(id) ?? "a point";
  const roles = new Map(
    (everyone.data ?? [])
      .flatMap((e) => e.roles)
      .map((r) => [r.role_id, r.name]),
  );
  const today = new Date().toISOString().slice(0, 10);

  return (
    <section className="flex max-w-2xl flex-col gap-4">
      <h1 className="text-xl font-semibold">Employees</h1>
      {rights.edit && !creating && (
        <button
          className="self-start text-sm underline"
          type="button"
          onClick={() => setCreating(true)}
        >
          New employee
        </button>
      )}
      {creating && <Create orgId={orgId} onDone={() => setCreating(false)} />}
      <div className="flex flex-wrap items-end gap-4 text-sm">
        <label className="flex flex-col gap-1">
          Point
          <select
            className={input}
            value={filter.pointId}
            onChange={(e) => setFilter({ ...filter, pointId: e.target.value })}
          >
            <option value="">Every point</option>
            {(points.data ?? []).map((p) => (
              <option key={p.id} value={p.id}>
                {p.name}
              </option>
            ))}
          </select>
        </label>
        <label className="flex flex-col gap-1">
          Role
          <select
            className={input}
            value={filter.roleId}
            onChange={(e) => setFilter({ ...filter, roleId: e.target.value })}
          >
            <option value="">Every role</option>
            {[...roles].map(([id, name]) => (
              <option key={id} value={id}>
                {name}
              </option>
            ))}
          </select>
        </label>
        <label className="flex items-center gap-2">
          <input
            checked={filter.former}
            type="checkbox"
            onChange={(e) => setFilter({ ...filter, former: e.target.checked })}
          />
          Show former employees
        </label>
      </div>
      {employees.data.length === 0 ? (
        <p className="text-sm text-gray-500">No employees.</p>
      ) : (
        <ul className="flex flex-col gap-2">
          {employees.data.map((e) => (
            <li
              key={e.id}
              aria-label={e.name}
              className="flex flex-col gap-1 rounded-lg border border-gray-200 p-3"
            >
              <div className="flex flex-wrap items-baseline gap-2">
                <Link className="font-medium underline" to={e.id}>
                  {e.name}
                </Link>
                <span className="text-sm text-gray-500">
                  {accounts[e.account]}
                </span>
                {e.former && (
                  <span className="text-xs text-gray-500">former</span>
                )}
              </div>
              <span className="text-sm">
                {e.roles.length === 0
                  ? "No roles"
                  : e.roles
                      .map((r) => roleText(r, pointName, today))
                      .join("; ")}
              </span>
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}
