import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  ArrowRight,
  ChevronRight,
  Menu,
  MoreHorizontal,
  Plus,
  Search,
  X,
} from "lucide-react";
import { type ReactNode, useEffect, useId, useRef, useState } from "react";
import { Link, NavLink, Outlet } from "react-router";

import type { components } from "../api/schema";
import { Avatar, UserMenu, useSignOut } from "../components/DesignFrame";
import { SignedIn } from "../components/Frame";
import { LanguageSegmented } from "../components/LanguageSwitch";
import { type Filters, difference, useRecords } from "../components/AuditLog";
import { useAdministrators, useUsers } from "../components/Administrators";
import { Icon } from "../components/Icon";
import { Badge, type BadgeTone } from "../components/ui/Badge";
import { Banner } from "../components/ui/Banner";
import { Button } from "../components/ui/Button";
import { Card } from "../components/ui/Card";
import { Modal } from "../components/ui/Dialog";
import { EmptyState } from "../components/ui/EmptyState";
import { Input } from "../components/ui/Input";
import { ErrorPanel, SkeletonRows } from "../components/ui/States";
import { Table, TableCell, TableRow } from "../components/ui/Table";
import { client } from "../lib/client";
import { ENGLISH, formatDate } from "../lib/format";
import { useMe, useSession } from "../lib/queries";
import { userId } from "../lib/session";
import { useInvitations, usePlatformOrganisations } from "./Platform";

// The Platform section built from the mock-ups (the design flag): its own frame, organisations,
// registration invitations, administrators and the audit log. Requests from the contact form are
// not built. See docs/web/platform.md and docs/web/design.md.

type Organisation = components["schemas"]["PlatformOrganisation"];
type Invitation = components["schemas"]["RegistrationInvitation"];
type User = components["schemas"]["PlatformUser"];
type AuditRecord = components["schemas"]["AuditRecord"];

interface PlatformContext {
  // platform_admin: the administrators and the audit log.
  admins: boolean;
}

function date(iso: string): string {
  return formatDate(new Date(iso));
}

function PageHeader({
  title,
  subtitle,
  action,
}: {
  title: string;
  subtitle?: string;
  action?: ReactNode;
}) {
  return (
    <div className="mb-6 flex flex-wrap items-start justify-between gap-4">
      <div className="flex flex-col gap-0.5">
        <h1 className="text-h1 text-text-primary">{title}</h1>
        {subtitle !== undefined && (
          <p className="text-small text-text-secondary">{subtitle}</p>
        )}
      </div>
      {action}
    </div>
  );
}

const noRight = (what: string) => (
  <p className="text-body text-text-secondary">
    This page is for the platform&apos;s administrators who {what}.
  </p>
);

// ---------------------------------------------------------------------------------------------
// The frame

function Logo() {
  return (
    <span
      aria-hidden="true"
      className="inline-flex h-6 w-6 shrink-0 items-center justify-center rounded-control bg-platform-brand text-micro text-bg-canvas"
    >
      C
    </span>
  );
}

interface Item {
  to: string;
  label: string;
}

function items(admins: boolean, invitations: boolean): Item[] {
  return [
    { to: "/platform", label: "Organisations" },
    ...(invitations
      ? [{ to: "/platform/invitations", label: "Invitations" }]
      : []),
    ...(admins
      ? [
          { to: "/platform/administrators", label: "Administrators" },
          { to: "/platform/audit-log", label: "Audit log" },
        ]
      : []),
  ];
}

function Links({
  list,
  onPick,
  large = false,
}: {
  list: Item[];
  onPick?: () => void;
  large?: boolean;
}) {
  return (
    <ul className="flex flex-col gap-1">
      {list.map((i) => (
        <li key={i.to}>
          <NavLink
            to={i.to}
            end
            onClick={onPick}
            className={({ isActive }) =>
              `flex items-center rounded-control px-3 ${large ? "h-11 text-h3 font-normal" : "h-9 text-body"} ${
                isActive
                  ? "bg-accent-subtle font-semibold text-accent-text"
                  : "text-text-secondary hover:bg-bg-muted"
              }`
            }
          >
            {i.label}
          </NavLink>
        </li>
      ))}
    </ul>
  );
}

