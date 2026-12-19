import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { useParams } from "react-router";

import type { components } from "../api/schema";
import { client } from "../lib/client";
import { type Money, useMoney } from "../lib/money";
import { useAccess } from "../lib/queries";

export type Role = components["schemas"]["Role"];
export type RightsFeature = components["schemas"]["RightsFeature"];
export type Level = Role["level"];
export type Grant = "none" | "view" | "edit";

const input = "rounded border border-gray-300 px-2 py-1";
const primary =
  "self-start rounded-lg bg-black px-4 py-2 text-white disabled:opacity-50";

const levels: Record<Level, string> = {
  org: "Organisation",
  point: "Point",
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

export function useRoles(orgId: string, enabled: boolean) {
  return useQuery({
    queryKey: ["orgs", orgId, "roles"],
    enabled,
    queryFn: async () => {
      const { data } = await client.GET("/v1/orgs/{org_id}/roles", {
        params: { path: { org_id: orgId } },
      });
      if (data === undefined) {
        throw new Error("roles request failed");
      }
      return data;
    },
  });
}

export function useCatalogue(orgId: string, enabled: boolean) {
  return useQuery({
    queryKey: ["orgs", orgId, "rights"],
    enabled,
    queryFn: async () => {
      const { data } = await client.GET("/v1/orgs/{org_id}/rights", {
        params: { path: { org_id: orgId } },
      });
      if (data === undefined) {
        throw new Error("rights request failed");
      }
      return data;
    },
  });
}

function pay(r: Role, money: Money): string {
  const parts = [
    r.default_salary !== undefined && `salary ${money(r.default_salary)}`,
    r.default_hourly_rate !== undefined &&
      `${money(r.default_hourly_rate)} an hour`,
  ].filter((p): p is string => typeof p === "string");
  return parts.length === 0 ? "no default pay" : parts.join(", ");
}

/** A feature's grant in a set of rights: edit lists its view too. */
export function grantOf(f: RightsFeature, rights: Set<string>): Grant {
  const [view, edit] = f.rights;
  if (edit !== undefined && rights.has(edit)) {
    return "edit";
  }
  return view !== undefined && rights.has(view) ? "view" : "none";
}

/** The rights of a grant: view, or view and edit. */
export function rightsOf(f: RightsFeature, g: Grant): string[] {
  const [view, edit] = f.rights;
  if (g === "none" || view === undefined) {
    return [];
  }
  return g === "edit" && edit !== undefined ? [view, edit] : [view];
}

/**
 * The editor: name, level (chosen at creation, fixed after), rights grouped by feature as none,
 * view or edit for the level and below, and default pay. A right the author does not hold is
 * disabled: a role is assembled only from rights its author holds.
 */
function Editor({
  orgId,
  role,
  catalogue,
  held,
  onDone,
}: {
  orgId: string;
  role?: Role;
  catalogue: RightsFeature[];
  held: Set<string>;
  onDone: () => void;
}) {
  const queryClient = useQueryClient();
  const [name, setName] = useState(role?.name ?? "");
  const [level, setLevel] = useState<Level>(role?.level ?? "point");
  const [rights, setRights] = useState(new Set(role?.rights ?? []));
  const [salary, setSalary] = useState(role?.default_salary ?? "");
  const [hourly, setHourly] = useState(role?.default_hourly_rate ?? "");
  // An organisation role gets organisation and point features; a point role point features only.
  const features = catalogue.filter(
    (f) => level === "org" || f.level === "point",
  );
  const offered = new Set(features.flatMap((f) => f.rights));
  const chosen = [...rights].filter((r) => offered.has(r)).sort();
  const before = [...(role?.rights ?? [])].sort();
  const rightsChanged = role !== undefined && chosen.join() !== before.join();
  const fixed = role?.owner === true;
  // Saving sends every right of the role, and the author must hold each of them.
  const lacking = chosen.filter((r) => !held.has(r));

  const save = useMutation({
    mutationFn: async () => {
      const body = {
        name: name.trim(),
        rights: chosen,
        ...(salary.trim() !== "" && { default_salary: salary.trim() }),
        ...(hourly.trim() !== "" && { default_hourly_rate: hourly.trim() }),
      };
      const { data, error, response } =
        role === undefined
          ? await client.POST("/v1/orgs/{org_id}/roles", {
              params: { path: { org_id: orgId } },
              body: { ...body, level },
            })
          : await client.PUT("/v1/orgs/{org_id}/roles/{role_id}", {
              params: { path: { org_id: orgId, role_id: role.id } },
              body,
            });
      return data ?? refused(response, error);
    },
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: ["orgs", orgId] });
      onDone();
    },
  });

  const grant = (f: RightsFeature, g: Grant) => {
    const next = new Set(rights);
    for (const r of f.rights) {
      next.delete(r);
    }
    for (const r of rightsOf(f, g)) {
      next.add(r);
    }
    setRights(next);
  };

  return (
    <form
      aria-label={role === undefined ? "New role" : `Edit ${role.name}`}
      className="flex flex-col gap-4 rounded-lg border border-gray-200 p-3"
      onSubmit={(e) => {
        e.preventDefault();
        save.mutate();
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
      <fieldset className="flex flex-col gap-1 text-sm">
        <legend className="font-medium">Level</legend>
        {(["org", "point"] as const).map((l) => (
          <label key={l} className="flex items-center gap-2">
            <input
              checked={level === l}
              disabled={role !== undefined}
              name="level"
              type="radio"
              onChange={() => setLevel(l)}
            />
            {levels[l]}
          </label>
        ))}
        <span className="text-gray-500">
          Chosen when the role is created and fixed after.
        </span>
      </fieldset>
      <fieldset className="flex flex-col gap-2 text-sm">
        <legend className="font-medium">Rights</legend>
        {fixed && (
          <p className="text-gray-500">Owner's rights do not change.</p>
        )}
        {features.map((f) => {
          const current = grantOf(f, rights);
          const options: Grant[] =
            f.rights.length > 1 ? ["none", "view", "edit"] : ["none", "view"];
          return (
            <div
              key={`${f.level}.${f.feature}`}
              className="flex flex-wrap items-center gap-3"
              role="radiogroup"
              aria-label={`${levels[f.level]} ${f.feature}`}
            >
              <span className="w-40">
                {levels[f.level]} · {f.feature}
              </span>
              {options.map((g) => {
                // A right the author does not hold cannot be given; removing one is always allowed.
                const missing = rightsOf(f, g).filter((r) => !held.has(r));
                const disabled = fixed || (missing.length > 0 && current !== g);
                return (
                  <label key={g} className="flex items-center gap-1">
                    <input
                      checked={current === g}
                      disabled={disabled}
                      name={`${f.level}.${f.feature}`}
                      type="radio"
                      onChange={() => grant(f, g)}
                    />
                    {g}
                    {missing.length > 0 && !fixed && (
                      <span className="text-xs text-gray-500">
                        (you do not hold it)
                      </span>
                    )}
                  </label>
                );
              })}
            </div>
          );
        })}
        <p className="text-gray-500">
          A role is assembled only from rights its author holds.
        </p>
      </fieldset>
      {rightsChanged && role !== undefined && (
        <p
          className="rounded bg-amber-100 p-2 text-sm text-amber-900"
          role="status"
        >
          {role.employees}{" "}
          {role.employees === 1 ? "employee holds" : "employees hold"} this
          role; the new rights apply to them at once.
        </p>
      )}
      <fieldset className="flex flex-col gap-2 text-sm">
        <legend className="font-medium">Default pay</legend>
        <label className="flex flex-col gap-1">
          Salary
          <input
            className={input}
            inputMode="decimal"
            placeholder="none"
            value={salary}
            onChange={(e) => setSalary(e.target.value)}
          />
        </label>
        <label className="flex flex-col gap-1">
          Hourly rate
          <input
            className={input}
            inputMode="decimal"
            placeholder="none"
            value={hourly}
            onChange={(e) => setHourly(e.target.value)}
          />
        </label>
        <p className="text-gray-500">
          The default for new assignments; it changes nobody's current pay.
        </p>
      </fieldset>
      {lacking.length > 0 && (
        <p className="text-sm" role="alert">
          You do not hold every right of this role ({lacking.join(", ")}), so
          you cannot save it: a role is assembled only from rights its author
          holds.
        </p>
      )}
      {save.isError && <p role="alert">{message(save.error)}</p>}
      <div className="flex gap-3">
        <button
          className={primary}
          disabled={save.isPending || lacking.length > 0}
          type="submit"
        >
          {role === undefined ? "Create" : "Save"}
        </button>
        <button className="text-sm underline" type="button" onClick={onDone}>
          Cancel
        </button>
      </div>
    </form>
  );
}

/** Removing: a role nobody has ever held is deleted, one with a history archived. */
function Remove({
  orgId,
  role,
  onRemoved,
}: {
  orgId: string;
  role: Role;
  onRemoved: (said: string) => void;
}) {
  const queryClient = useQueryClient();
  const [confirming, setConfirming] = useState(false);
  const remove = useMutation({
    mutationFn: async () => {
      const { data, error, response } = await client.DELETE(
        "/v1/orgs/{org_id}/roles/{role_id}",
        { params: { path: { org_id: orgId, role_id: role.id } } },
      );
      return data ?? refused(response, error);
    },
    onSuccess: async (removal) => {
      onRemoved(
        removal.outcome === "deleted"
          ? `${role.name} is deleted: nobody ever held it.`
          : `${role.name} is archived: it has a history, so it is no longer offered and its assignments run on.`,
      );
      await queryClient.invalidateQueries({
        queryKey: ["orgs", orgId, "roles"],
      });
    },
  });
  if (!confirming) {
    return (
      <button
        className="text-sm text-red-700 underline"
        type="button"
        onClick={() => setConfirming(true)}
      >
        Remove
      </button>
    );
  }
  return (
    <div className="flex flex-col gap-2 text-sm">
      <p>
        A role nobody has ever held is deleted; one with a history is archived.
      </p>
      <div className="flex gap-3">
        <button
          className="rounded bg-red-700 px-3 py-1 text-white disabled:opacity-50"
          disabled={remove.isPending}
          type="button"
          onClick={() => remove.mutate()}
        >
          Remove {role.name}
        </button>
        <button
          className="underline"
          type="button"
          onClick={() => setConfirming(false)}
        >
          Cancel
        </button>
      </div>
      {remove.isError && <p role="alert">{message(remove.error)}</p>}
    </div>
  );
}

/**
 * `/orgs/{org_id}/roles`: the list — name, level, holders now, default pay; Owner first, marked
 * as fixed — the editor and removing. roles.view to see, roles.edit to change. See
 * docs/web/organisation.md#roles.
 */
export function Roles() {
  const { orgId = "" } = useParams();
  const money = useMoney();
  const access = useAccess(orgId);
  const held = new Set(access.data?.rights.map((r) => r.right) ?? []);
  const view = held.has("org.roles.view");
  const edit = held.has("org.roles.edit");
  const roles = useRoles(orgId, view);
  const catalogue = useCatalogue(orgId, edit);
  const [editing, setEditing] = useState<string | null>(null);
  const [removed, setRemoved] = useState<string | null>(null);

  if (!view) {
    return <p>You may not see the organisation's roles.</p>;
  }
  if (roles.isError) {
    return <p>Something went wrong.</p>;
  }
  if (roles.data === undefined) {
    return <p className="text-sm text-gray-500">Loading…</p>;
  }
  const editor = (role?: Role) =>
    catalogue.data === undefined ? (
      <p className="text-sm text-gray-500">Loading…</p>
    ) : (
      <Editor
        catalogue={catalogue.data}
        held={held}
        orgId={orgId}
        role={role}
        onDone={() => setEditing(null)}
      />
    );
  return (
    <section className="flex max-w-2xl flex-col gap-4">
      <h1 className="text-xl font-semibold">Roles</h1>
      {edit && editing === null && (
        <button
          className="self-start text-sm underline"
          type="button"
          onClick={() => setEditing("new")}
        >
          New role
        </button>
      )}
      {editing === "new" && editor()}
      {removed !== null && (
        <p className="text-sm" role="status">
          {removed}
        </p>
      )}
      <ul className="flex flex-col gap-2">
        {roles.data.map((r) => (
          <li
            key={r.id}
            aria-label={r.name}
            className="flex flex-col gap-2 rounded-lg border border-gray-200 p-3"
          >
            <div className="flex flex-wrap items-baseline gap-2">
              <span className="font-medium">{r.name}</span>
              <span className="text-sm text-gray-500">
                {levels[r.level]} · {r.employees} holding now · {pay(r, money)}
              </span>
              {r.owner && (
                <span className="text-xs text-gray-500">
                  rights do not change
                </span>
              )}
              {r.archived && (
                <span className="text-xs text-gray-500">archived</span>
              )}
            </div>
            {edit && !r.archived && editing !== r.id && (
              <div className="flex gap-4">
                <button
                  className="text-sm underline"
                  type="button"
                  onClick={() => setEditing(r.id)}
                >
                  Edit
                </button>
                {!r.owner && (
                  <Remove orgId={orgId} role={r} onRemoved={setRemoved} />
                )}
              </div>
            )}
            {editing === r.id && editor(r)}
          </li>
        ))}
      </ul>
    </section>
  );
}
