import {
  keepPreviousData,
  useMutation,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query";
import { useState } from "react";
import { Link } from "react-router";

import type { components } from "../api/schema";
import { Administrators } from "../components/Administrators";
import { AuditLog } from "../components/AuditLog";
import { SignedIn, TopBar } from "../components/Frame";
import { client } from "../lib/client";
import { useSession } from "../lib/queries";

type Organisation = components["schemas"]["PlatformOrganisation"];
type Invitation = components["schemas"]["RegistrationInvitation"];

function date(iso: string): string {
  return new Date(iso).toLocaleDateString();
}

/** The platform's organisations, or null without a platform role that sees them. */
export function usePlatformOrganisations(enabled: boolean, search: string) {
  return useQuery({
    queryKey: ["platform", "organisations", search],
    enabled,
    // While a search is typed the previous list stays.
    placeholderData: keepPreviousData,
    queryFn: async (): Promise<Organisation[] | null> => {
      const { data, response } = await client.GET(
        "/v1/platform/organisations",
        { params: { query: search === "" ? {} : { search } } },
      );
      if (data !== undefined) {
        return data;
      }
      if (response.status === 404) {
        return null;
      }
      throw new Error("organisations request failed");
    },
  });
}

/**
 * The registration invitations, or null without orgs.edit: the list needs that right, so its
 * answer also says whether the user may change organisations. The server checks every action.
 */
export function useInvitations(enabled: boolean) {
  return useQuery({
    queryKey: ["platform", "registration-invitations"],
    enabled,
    queryFn: async (): Promise<Invitation[] | null> => {
      const { data, response } = await client.GET(
        "/v1/platform/registration-invitations",
      );
      if (data !== undefined) {
        return data;
      }
      if (response.status === 404) {
        return null;
      }
      throw new Error("invitations request failed");
    },
  });
}

/** Deactivate, confirmed by typing the organisation's name, or Reactivate. */
function ChangeStatus({ org }: { org: Organisation }) {
  const [confirming, setConfirming] = useState(false);
  const [typed, setTyped] = useState("");
  const queryClient = useQueryClient();
  const change = useMutation({
    mutationFn: async (to: "deactivate" | "reactivate") => {
      const params = { path: { org_id: org.id } };
      const { response } =
        to === "deactivate"
          ? await client.POST(
              "/v1/platform/organisations/{org_id}/deactivate",
              { params },
            )
          : await client.POST(
              "/v1/platform/organisations/{org_id}/reactivate",
              { params },
            );
      // 409: it already is as asked; the list is read again either way.
      if (!response.ok && response.status !== 409) {
        throw new Error("status change failed");
      }
    },
    onSuccess: () => {
      setConfirming(false);
      setTyped("");
    },
    onSettled: async () => {
      await queryClient.invalidateQueries({ queryKey: ["platform"] });
      await queryClient.invalidateQueries({ queryKey: ["me"] });
    },
  });

  const failed = change.isError && (
    <p className="text-sm" role="alert">
      Something went wrong. Try again.
    </p>
  );
  if (!org.active) {
    return (
      <>
        <button
          className="text-sm underline"
          disabled={change.isPending}
          type="button"
          onClick={() => change.mutate("reactivate")}
        >
          Reactivate
        </button>
        {failed}
      </>
    );
  }
  if (!confirming) {
    return (
      <button
        className="text-sm text-red-700 underline"
        type="button"
        onClick={() => setConfirming(true)}
      >
        Deactivate
      </button>
    );
  }
  return (
    <form
      className="mt-2 flex flex-col gap-2"
      onSubmit={(e) => {
        e.preventDefault();
        change.mutate("deactivate");
      }}
    >
      <label className="flex flex-col gap-1 text-sm">
        <span>
          This stops the whole business. Type <strong>{org.name}</strong> to
          confirm.
        </span>
        <input
          aria-label={`Type ${org.name} to confirm`}
          className="rounded border border-gray-300 px-3 py-2"
          value={typed}
          onChange={(e) => setTyped(e.target.value)}
        />
      </label>
      <div className="flex gap-3">
        <button
          className="rounded bg-red-700 px-3 py-2 text-sm text-white disabled:opacity-50"
          disabled={typed !== org.name || change.isPending}
          type="submit"
        >
          Deactivate {org.name}
        </button>
        <button
          className="text-sm underline"
          type="button"
          onClick={() => {
            setConfirming(false);
            setTyped("");
          }}
        >
          Cancel
        </button>
      </div>
      {failed}
    </form>
  );
}

/** The platform's organisations: name, created, status and employees, with a search. */
function Organisations({ edit }: { edit: boolean }) {
  const [search, setSearch] = useState("");
  const list = usePlatformOrganisations(true, search);
  return (
    <section className="flex flex-col gap-3">
      <h2 className="text-lg font-semibold">Organisations</h2>
      <input
        aria-label="Search organisations"
        className="w-full rounded border border-gray-300 px-3 py-2"
        placeholder="Search by name"
        type="search"
        value={search}
        onChange={(e) => setSearch(e.target.value)}
      />
      {list.isError && <p>Something went wrong.</p>}
      {list.isPending && <p className="text-sm text-gray-500">Loading…</p>}
      <ul className="flex flex-col gap-2">
        {list.data?.map((o) => (
          <li
            key={o.id}
            className="rounded-lg border border-gray-200 p-3"
            aria-label={o.name}
          >
            <div className="flex items-baseline justify-between gap-3">
              <span className="font-medium">{o.name}</span>
              <Link className="text-sm underline" to={`/orgs/${o.id}`}>
                Open
              </Link>
            </div>
            <p className="text-sm text-gray-500">
              Created {date(o.created_at)} ·{" "}
              {o.active ? "working" : "deactivated"} · {o.employees}{" "}
              {o.employees === 1 ? "employee" : "employees"}
            </p>
            {edit && <ChangeStatus org={o} />}
          </li>
        ))}
      </ul>
    </section>
  );
}

/** Registration invitations: create one, the list with statuses, revoke a valid one. */
function Invitations({ list }: { list: Invitation[] }) {
  const queryClient = useQueryClient();
  const refresh = () =>
    queryClient.invalidateQueries({
      queryKey: ["platform", "registration-invitations"],
    });
  const create = useMutation({
    mutationFn: async () => {
      const { data } = await client.POST(
        "/v1/platform/registration-invitations",
      );
      if (data === undefined) {
        throw new Error("invitation request failed");
      }
      return data;
    },
    onSuccess: refresh,
  });
  const revoke = useMutation({
    mutationFn: async (id: string) => {
      const { response } = await client.POST(
        "/v1/platform/registration-invitations/{invitation_id}/revoke",
        { params: { path: { invitation_id: id } } },
      );
      if (!response.ok && response.status !== 409) {
        throw new Error("revoke failed");
      }
    },
    onSettled: refresh,
  });

  return (
    <section className="flex flex-col gap-3">
      <h2 className="text-lg font-semibold">Registration invitations</h2>
      <button
        className="self-start rounded-lg bg-black px-4 py-2 text-white disabled:opacity-50"
        disabled={create.isPending}
        type="button"
        onClick={() => create.mutate()}
      >
        Create an invitation
      </button>
      {create.data !== undefined && (
        <p className="rounded bg-gray-100 p-3 text-sm" role="status">
          Share this link, valid until {date(create.data.expires_at)}:{" "}
          <span className="break-all font-mono">{create.data.link}</span>
          <br />
          Code: <span className="font-mono">{create.data.code}</span>
        </p>
      )}
      {(create.isError || revoke.isError) && <p>Something went wrong.</p>}
      <ul className="flex flex-col gap-2">
        {list.map((i) => (
          <li
            key={i.id}
            className="rounded-lg border border-gray-200 p-3 text-sm"
            aria-label={i.code}
          >
            <div className="flex items-baseline justify-between gap-3">
              <span className="font-mono">{i.code}</span>
              <span>{i.status}</span>
            </div>
            <p className="text-gray-500">
              Created {date(i.created_at)} · valid until {date(i.expires_at)}
            </p>
            {i.organisation !== undefined && (
              <Link className="underline" to={`/orgs/${i.organisation.id}`}>
                {i.organisation.name}
              </Link>
            )}
            {i.status === "valid" && (
              <button
                className="text-red-700 underline"
                disabled={revoke.isPending}
                type="button"
                onClick={() => revoke.mutate(i.id)}
              >
                Revoke
              </button>
            )}
          </li>
        ))}
      </ul>
    </section>
  );
}

/**
 * `/platform`, shown only to a platform role: its organisations (orgs.view to see, orgs.edit to
 * change), registration invitations (orgs.edit) and, with platform_admin, the administrators
 * and the audit log. See docs/web/platform.md.
 */
export function Platform({ admins = false }: { admins?: boolean }) {
  const session = useSession();
  const signedIn = session.data === true;
  const organisations = usePlatformOrganisations(signedIn, "");
  const invitations = useInvitations(signedIn);
  const list = invitations.data ?? null;
  let body;
  if (organisations.data === null) {
    body = <p>This page is for the platform's administrators.</p>;
  } else if (organisations.isError) {
    body = <p>Something went wrong.</p>;
  } else if (organisations.data === undefined) {
    body = <p className="text-sm text-gray-500">Loading…</p>;
  } else {
    body = (
      <>
        <Organisations edit={list !== null} />
        {invitations.isError && <p>Something went wrong.</p>}
        {list !== null && <Invitations list={list} />}
        {admins && <Administrators />}
        {admins && <AuditLog organisations={organisations.data} />}
      </>
    );
  }
  return (
    <SignedIn>
      <TopBar>
        <Link className="text-sm text-gray-700 underline" to="/orgs">
          Organisations
        </Link>
      </TopBar>
      <main className="mx-auto flex max-w-2xl flex-col gap-8 p-6">
        <h1 className="text-xl font-semibold">Platform</h1>
        {body}
      </main>
    </SignedIn>
  );
}