function PhoneMenu({
  list,
  user,
  onClose,
}: {
  list: Item[];
  user: string | undefined;
  onClose: () => void;
}) {
  const leave = useSignOut();
  useEffect(() => {
    const onKey = (event: KeyboardEvent) => event.key === "Escape" && onClose();
    document.addEventListener("keydown", onKey);
    return () => document.removeEventListener("keydown", onKey);
  }, [onClose]);
  return (
    <div className="fixed inset-0 z-50 md:hidden">
      <div className="absolute inset-0 bg-overlay-scrim" onClick={onClose} />
      <div
        role="dialog"
        aria-modal="true"
        aria-label="Menu"
        className="absolute inset-y-0 right-0 left-15 flex flex-col bg-bg-canvas"
      >
        <div className="flex justify-end px-4 pt-4">
          <button
            type="button"
            onClick={onClose}
            className="rounded-control p-1 text-text-secondary"
          >
            <Icon icon={X} place="bar" label="Close the menu" />
          </button>
        </div>
        <nav
          aria-label="Platform"
          className="flex flex-1 flex-col gap-3 overflow-y-auto px-4 py-3"
        >
          <div className="flex flex-col rounded-small-card bg-platform-brand px-4 py-3">
            <span className="text-h3 text-bg-canvas">Crew Platform</span>
            <span className="text-caption text-border-control">
              Every organisation · actions are recorded
            </span>
          </div>
          <Links list={list} onPick={onClose} large />
          <Link
            to="/orgs"
            onClick={onClose}
            className="flex h-11 items-center gap-1 border-t border-border-default px-3 pt-3 text-h3 font-normal text-text-primary"
          >
            Organisations I work in
            <Icon icon={ChevronRight} />
          </Link>
        </nav>
        <LanguageSegmented />
        <div className="flex items-center justify-between gap-3 border-t border-border-default px-4 py-4">
          <div className="flex items-center gap-3">
            <Avatar user={user} />
            <div className="flex flex-col">
              {user !== undefined && (
                <span className="text-body-strong text-text-primary">
                  {user}
                </span>
              )}
              <span className="text-caption text-text-muted">
                Administrator
              </span>
            </div>
          </div>
          <button
            type="button"
            onClick={leave}
            className="text-body text-status-missed-text"
          >
            Sign out
          </button>
        </div>
      </div>
    </div>
  );
}

/**
 * `/platform` and its pages from the mock-ups, shown only to a platform role: the platform's own
 * top bar and menu — Organisations, Invitations (orgs.edit), Administrators and Audit log (the
 * platform_admin feature). There is no Requests item: the contact form is not built. See
 * docs/web/platform.md and docs/web/sign-in.md#the-contact-form.
 */
export function DesignPlatformFrame({
  admins,
  me = false,
}: {
  admins: boolean;
  me?: boolean;
}) {
  const session = useSession();
  const signedIn = session.data === true;
  const organisations = usePlatformOrganisations(signedIn, "");
  const invitations = useInvitations(signedIn);
  const user = useMe(me && signedIn).data?.display_name;
  const [phoneMenu, setPhoneMenu] = useState(false);
  const list = items(
    admins,
    invitations.data !== null && invitations.data !== undefined,
  );

  let body: ReactNode;
  if (organisations.data === null) {
    body = noRight("see the organisations");
  } else if (organisations.isError) {
    body = (
      <ErrorPanel
        title="The platform could not be loaded"
        onRetry={() => void organisations.refetch()}
      />
    );
  } else if (organisations.data === undefined) {
    body = <SkeletonRows />;
  } else {
    body = <Outlet context={{ admins } satisfies PlatformContext} />;
  }

  return (
    <SignedIn>
      <div className="flex min-h-svh flex-col bg-bg-canvas">
        <header className="flex h-top-bar shrink-0 items-center justify-between gap-4 border-b border-border-default px-5">
          <div className="flex min-w-0 items-center gap-3">
            <Logo />
            <span className="truncate text-h3 text-text-primary">
              Crew Platform
            </span>
            <Link
              to="/orgs"
              className="ml-6 inline-flex items-center gap-1 text-small text-text-secondary max-md:hidden"
            >
              Organisations I work in
              <Icon icon={ChevronRight} />
            </Link>
          </div>
          <div className="max-md:hidden">
            <UserMenu who="Platform administrator" user={user} />
          </div>
          <button
            type="button"
            onClick={() => setPhoneMenu(true)}
            className="rounded-control p-1 text-text-primary md:hidden"
          >
            <Icon icon={Menu} place="bar" label="Open the menu" />
          </button>
        </header>
        <div className="flex flex-1">
          <nav
            aria-label="Platform"
            className="flex w-side-menu shrink-0 flex-col border-r border-border-default bg-bg-subtle p-3 max-md:hidden"
          >
            <Links list={list} />
          </nav>
          <main className="min-w-0 flex-1 px-5 py-6 md:px-8">{body}</main>
        </div>
      </div>
      {phoneMenu && (
        <PhoneMenu
          list={list}
          user={user}
          onClose={() => setPhoneMenu(false)}
        />
      )}
    </SignedIn>
  );
}

// ---------------------------------------------------------------------------------------------
// Organisations

