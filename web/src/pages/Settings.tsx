import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { useParams } from "react-router";

import type { components } from "../api/schema";
import { client } from "../lib/client";
import { useAccess } from "../lib/queries";

export type OrganisationSettings =
  components["schemas"]["OrganisationSettings"];

const input = "rounded border border-gray-300 px-2 py-1";
const primary =
  "self-start rounded-lg bg-black px-4 py-2 text-white disabled:opacity-50";

/** Today as the UTC day: an organisation has no timezone. */
export function utcToday(now = new Date()): string {
  return now.toISOString().slice(0, 10);
}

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

export function useSettings(orgId: string, enabled: boolean) {
  return useQuery({
    queryKey: ["orgs", orgId, "settings"],
    enabled,
    queryFn: async () => {
      const { data } = await client.GET("/v1/orgs/{org_id}/settings", {
        params: { path: { org_id: orgId } },
      });
      if (data === undefined) {
        throw new Error("settings request failed");
      }
      return data;
    },
  });
}

/** The name changes freely. */
function Name({
  orgId,
  settings,
  edit,
}: {
  orgId: string;
  settings: OrganisationSettings;
  edit: boolean;
}) {
  const queryClient = useQueryClient();
  const [name, setName] = useState(settings.name);
  const rename = useMutation({
    mutationFn: async () => {
      const { error, response } = await client.PUT("/v1/orgs/{org_id}/name", {
        params: { path: { org_id: orgId } },
        body: { name: name.trim() },
      });
      if (!response.ok) {
        refused(response, error);
      }
    },
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: ["orgs", orgId] });
      // The top bar and the organisation list name it too.
      await queryClient.invalidateQueries({ queryKey: ["me"] });
    },
  });
  return (
    <form
      aria-label="Name"
      className="flex flex-col gap-2"
      onSubmit={(e) => {
        e.preventDefault();
        rename.mutate();
      }}
    >
      <label className="flex flex-col gap-1 text-sm">
        Organisation name
        <input
          className={input}
          disabled={!edit}
          maxLength={100}
          required
          value={name}
          onChange={(e) => setName(e.target.value)}
        />
      </label>
      {rename.isError && <p role="alert">{message(rename.error)}</p>}
      {rename.isSuccess && <p role="status">Saved.</p>}
      {edit && (
        <button className={primary} disabled={rename.isPending} type="submit">
          Save
        </button>
      )}
    </form>
  );
}

/** The current vacation norm, "change from a date" (today or later) and its history. */
function VacationNorm({
  orgId,
  settings,
  edit,
}: {
  orgId: string;
  settings: OrganisationSettings;
  edit: boolean;
}) {
  const queryClient = useQueryClient();
  const today = utcToday();
  const [changing, setChanging] = useState(false);
  const [days, setDays] = useState(
    String(settings.vacation_norm?.days_per_year ?? 24),
  );
  const [from, setFrom] = useState(today);
  const change = useMutation({
    mutationFn: async () => {
      const { data, error, response } = await client.POST(
        "/v1/orgs/{org_id}/vacation-norms",
        {
          params: { path: { org_id: orgId } },
          body: { days_per_year: Number(days), starts_on: from },
        },
      );
      return data ?? refused(response, error);
    },
    onSuccess: async () => {
      setChanging(false);
      await queryClient.invalidateQueries({
        queryKey: ["orgs", orgId, "settings"],
      });
    },
  });
  const current = settings.vacation_norm;
  return (
    <section className="flex flex-col gap-2">
      <h2 className="text-lg font-semibold">Vacation norm</h2>
      <p>
        {current === undefined
          ? "No norm in force today."
          : `${current.days_per_year} days a year, since ${current.starts_on}`}
      </p>
      {edit && !changing && (
        <button
          className="self-start text-sm underline"
          type="button"
          onClick={() => setChanging(true)}
        >
          Change from a date
        </button>
      )}
      {changing && (
        <form
          aria-label="Change the vacation norm"
          className="flex flex-col gap-3 rounded-lg border border-gray-200 p-3"
          onSubmit={(e) => {
            e.preventDefault();
            change.mutate();
          }}
        >
          <label className="flex flex-col gap-1 text-sm">
            Days a year
            <input
              className={input}
              max={32767}
              min={0}
              required
              type="number"
              value={days}
              onChange={(e) => setDays(e.target.value)}
            />
          </label>
          <label className="flex flex-col gap-1 text-sm">
            From
            <input
              className={input}
              min={today}
              required
              type="date"
              value={from}
              onChange={(e) => setFrom(e.target.value)}
            />
          </label>
          <p className="text-sm text-gray-500">
            A new norm counts only from its date: vacation already accrued does
            not change.
          </p>
          {change.isError && <p role="alert">{message(change.error)}</p>}
          <button className={primary} disabled={change.isPending} type="submit">
            Change the norm
          </button>
        </form>
      )}
      <h3 className="font-medium">History</h3>
      <ul className="flex flex-col gap-1 text-sm">
        {settings.vacation_norms.map((n) => (
          <li key={n.id}>
            From {n.starts_on}: {n.days_per_year} days a year
          </li>
        ))}
      </ul>
    </section>
  );
}

/**
 * `/orgs/{org_id}/settings`: the organisation's name and its vacation norm — settings.view to
 * see, settings.edit to change. See docs/web/organisation.md#settings.
 */
export function Settings() {
  const { orgId = "" } = useParams();
  const access = useAccess(orgId);
  const held = (r: string) =>
    access.data?.rights.some((e) => e.right === r) ?? false;
  const view = held("org.settings.view");
  const edit = held("org.settings.edit");
  const settings = useSettings(orgId, view);

  if (!view) {
    return <p>You may not see the organisation's settings.</p>;
  }
  if (settings.isError) {
    return <p>Something went wrong.</p>;
  }
  if (settings.data === undefined) {
    return <p className="text-sm text-gray-500">Loading…</p>;
  }
  return (
    <section className="flex max-w-xl flex-col gap-6">
      <h1 className="text-xl font-semibold">Settings</h1>
      <Name edit={edit} orgId={orgId} settings={settings.data} />
      <VacationNorm edit={edit} orgId={orgId} settings={settings.data} />
    </section>
  );
}