/** Deactivating, confirmed by typing the organisation's name: it stops a whole business. */
function Deactivate({
  org,
  onClose,
}: {
  org: Organisation;
  onClose: () => void;
}) {
  const queryClient = useQueryClient();
  const [typed, setTyped] = useState("");
  const deactivate = useMutation({
    mutationFn: async () => {
      const { response } = await client.POST(
        "/v1/platform/organisations/{org_id}/deactivate",
        { params: { path: { org_id: org.id } } },
      );
      // 409: it already is; the list is read again either way.
      if (!response.ok && response.status !== 409) {
        throw new Error("Something went wrong. Try again.");
      }
    },
    onSuccess: onClose,
    onSettled: async () => {
      await queryClient.invalidateQueries({ queryKey: ["platform"] });
      await queryClient.invalidateQueries({ queryKey: ["me"] });
    },
  });
  const matches = typed === org.name;
  return (
    <Modal
      kind="confirm"
      title={`Deactivate ${org.name}?`}
      onClose={onClose}
      footer={
        <>
          <Button onClick={onClose}>Cancel</Button>
          <Button
            variant="danger"
            disabled={!matches || deactivate.isPending}
            onClick={() => deactivate.mutate()}
          >
            Deactivate
          </Button>
        </>
      }
    >
      <div className="flex flex-col gap-4">
        <p className="text-body text-text-secondary">
          Its {org.employees}{" "}
          {org.employees === 1 ? "employee loses" : "employees lose"} access at
          once; nothing is deleted and it can be reactivated. Recorded in the
          audit log.
        </p>
        <Input
          label={`Type ${org.name} to confirm`}
          value={typed}
          autoComplete="off"
          onChange={(e) => setTyped(e.target.value)}
        />
        {deactivate.isError && (
          <Banner tone="error">{(deactivate.error as Error).message}</Banner>
        )}
      </div>
    </Modal>
  );
}

/** The row's "…" menu: Deactivate… for a working organisation, Reactivate for a deactivated one. */
function RowMenu({
  org,
  onDeactivate,
}: {
  org: Organisation;
  onDeactivate: () => void;
}) {
  const [open, setOpen] = useState(false);
  const box = useRef<HTMLDivElement>(null);
  const queryClient = useQueryClient();
  const reactivate = useMutation({
    mutationFn: async () => {
      const { response } = await client.POST(
        "/v1/platform/organisations/{org_id}/reactivate",
        { params: { path: { org_id: org.id } } },
      );
      if (!response.ok && response.status !== 409) {
        throw new Error("reactivate failed");
      }
    },
    onSettled: async () => {
      await queryClient.invalidateQueries({ queryKey: ["platform"] });
      await queryClient.invalidateQueries({ queryKey: ["me"] });
    },
  });
  useEffect(() => {
    if (!open) {
      return;
    }
    const close = (e: MouseEvent) => {
      if (!box.current?.contains(e.target as Node)) {
        setOpen(false);
      }
    };
    document.addEventListener("mousedown", close);
    return () => document.removeEventListener("mousedown", close);
  }, [open]);
  return (
    <div ref={box} className="relative">
      <button
        type="button"
        aria-label={`More for ${org.name}`}
        aria-expanded={open}
        onClick={() => setOpen(!open)}
        className="rounded-control p-1.5 text-text-secondary hover:bg-bg-muted"
      >
        <Icon icon={MoreHorizontal} />
      </button>
      {open && (
        <div className="absolute top-9 right-0 z-30 w-48 rounded-small-card border border-border-default bg-bg-canvas py-1 shadow-lg">
          {org.active ? (
            <button
              type="button"
              className="w-full px-3 py-2 text-left text-body text-status-missed-text hover:bg-bg-subtle"
              onClick={() => {
                setOpen(false);
                onDeactivate();
              }}
            >
              Deactivate…
            </button>
          ) : (
            <button
              type="button"
              disabled={reactivate.isPending}
              className="w-full px-3 py-2 text-left text-body text-text-primary hover:bg-bg-subtle"
              onClick={() => {
                setOpen(false);
                reactivate.mutate();
              }}
            >
              Reactivate
            </button>
          )}
        </div>
      )}
      {reactivate.isError && (
        <span role="alert" className="text-caption text-status-missed-text">
          Not reactivated. Try again.
        </span>
      )}
    </div>
  );
}

function StatusBadge({ org }: { org: Organisation }) {
  return org.active ? (
    <Badge tone="positive">Working</Badge>
  ) : (
    <Badge>Deactivated</Badge>
  );
}

function SearchField({
  label,
  value,
  onChange,
}: {
  label: string;
  value: string;
  onChange: (v: string) => void;
}) {
  return (
    <div className="flex h-10 w-full items-center gap-2 rounded-control border border-border-control bg-bg-canvas px-3 focus-within:border-accent-default focus-within:ring-2 focus-within:ring-accent-border md:w-96">
      <span className="text-text-muted">
        <Icon icon={Search} />
      </span>
      <input
        type="search"
        aria-label={label}
        placeholder={label}
        className="min-w-0 flex-1 bg-transparent text-body text-text-primary placeholder:text-text-muted focus:outline-none"
        value={value}
        onChange={(e) => onChange(e.target.value)}
      />
    </div>
  );
}

/**
 * `/platform` from the mock-ups: the organisations with a search — name, created, employees,
 * status — each opened with the bar that marks somebody else's organisation; with orgs.edit,
 * Deactivate… confirmed by typing the name, and Reactivate. See docs/web/platform.md#organisations.
 */
export function PlatformOrganisations() {
  const [search, setSearch] = useState("");
  const list = usePlatformOrganisations(true, search.trim());
  // The invitations need orgs.edit, so their answer also says whether organisations may change.
  const invitations = useInvitations(true).data;
  const edit = invitations !== null && invitations !== undefined;
  const [deactivating, setDeactivating] = useState<Organisation | null>(null);

  let body: ReactNode;
  if (list.isError) {
    body = (
      <ErrorPanel
        title="Organisations could not be loaded"
        onRetry={() => void list.refetch()}
      />
    );
  } else if (list.data === undefined) {
    body = <SkeletonRows />;
  } else if (list.data === null) {
    body = noRight("see the organisations");
  } else if (list.data.length === 0) {
    body = (
      <EmptyState
        title="No organisation"
        help={
          search === ""
            ? "A registration invitation lets a business create one."
            : "No organisation has this name."
        }
      />
    );
  } else {
    const orgs = list.data;
    body = (
      <>
        <div className="max-md:hidden">
          <Table
            columns={[
              { label: "Organisation" },
              { label: "Employees", align: "right" },
              { label: "Status" },
              { label: "" },
            ]}
          >
            {orgs.map((o) => (
              <TableRow key={o.id}>
                <TableCell>
                  <div className="flex flex-col">
                    <span
                      className={`text-body-strong ${o.active ? "text-text-primary" : "text-text-muted"}`}
                    >
                      {o.name}
                    </span>
                    <span className="text-caption text-text-muted">
                      Created {date(o.created_at)}
                    </span>
                  </div>
                </TableCell>
                <TableCell align="right">{o.employees}</TableCell>
                <TableCell>
                  <StatusBadge org={o} />
                </TableCell>
                <TableCell align="right">
                  <div className="flex items-center justify-end gap-4">
                    <Link
                      to={`/orgs/${o.id}`}
                      className="inline-flex h-8 items-center rounded-control border border-border-control px-4 text-body text-text-primary"
                    >
                      Open
                    </Link>
                    {edit && (
                      <RowMenu
                        org={o}
                        onDeactivate={() => setDeactivating(o)}
                      />
                    )}
                  </div>
                </TableCell>
              </TableRow>
            ))}
          </Table>
        </div>
        <ul className="flex flex-col gap-3 md:hidden">
          {orgs.map((o) => (
            <li
              key={o.id}
              className="flex items-center justify-between gap-3 rounded-card border border-border-default px-4 py-3"
            >
              <Link to={`/orgs/${o.id}`} className="flex min-w-0 flex-col">
                <span
                  className={`text-h3 ${o.active ? "text-text-primary" : "text-text-muted"}`}
                >
                  {o.name}
                </span>
                <span className="text-caption text-text-muted">
                  {`${o.active ? "" : "Deactivated · "}${o.employees} ${o.employees === 1 ? "employee" : "employees"} · since ${date(o.created_at)}`}
                </span>
              </Link>
              {edit && (
                <RowMenu org={o} onDeactivate={() => setDeactivating(o)} />
              )}
            </li>
          ))}
        </ul>
      </>
    );
  }

  return (
    <section>
      <PageHeader title="Organisations" />
      <div className="mb-4">
        <SearchField
          label="Search by name"
          value={search}
          onChange={setSearch}
        />
      </div>
      {body}
      {deactivating !== null && (
        <Deactivate org={deactivating} onClose={() => setDeactivating(null)} />
      )}
    </section>
  );
}

// ---------------------------------------------------------------------------------------------
// Registration invitations

const INVITATION_STATUS: Record<
  Invitation["status"],
  { tone: BadgeTone; label: string }
> = {
  valid: { tone: "info", label: "Valid" },
  used: { tone: "positive", label: "Used" },
  expired: { tone: "neutral", label: "Expired" },
  revoked: { tone: "neutral", label: "Revoked" },
};

/** A value to copy, read-only, with Copy beside it. */
function CopyField({ label, text }: { label: string; text: string }) {
  const [state, setState] = useState<"idle" | "copied" | "failed">("idle");
  return (
    <div className="flex flex-col gap-1">
      <div className="flex gap-2">
        <input
          aria-label={label}
          readOnly
          value={text}
          onFocus={(e) => e.target.select()}
          className="h-10 min-w-0 flex-1 rounded-control border border-border-control bg-bg-canvas px-3 font-mono text-body text-text-primary focus:outline-none"
        />
        <Button
          aria-label={`Copy the ${label.toLowerCase()}`}
          className="h-10"
          onClick={() => {
            const write =
              navigator.clipboard === undefined
                ? Promise.reject(new Error("no clipboard"))
                : navigator.clipboard.writeText(text);
            void write.then(
              () => setState("copied"),
              () => setState("failed"),
            );
          }}
        >
          {state === "copied" ? "Copied" : "Copy"}
        </Button>
      </div>
      {state === "failed" && (
        <span className="text-caption text-status-missed-text">
          Could not copy — select and copy it by hand
        </span>
      )}
    </div>
  );
}

/**
 * `/platform/invitations` from the mock-ups, with orgs.edit: create one — a link and a code, valid
 * for 14 days — and the list with each status; a used one links the organisation it created, a
 * valid one can be revoked. See docs/web/platform.md#registration-invitations.
 */
export function PlatformInvitations() {
  const queryClient = useQueryClient();
  const list = useInvitations(true);
  const [revoking, setRevoking] = useState<Invitation | null>(null);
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
        throw new Error("The invitation was not created. Try again.");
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
        throw new Error("The invitation was not revoked. Try again.");
      }
    },
    onSuccess: () => setRevoking(null),
    onSettled: refresh,
  });

  if (list.data === null) {
    return noRight("manage organisations");
  }
  const createButton = (
    <Button
      variant="primary"
      disabled={create.isPending}
      onClick={() => create.mutate()}
    >
      <Icon icon={Plus} />
      Create invitation
    </Button>
  );
  let body: ReactNode;
  if (list.isError) {
    body = (
      <ErrorPanel
        title="Invitations could not be loaded"
        onRetry={() => void list.refetch()}
      />
    );
  } else if (list.data === undefined) {
    body = <SkeletonRows />;
  } else if (list.data.length === 0) {
    body = (
      <EmptyState
        title="No invitations yet"
        help="An invitation lets one business create its organisation."
        action={createButton}
      />
    );
  } else {
    const all = list.data;
    const action = (i: Invitation) =>
      i.status === "valid" ? (
        <button
          type="button"
          disabled={revoke.isPending}
          className="text-body text-status-missed-text hover:underline"
          onClick={() => setRevoking(i)}
        >
          Revoke
        </button>
      ) : i.organisation !== undefined ? (
        <Link
          to={`/orgs/${i.organisation.id}`}
          className="inline-flex items-center gap-1 text-body text-accent-text"
        >
          <Icon icon={ArrowRight} />
          {i.organisation.name}
        </Link>
      ) : null;
    const created = (i: Invitation) =>
      `Created ${date(i.created_at)}${i.status === "valid" ? ` · expires ${date(i.expires_at)}` : ""}`;
    body = (
      <>
        <div className="max-md:hidden">
          <Table
            columns={[{ label: "Code" }, { label: "Status" }, { label: "" }]}
          >
            {all.map((i) => (
              <TableRow key={i.id}>
                <TableCell>
                  <div className="flex flex-col">
                    <span className="font-mono text-body-strong text-text-primary">
                      {i.code}
                    </span>
                    <span className="text-caption text-text-muted">
                      {created(i)}
                    </span>
                  </div>
                </TableCell>
                <TableCell>
                  <Badge tone={INVITATION_STATUS[i.status].tone}>
                    {INVITATION_STATUS[i.status].label}
                  </Badge>
                </TableCell>
                <TableCell align="right">{action(i)}</TableCell>
              </TableRow>
            ))}
          </Table>
        </div>
        <ul className="flex flex-col gap-3 md:hidden">
          {all.map((i) => (
            <li
              key={i.id}
              aria-label={i.code}
              className="flex flex-col gap-1 rounded-card border border-border-default px-4 py-3"
            >
              <span className="flex items-center justify-between gap-3">
                <span className="font-mono text-h3 text-text-primary">
                  {i.code}
                </span>
                <Badge tone={INVITATION_STATUS[i.status].tone}>
                  {INVITATION_STATUS[i.status].label}
                </Badge>
              </span>
              <span className="text-caption text-text-muted">{created(i)}</span>
              <span>{action(i)}</span>
            </li>
          ))}
        </ul>
      </>
    );
  }

  return (
    <section className="flex flex-col gap-4">
      <PageHeader
        title="Registration invitations"
        subtitle="A link lets one business create its organisation. Valid for 14 days"
        action={createButton}
      />
      {create.data !== undefined && (
        <Banner
          tone="success"
          title="Invitation created — send this link to the future owner"
        >
          <div className="flex flex-col gap-2 pt-1 text-text-primary">
            <CopyField label="Link" text={create.data.link} />
            <CopyField label="Code" text={create.data.code} />
            <span className="text-caption text-text-secondary">
              Expires {date(create.data.expires_at)}
            </span>
          </div>
        </Banner>
      )}
      {[create, revoke].map(
        (m, i) =>
          m.isError && (
            <Banner key={i} tone="error">
              {(m.error as Error).message}
            </Banner>
          ),
      )}
      {body}
      {revoking !== null && (
        <Modal
          kind="confirm"
          title={`Revoke ${revoking.code}?`}
          onClose={() => setRevoking(null)}
          footer={
            <>
              <Button onClick={() => setRevoking(null)}>Cancel</Button>
              <Button
                variant="danger"
                disabled={revoke.isPending}
                onClick={() => revoke.mutate(revoking.id)}
              >
                Revoke
              </Button>
            </>
          }
        >
          <p className="text-body text-text-secondary">
            Its link and code stop working at once; nobody can create an
            organisation with them. The invitation stays in the list as revoked.
          </p>
        </Modal>
      )}
    </section>
  );
}

// ---------------------------------------------------------------------------------------------
// Administrators

/** Removing an administrator, confirmed. */
function RemoveAdmin({ user, onClose }: { user: User; onClose: () => void }) {
  const queryClient = useQueryClient();
  const remove = useMutation({
    mutationFn: async () => {
      const { response } = await client.DELETE(
        "/v1/platform/administrators/{user_id}",
        { params: { path: { user_id: user.id } } },
      );
      if (!response.ok) {
        throw new Error("Not removed. Try again.");
      }
    },
    onSuccess: onClose,
    onSettled: () =>
      queryClient.invalidateQueries({
        queryKey: ["platform", "administrators"],
      }),
  });
  return (
    <Modal
      kind="confirm"
      title={`Remove ${user.name}?`}
      onClose={onClose}
      footer={
        <>
          <Button onClick={onClose}>Cancel</Button>
          <Button
            variant="danger"
            disabled={remove.isPending}
            onClick={() => remove.mutate()}
          >
            Remove
          </Button>
        </>
      }
    >
      <div className="flex flex-col gap-4">
        <p className="text-body text-text-secondary">
          They lose the platform at once. Their account stays, and the audit log
          keeps what they did.
        </p>
        {remove.isError && (
          <Banner tone="error">{(remove.error as Error).message}</Banner>
        )}
      </div>
    </Modal>
  );
}

/** Appoint: search users by name or email; a user exists only after signing in once. */
function Appoint({ current }: { current: User[] }) {
  const id = useId();
  const [search, setSearch] = useState("");
  const users = useUsers(search.trim());
  const queryClient = useQueryClient();
  const appoint = useMutation({
    mutationFn: async (userId: string) => {
      const { response } = await client.POST("/v1/platform/administrators", {
        body: { user_id: userId },
      });
      if (!response.ok && response.status !== 409) {
        throw new Error("Not appointed. Try again.");
      }
    },
    onSuccess: () => setSearch(""),
    onSettled: () =>
      queryClient.invalidateQueries({
        queryKey: ["platform", "administrators"],
      }),
  });
  const appointed = new Set(current.map((u) => u.id));
  const found = (users.data ?? []).filter((u) => !appointed.has(u.id));
  return (
    <Card>
      <div className="flex flex-col gap-0.5">
        <h2 id={id} className="text-h3 text-text-primary">
          Appoint an administrator
        </h2>
        <p className="text-caption text-text-muted">
          Only people who have signed in to Crew at least once can be found
        </p>
      </div>
      <Input
        aria-labelledby={id}
        placeholder="Search by name or email"
        type="search"
        value={search}
        onChange={(e) => setSearch(e.target.value)}
      />
      {users.isError && (
        <Banner tone="error">The search failed. Try again.</Banner>
      )}
      {appoint.isError && (
        <Banner tone="error">{(appoint.error as Error).message}</Banner>
      )}
      {search.trim() !== "" &&
        users.data !== undefined &&
        found.length === 0 && (
          <p className="text-small text-text-secondary">Nobody found.</p>
        )}
      <ul className="flex flex-col gap-3">
        {found.map((u) => (
          <li
            key={u.id}
            aria-label={u.name}
            className="flex items-center justify-between gap-3"
          >
            <span className="flex flex-col">
              <span className="text-body text-text-primary">{u.name}</span>
              {u.email !== undefined && (
                <span className="text-caption text-text-muted">{u.email}</span>
              )}
            </span>
            <Button
              disabled={appoint.isPending}
              onClick={() => appoint.mutate(u.id)}
            >
              Appoint
            </Button>
          </li>
        ))}
      </ul>
    </Card>
  );
}

/**
 * `/platform/administrators` from the mock-ups, with the platform_admin feature: the current
 * administrators; Remove, confirmed, never for oneself nor the last one; Appoint by searching
 * users. admins.view to see; the server checks every action. See
 * docs/web/platform.md#administrators.
 */
export function PlatformAdministrators() {
  const list = useAdministrators();
  const me = useQuery({ queryKey: ["me", "id"], queryFn: userId });
  const [removing, setRemoving] = useState<User | null>(null);
  if (list.data === null) {
    return noRight("manage administrators");
  }
  let table: ReactNode;
  if (list.isError) {
    table = (
      <ErrorPanel
        title="Administrators could not be loaded"
        onRetry={() => void list.refetch()}
      />
    );
  } else if (list.data === undefined) {
    table = <SkeletonRows rows={3} />;
  } else {
    const admins = list.data;
    const last = admins.length <= 1;
    table = (
      <Table columns={[{ label: "Administrator" }, { label: "" }]}>
        {admins.map((u) => {
          const self = me.data === u.id;
          return (
            <TableRow key={u.id}>
              <TableCell>
                <div className="flex flex-col">
                  <span className="text-body-strong text-text-primary">
                    {u.name}
                  </span>
                  <span className="text-caption text-text-muted">
                    {self ? "You" : (u.email ?? "")}
                  </span>
                </div>
              </TableCell>
              <TableCell align="right">
                {self ? (
                  <span className="text-caption text-text-muted">
                    Cannot remove yourself
                  </span>
                ) : last ? (
                  <span className="text-caption text-text-muted">
                    The last administrator stays
                  </span>
                ) : typeof me.data === "string" ? (
                  <button
                    type="button"
                    className="text-body text-status-missed-text hover:underline"
                    onClick={() => setRemoving(u)}
                  >
                    Remove
                  </button>
                ) : null}
              </TableCell>
            </TableRow>
          );
        })}
      </Table>
    );
  }
  return (
    <section>
      <PageHeader
        title="Administrators"
        subtitle="They see and do everything on the platform; every action is in the audit log"
      />
      <div className="grid items-start gap-6 lg:grid-cols-[3fr_2fr]">
        {table}
        {list.data !== undefined && <Appoint current={list.data} />}
      </div>
      {removing !== null && (
        <RemoveAdmin user={removing} onClose={() => setRemoving(null)} />
      )}
    </section>
  );
}

// ---------------------------------------------------------------------------------------------
// The audit log

const NO_FILTERS: Filters = {
  org_id: "",
  user_id: "",
  action: "",
  target_type: "",
  target_id: "",
  from: "",
  to: "",
};

function value(v: unknown): string {
  return v === undefined ? "—" : typeof v === "string" ? v : JSON.stringify(v);
}

/** A record opened: its before and after as a difference of fields, and its request on demand. */
function RecordDetail({ record }: { record: AuditRecord }) {
  const [request, setRequest] = useState(false);
  const changes = difference(record.before, record.after);
  return (
    <div className="flex flex-col gap-3 rounded-card border border-border-default bg-bg-canvas p-4">
      {changes.length === 0 ? (
        <p className="text-small text-text-secondary">No field changed.</p>
      ) : (
        <table className="w-full table-fixed border-collapse text-small">
          <thead>
            <tr className="text-left text-caption font-semibold text-text-muted">
              <th className="w-1/3 pb-1 font-semibold">Field</th>
              <th className="pb-1 font-semibold">Before</th>
              <th className="pb-1 font-semibold">After</th>
            </tr>
          </thead>
          <tbody>
            {changes.map((c) => (
              <tr key={`${c.row}.${c.field}`} className="align-top">
                <td className="py-1 pr-3 break-all text-text-primary">
                  {c.field}
                  <span className="block text-caption text-text-muted">
                    {c.row}
                  </span>
                </td>
                <td className="py-1 pr-3">
                  <span
                    className={`block rounded-control px-2 py-0.5 break-all ${
                      c.before === undefined
                        ? "text-text-muted"
                        : "bg-status-danger-surface text-status-missed-text"
                    }`}
                  >
                    {value(c.before)}
                  </span>
                </td>
                <td className="py-1">
                  <span
                    className={`block rounded-control px-2 py-0.5 break-all ${
                      c.after === undefined
                        ? "text-text-muted"
                        : "bg-status-positive-surface text-status-positive-text"
                    }`}
                  >
                    {c.after === undefined ? "— (removed)" : value(c.after)}
                  </span>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
      <button
        type="button"
        aria-expanded={request}
        className="inline-flex items-center gap-1 self-start text-small text-accent-text"
        onClick={() => setRequest(!request)}
      >
        {request ? "Hide the request" : "Show the request"}
        <Icon icon={ChevronRight} />
      </button>
      {request && (
        <pre className="overflow-x-auto rounded-control bg-bg-subtle p-3 text-caption text-text-primary">
          {record.request === undefined
            ? "No request body"
            : JSON.stringify(record.request, null, 2)}
        </pre>
      )}
    </div>
  );
}

const filterInput =
  "h-9 rounded-control border border-border-control bg-bg-canvas px-3 text-body text-text-primary placeholder:text-text-muted focus:border-accent-default focus:ring-2 focus:ring-accent-border focus:outline-none";

/**
 * `/platform/audit-log` from the mock-ups, with the platform_admin feature: filters by
 * organisation, who acted, action, target and period; newest first; a record opens to its before
 * and after as a difference of fields, and to its request. The log is read on opening, then only
 * when the filters are applied, since every read is itself recorded. See
 * docs/web/platform.md#audit-log.
 */
export function PlatformAuditLog() {
  const organisations = usePlatformOrganisations(true, "");
  const [draft, setDraft] = useState<Filters>(NO_FILTERS);
  const [applied, setApplied] = useState<Filters>(NO_FILTERS);
  const [open, setOpen] = useState<string | null>(null);
  const records = useRecords(applied);
  const orgs = new Map((organisations.data ?? []).map((o) => [o.id, o.name]));
  const set = (key: keyof Filters) => (e: { target: { value: string } }) =>
    setDraft({ ...draft, [key]: e.target.value });

  if (records.data === null) {
    return noRight("read the audit log");
  }
  let body: ReactNode;
  if (records.isError) {
    body = (
      <ErrorPanel
        title="The audit log could not be read"
        help="Check the filters and try again."
        onRetry={() => void records.refetch()}
      />
    );
  } else if (records.data === undefined) {
    body = <SkeletonRows />;
  } else if (records.data.length === 0) {
    body = (
      <EmptyState title="No records" help="Nothing matches these filters." />
    );
  } else {
    body = (
      <ul className="flex flex-col overflow-hidden rounded-card border border-border-default">
        <li
          aria-hidden="true"
          className="grid grid-cols-[8rem_10rem_10rem_1fr_1fr] gap-4 border-b border-border-default bg-bg-subtle px-4 py-2 text-caption font-semibold text-text-muted max-md:hidden"
        >
          <span>When</span>
          <span>Who</span>
          <span>Organisation</span>
          <span>Action</span>
          <span>Target</span>
        </li>
        {records.data.map((r) => {
          const isOpen = open === r.id;
          const org =
            r.org_id === undefined ? "—" : (orgs.get(r.org_id) ?? r.org_id);
          return (
            <li
              key={r.id}
              aria-label={`${r.action} ${r.occurred_at}`}
              className="border-b border-border-default last:border-b-0"
            >
              <button
                type="button"
                aria-expanded={isOpen}
                onClick={() => setOpen(isOpen ? null : r.id)}
                className="grid w-full gap-x-4 gap-y-0.5 px-4 py-3 text-left text-small hover:bg-bg-subtle md:grid-cols-[8rem_10rem_10rem_1fr_1fr]"
              >
                <span className="text-text-secondary">
                  {new Intl.DateTimeFormat(ENGLISH, {
                    day: "numeric",
                    month: "short",
                    hour: "2-digit",
                    minute: "2-digit",
                    hourCycle: "h23",
                  }).format(new Date(r.occurred_at))}
                </span>
                <span className="truncate text-text-primary" title={r.user_id}>
                  {r.user_id === undefined ? "System" : r.user_id.slice(0, 8)}
                </span>
                <span className="truncate text-text-secondary">{org}</span>
                <span className="truncate text-accent-text">{r.action}</span>
                <span className="truncate text-text-primary">
                  {[r.target_type, r.target_id].filter(Boolean).join(" · ")}
                </span>
              </button>
              {isOpen && (
                <div className="bg-bg-subtle px-4 pb-4">
                  {r.user_id !== undefined && (
                    <button
                      type="button"
                      className="mb-2 text-caption text-accent-text"
                      onClick={() => {
                        const next = { ...draft, user_id: r.user_id ?? "" };
                        setDraft(next);
                        setApplied(next);
                      }}
                    >
                      Only this user’s records
                    </button>
                  )}
                  <RecordDetail record={r} />
                </div>
              )}
            </li>
          );
        })}
      </ul>
    );
  }

  return (
    <section>
      <PageHeader
        title="Audit log"
        subtitle="Every write in every organisation, newest first. Reading the log is recorded too"
      />
      <form
        aria-label="Filters"
        className="mb-4 flex flex-wrap items-end gap-3"
        onSubmit={(e) => {
          e.preventDefault();
          setApplied(draft);
        }}
      >
        <select
          aria-label="Organisation"
          className={filterInput}
          value={draft.org_id}
          onChange={set("org_id")}
        >
          <option value="">All organisations</option>
          {(organisations.data ?? []).map((o) => (
            <option key={o.id} value={o.id}>
              {o.name}
            </option>
          ))}
        </select>
        <input
          aria-label="Who acted (user id)"
          placeholder="Anyone"
          className={filterInput}
          value={draft.user_id}
          onChange={set("user_id")}
        />
        <input
          aria-label="Action"
          placeholder="All actions"
          className={filterInput}
          value={draft.action}
          onChange={set("action")}
        />
        <input
          aria-label="Target table"
          placeholder="Target"
          className={filterInput}
          value={draft.target_type}
          onChange={set("target_type")}
        />
        <input
          aria-label="Target id"
          placeholder="Target id"
          className={filterInput}
          value={draft.target_id}
          onChange={set("target_id")}
        />
        <input
          aria-label="From"
          type="date"
          className={filterInput}
          value={draft.from}
          onChange={set("from")}
        />
        <input
          aria-label="To"
          type="date"
          className={filterInput}
          value={draft.to}
          onChange={set("to")}
        />
        <Button type="submit" variant="primary">
          Apply
        </Button>
      </form>
      {body}
    </section>
  );
}
