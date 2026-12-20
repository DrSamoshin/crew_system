import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  ArrowRight,
  ChevronDown,
  ChevronLeft,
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
import {
  type Filters,
  type Preset,
  day,
  difference,
  presetPeriod,
  useAuditActions,
  useAuditActors,
  useRecords,
} from "../components/AuditLog";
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
import type { Dictionary } from "../lib/dictionaries/en";
import { formatDate } from "../lib/format";
import {
  fill,
  pluralText,
  useLanguage,
  useLocale,
  useT,
} from "../lib/language";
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
type AuditActor = components["schemas"]["AuditActor"];

interface PlatformContext {
  // platform_admin: the administrators and the audit log.
  admins: boolean;
}

/** A date in the language of the interface: `18 Dec 2026`, `18 дек. 2026`. */
function date(iso: string, locale: string): string {
  return formatDate(new Date(iso), locale);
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

type NoRightWhat =
  | "noRightOrganisations"
  | "noRightManage"
  | "noRightAdministrators"
  | "noRightAudit";

function NoRight({ what }: { what: NoRightWhat }) {
  const t = useT();
  return (
    <p className="text-body text-text-secondary">
      {fill(t.platform.noRight, { what: t.platform[what] })}
    </p>
  );
}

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

function items(admins: boolean, invitations: boolean, t: Dictionary): Item[] {
  return [
    { to: "/platform", label: t.platform.organisations },
    ...(invitations
      ? [{ to: "/platform/invitations", label: t.platform.invitations }]
      : []),
    ...(admins
      ? [
          { to: "/platform/administrators", label: t.platform.administrators },
          { to: "/platform/audit-log", label: t.platform.auditLog },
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
  const t = useT();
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
        aria-label={t.platform.menu}
        className="absolute inset-y-0 right-0 left-15 flex flex-col bg-bg-canvas"
      >
        <div className="flex justify-end px-4 pt-4">
          <button
            type="button"
            onClick={onClose}
            className="rounded-control p-1 text-text-secondary"
          >
            <Icon icon={X} place="bar" label={t.platform.closeMenu} />
          </button>
        </div>
        <nav
          aria-label={t.platform.nav}
          className="flex flex-1 flex-col gap-3 overflow-y-auto px-4 py-3"
        >
          <div className="flex flex-col rounded-small-card bg-platform-brand px-4 py-3">
            <span className="text-h3 text-bg-canvas">{t.platform.brand}</span>
            <span className="text-caption text-border-control">
              {t.platform.everyOrganisation}
            </span>
          </div>
          <Links list={list} onPick={onClose} large />
          <Link
            to="/orgs"
            onClick={onClose}
            className="flex h-11 items-center gap-1 border-t border-border-default px-3 pt-3 text-h3 font-normal text-text-primary"
          >
            {t.platform.workIn}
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
                {t.platform.administrator}
              </span>
            </div>
          </div>
          <button
            type="button"
            onClick={leave}
            className="text-body text-status-missed-text"
          >
            {t.common.signOut}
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
  const t = useT();
  const list = items(
    admins,
    invitations.data !== null && invitations.data !== undefined,
    t,
  );

  let body: ReactNode;
  if (organisations.data === null) {
    body = <NoRight what="noRightOrganisations" />;
  } else if (organisations.isError) {
    body = (
      <ErrorPanel
        title={t.platform.loadFailed}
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
              {t.platform.brand}
            </span>
            <Link
              to="/orgs"
              className="ml-6 inline-flex items-center gap-1 text-small text-text-secondary max-md:hidden"
            >
              {t.platform.workIn}
              <Icon icon={ChevronRight} />
            </Link>
          </div>
          <div className="max-md:hidden">
            <UserMenu who={t.platform.platformAdministrator} user={user} />
          </div>
          <button
            type="button"
            onClick={() => setPhoneMenu(true)}
            className="rounded-control p-1 text-text-primary md:hidden"
          >
            <Icon icon={Menu} place="bar" label={t.platform.openMenu} />
          </button>
        </header>
        <div className="flex flex-1">
          <nav
            aria-label={t.platform.nav}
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
  const t = useT();
  const { language } = useLanguage();
  const deactivate = useMutation({
    mutationFn: async () => {
      const { response } = await client.POST(
        "/v1/platform/organisations/{org_id}/deactivate",
        { params: { path: { org_id: org.id } } },
      );
      // 409: it already is; the list is read again either way.
      if (!response.ok && response.status !== 409) {
        throw new Error(t.platform.tryAgain);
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
      title={fill(t.platform.deactivateTitle, { name: org.name })}
      onClose={onClose}
      footer={
        <>
          <Button onClick={onClose}>{t.platform.cancel}</Button>
          <Button
            variant="danger"
            disabled={!matches || deactivate.isPending}
            onClick={() => deactivate.mutate()}
          >
            {t.platform.deactivate}
          </Button>
        </>
      }
    >
      <div className="flex flex-col gap-4">
        <p className="text-body text-text-secondary">
          {pluralText(language, org.employees, t.platform.deactivateText)}
        </p>
        <Input
          label={fill(t.platform.typeToConfirm, { name: org.name })}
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
  const t = useT();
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
        aria-label={fill(t.platform.moreFor, { name: org.name })}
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
              {t.platform.deactivateMenu}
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
              {t.platform.reactivate}
            </button>
          )}
        </div>
      )}
      {reactivate.isError && (
        <span role="alert" className="text-caption text-status-missed-text">
          {t.platform.notReactivated}
        </span>
      )}
    </div>
  );
}

function StatusBadge({ org }: { org: Organisation }) {
  const t = useT();
  return org.active ? (
    <Badge tone="positive">{t.platform.working}</Badge>
  ) : (
    <Badge>{t.platform.deactivated}</Badge>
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
  const t = useT();
  const { language } = useLanguage();
  const locale = useLocale();

  let body: ReactNode;
  if (list.isError) {
    body = (
      <ErrorPanel
        title={t.platform.organisationsFailed}
        onRetry={() => void list.refetch()}
      />
    );
  } else if (list.data === undefined) {
    body = <SkeletonRows />;
  } else if (list.data === null) {
    body = <NoRight what="noRightOrganisations" />;
  } else if (list.data.length === 0) {
    body = (
      <EmptyState
        title={t.platform.noOrganisation}
        help={
          search === ""
            ? t.platform.noOrganisationHelp
            : t.platform.noOrganisationFound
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
              { label: t.platform.organisation },
              { label: t.platform.employees, align: "right" },
              { label: t.platform.status },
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
                      {fill(t.platform.organisationCreated, {
                        date: date(o.created_at, locale),
                      })}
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
                      {t.platform.open}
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
                  {`${o.active ? "" : t.platform.deactivatedPrefix}${pluralText(language, o.employees, t.platform.employeeCount)} · ${fill(t.platform.since, { date: date(o.created_at, locale) })}`}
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
      <PageHeader title={t.platform.organisations} />
      <div className="mb-4">
        <SearchField
          label={t.platform.searchByName}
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

// Each status's badge tone; its label is the dictionary's text of the same name.
const INVITATION_STATUS: Record<Invitation["status"], BadgeTone> = {
  valid: "info",
  used: "positive",
  expired: "neutral",
  revoked: "neutral",
};

/** A value to copy, read-only, with Copy beside it. */
function CopyField({ label, text }: { label: string; text: string }) {
  const [state, setState] = useState<"idle" | "copied" | "failed">("idle");
  const t = useT();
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
          aria-label={fill(t.platform.copyThe, { label: label.toLowerCase() })}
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
          {state === "copied" ? t.platform.copied : t.platform.copy}
        </Button>
      </div>
      {state === "failed" && (
        <span className="text-caption text-status-missed-text">
          {t.platform.copyFailed}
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
  const t = useT();
  const locale = useLocale();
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
        throw new Error(t.platform.notCreated);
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
        throw new Error(t.platform.notRevoked);
      }
    },
    onSuccess: () => setRevoking(null),
    onSettled: refresh,
  });

  if (list.data === null) {
    return <NoRight what="noRightManage" />;
  }
  const createButton = (
    <Button
      variant="primary"
      disabled={create.isPending}
      onClick={() => create.mutate()}
    >
      <Icon icon={Plus} />
      {t.platform.createInvitation}
    </Button>
  );
  let body: ReactNode;
  if (list.isError) {
    body = (
      <ErrorPanel
        title={t.platform.invitationsFailed}
        onRetry={() => void list.refetch()}
      />
    );
  } else if (list.data === undefined) {
    body = <SkeletonRows />;
  } else if (list.data.length === 0) {
    body = (
      <EmptyState
        title={t.platform.noInvitations}
        help={t.platform.noInvitationsHelp}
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
          {t.platform.revoke}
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
      `${fill(t.platform.invitationCreated, { date: date(i.created_at, locale) })}${
        i.status === "valid"
          ? fill(t.platform.invitationExpiresLater, {
              date: date(i.expires_at, locale),
            })
          : ""
      }`;
    body = (
      <>
        <div className="max-md:hidden">
          <Table
            columns={[
              { label: t.platform.code },
              { label: t.platform.status },
              { label: "" },
            ]}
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
                  <Badge tone={INVITATION_STATUS[i.status]}>
                    {t.platform[i.status]}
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
                <Badge tone={INVITATION_STATUS[i.status]}>
                  {t.platform[i.status]}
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
        title={t.platform.invitationsTitle}
        subtitle={t.platform.invitationsSubtitle}
        action={createButton}
      />
      {create.data !== undefined && (
        <Banner tone="success" title={t.platform.invitationMade}>
          <div className="flex flex-col gap-2 pt-1 text-text-primary">
            <CopyField label={t.platform.link} text={create.data.link} />
            <CopyField label={t.platform.code} text={create.data.code} />
            <span className="text-caption text-text-secondary">
              {fill(t.platform.expires, {
                date: date(create.data.expires_at, locale),
              })}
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
          title={fill(t.platform.revokeTitle, { code: revoking.code })}
          onClose={() => setRevoking(null)}
          footer={
            <>
              <Button onClick={() => setRevoking(null)}>
                {t.platform.cancel}
              </Button>
              <Button
                variant="danger"
                disabled={revoke.isPending}
                onClick={() => revoke.mutate(revoking.id)}
              >
                {t.platform.revoke}
              </Button>
            </>
          }
        >
          <p className="text-body text-text-secondary">
            {t.platform.revokeText}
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
  const t = useT();
  const remove = useMutation({
    mutationFn: async () => {
      const { response } = await client.DELETE(
        "/v1/platform/administrators/{user_id}",
        { params: { path: { user_id: user.id } } },
      );
      if (!response.ok) {
        throw new Error(t.platform.notRemoved);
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
      title={fill(t.platform.removeTitle, { name: user.name })}
      onClose={onClose}
      footer={
        <>
          <Button onClick={onClose}>{t.platform.cancel}</Button>
          <Button
            variant="danger"
            disabled={remove.isPending}
            onClick={() => remove.mutate()}
          >
            {t.platform.remove}
          </Button>
        </>
      }
    >
      <div className="flex flex-col gap-4">
        <p className="text-body text-text-secondary">{t.platform.removeText}</p>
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
  const t = useT();
  const appoint = useMutation({
    mutationFn: async (userId: string) => {
      const { response } = await client.POST("/v1/platform/administrators", {
        body: { user_id: userId },
      });
      if (!response.ok && response.status !== 409) {
        throw new Error(t.platform.notAppointed);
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
          {t.platform.appointTitle}
        </h2>
        <p className="text-caption text-text-muted">{t.platform.appointHelp}</p>
      </div>
      <Input
        aria-labelledby={id}
        placeholder={t.platform.searchUsers}
        type="search"
        value={search}
        onChange={(e) => setSearch(e.target.value)}
      />
      {users.isError && <Banner tone="error">{t.platform.searchFailed}</Banner>}
      {appoint.isError && (
        <Banner tone="error">{(appoint.error as Error).message}</Banner>
      )}
      {search.trim() !== "" &&
        users.data !== undefined &&
        found.length === 0 && (
          <p className="text-small text-text-secondary">
            {t.platform.nobodyFound}
          </p>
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
              {t.platform.appoint}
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
  const t = useT();
  if (list.data === null) {
    return <NoRight what="noRightAdministrators" />;
  }
  let table: ReactNode;
  if (list.isError) {
    table = (
      <ErrorPanel
        title={t.platform.administratorsFailed}
        onRetry={() => void list.refetch()}
      />
    );
  } else if (list.data === undefined) {
    table = <SkeletonRows rows={3} />;
  } else {
    const admins = list.data;
    const last = admins.length <= 1;
    table = (
      <Table columns={[{ label: t.platform.administrator }, { label: "" }]}>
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
                    {self ? t.platform.you : (u.email ?? "")}
                  </span>
                </div>
              </TableCell>
              <TableCell align="right">
                {self ? (
                  <span className="text-caption text-text-muted">
                    {t.platform.cannotRemoveSelf}
                  </span>
                ) : last ? (
                  <span className="text-caption text-text-muted">
                    {t.platform.lastStays}
                  </span>
                ) : typeof me.data === "string" ? (
                  <button
                    type="button"
                    className="text-body text-status-missed-text hover:underline"
                    onClick={() => setRemoving(u)}
                  >
                    {t.platform.remove}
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
        title={t.platform.administrators}
        subtitle={t.platform.administratorsSubtitle}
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
  const t = useT();
  return (
    <div className="flex flex-col gap-3 rounded-card border border-border-default bg-bg-canvas p-4">
      {changes.length === 0 ? (
        <p className="text-small text-text-secondary">
          {t.platform.noFieldChanged}
        </p>
      ) : (
        <table className="w-full table-fixed border-collapse text-small">
          <thead>
            <tr className="text-left text-caption font-semibold text-text-muted">
              <th className="w-1/3 pb-1 font-semibold">{t.platform.field}</th>
              <th className="pb-1 font-semibold">{t.platform.before}</th>
              <th className="pb-1 font-semibold">{t.platform.after}</th>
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
                    {c.after === undefined
                      ? t.platform.removedValue
                      : value(c.after)}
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
        {request ? t.platform.hideRequest : t.platform.showRequest}
        <Icon icon={ChevronRight} />
      </button>
      {request && (
        <pre className="overflow-x-auto rounded-control bg-bg-subtle p-3 text-caption text-text-primary">
          {record.request === undefined
            ? t.platform.noRequestBody
            : JSON.stringify(record.request, null, 2)}
        </pre>
      )}
    </div>
  );
}

const filterInput =
  "h-9 rounded-control border border-border-control bg-bg-canvas px-3 text-body text-text-primary placeholder:text-text-muted focus:border-accent-default focus:ring-2 focus:ring-accent-border focus:outline-none";

/**
 * Who acted, as a list with a search by name (the audit_filters feature): the users with records in
 * the log within the chosen organisation. Choosing one reads the log once; typing in the search
 * only narrows the list. See docs/web/platform.md#audit-log.
 */
function WhoActed({
  actors,
  value,
  onChoose,
}: {
  actors: AuditActor[];
  value: string;
  onChoose: (userId: string) => void;
}) {
  const t = useT();
  const [open, setOpen] = useState(false);
  const [search, setSearch] = useState("");
  const current =
    value === ""
      ? t.platform.anyone
      : (actors.find((a) => a.id === value)?.name ?? value.slice(0, 8));
  const words = search.trim().toLocaleLowerCase();
  const shown = actors.filter((a) =>
    a.name.toLocaleLowerCase().includes(words),
  );
  const pick = (id: string) => {
    setOpen(false);
    setSearch("");
    if (id !== value) {
      onChoose(id);
    }
  };
  const option = (id: string, name: string) => (
    <li key={id === "" ? "anyone" : id}>
      <button
        type="button"
        role="option"
        aria-selected={id === value}
        className={`w-full rounded-control px-2 py-1.5 text-left text-small hover:bg-bg-subtle ${
          id === value ? "text-accent-text" : "text-text-primary"
        }`}
        onClick={() => pick(id)}
      >
        {name}
      </button>
    </li>
  );
  return (
    <div className="relative">
      <button
        type="button"
        aria-label={t.platform.whoActedName}
        aria-haspopup="listbox"
        aria-expanded={open}
        className={`${filterInput} inline-flex min-w-36 items-center justify-between gap-2`}
        onClick={() => setOpen(!open)}
      >
        <span className="truncate">{current}</span>
        <Icon icon={ChevronDown} />
      </button>
      {open && (
        <div className="absolute top-10 left-0 z-30 flex w-64 flex-col gap-2 rounded-small-card border border-border-default bg-bg-canvas p-2 shadow-lg">
          <input
            type="search"
            aria-label={t.platform.actorSearch}
            placeholder={t.platform.actorSearch}
            className={filterInput}
            value={search}
            autoFocus
            onChange={(e) => setSearch(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === "Escape") {
                setOpen(false);
              }
            }}
          />
          <ul
            role="listbox"
            aria-label={t.platform.whoActedName}
            className="flex max-h-64 flex-col overflow-y-auto"
          >
            {words === "" && option("", t.platform.anyone)}
            {shown.map((a) => option(a.id, a.name))}
            {shown.length === 0 && (
              <li className="px-2 py-1.5 text-small text-text-muted">
                {t.platform.actorsNone}
              </li>
            )}
          </ul>
        </div>
      )}
    </div>
  );
}

/** A `YYYY-MM-DD` day as a local date. */
function asDate(d: string): Date {
  return new Date(`${d}T00:00:00`);
}

/**
 * The period as a range picker (the audit_filters feature): one field opening a calendar, with
 * presets beside it. The log is read once when both ends are chosen, never per date typed; a
 * preset applies on one click. See docs/web/platform.md#audit-log.
 */
function Period({
  from,
  to,
  onChoose,
}: {
  from: string;
  to: string;
  onChoose: (from: string, to: string) => void;
}) {
  const t = useT();
  const locale = useLocale();
  const [open, setOpen] = useState(false);
  // The first end chosen on the calendar, until the second one is.
  const [start, setStart] = useState<string | null>(null);
  const [month, setMonth] = useState(() => {
    const d = from === "" ? new Date() : asDate(from);
    return new Date(d.getFullYear(), d.getMonth(), 1);
  });
  const choose = (a: string, b: string) => {
    setOpen(false);
    setStart(null);
    if (a !== from || b !== to) {
      onChoose(a, b);
    }
  };
  const pick = (d: string) => {
    if (start === null) {
      setStart(d);
      return;
    }
    choose(start <= d ? start : d, start <= d ? d : start);
  };
  const label =
    from === ""
      ? t.platform.anyTime
      : new Intl.DateTimeFormat(locale, {
          day: "numeric",
          month: "short",
          year: "numeric",
        }).formatRange(asDate(from), asDate(to));
  const presets: [Preset, string][] = [
    ["today", t.platform.today],
    ["last7", t.platform.last7Days],
    ["last30", t.platform.last30Days],
    ["thisMonth", t.platform.thisMonth],
  ];
  // The month's days from its Monday's week; blanks before the first.
  const blanks = (month.getDay() + 6) % 7;
  const days = new Date(month.getFullYear(), month.getMonth() + 1, 0).getDate();
  const cells: (string | null)[] = [
    ...Array<null>(blanks).fill(null),
    ...Array.from({ length: days }, (_, i) =>
      day(new Date(month.getFullYear(), month.getMonth(), i + 1)),
    ),
  ];
  const weekday = new Intl.DateTimeFormat(locale, { weekday: "narrow" });
  // 2024-01-01 is a Monday.
  const weekdays = Array.from({ length: 7 }, (_, i) =>
    weekday.format(new Date(2024, 0, 1 + i)),
  );
  const lo = start ?? from;
  const hi = start ?? to;
  const step = (n: number) =>
    setMonth(new Date(month.getFullYear(), month.getMonth() + n, 1));
  return (
    <div className="relative">
      <button
        type="button"
        aria-label={t.platform.period}
        aria-haspopup="dialog"
        aria-expanded={open}
        className={`${filterInput} inline-flex min-w-40 items-center justify-between gap-2`}
        onClick={() => {
          setOpen(!open);
          setStart(null);
        }}
      >
        <span className="truncate">{label}</span>
        <Icon icon={ChevronDown} />
      </button>
      {open && (
        <div
          role="dialog"
          aria-label={t.platform.period}
          className="absolute top-10 right-0 z-30 flex gap-3 rounded-small-card border border-border-default bg-bg-canvas p-3 shadow-lg"
          onKeyDown={(e) => {
            if (e.key === "Escape") {
              setOpen(false);
            }
          }}
        >
          <ul className="flex w-36 flex-col gap-0.5">
            {presets.map(([p, name]) => (
              <li key={p}>
                <button
                  type="button"
                  className="w-full rounded-control px-2 py-1.5 text-left text-small text-text-primary hover:bg-bg-subtle"
                  onClick={() => {
                    const r = presetPeriod(p, new Date());
                    choose(r.from, r.to);
                  }}
                >
                  {name}
                </button>
              </li>
            ))}
            <li>
              <button
                type="button"
                className="w-full rounded-control px-2 py-1.5 text-left text-small text-text-secondary hover:bg-bg-subtle"
                onClick={() => choose("", "")}
              >
                {t.platform.anyTime}
              </button>
            </li>
          </ul>
          <div className="flex w-64 flex-col gap-2">
            <div className="flex items-center justify-between">
              <button
                type="button"
                aria-label={t.platform.previousMonth}
                className="rounded-control p-1 text-text-secondary hover:bg-bg-subtle"
                onClick={() => step(-1)}
              >
                <Icon icon={ChevronLeft} />
              </button>
              <span className="text-small font-medium text-text-primary">
                {new Intl.DateTimeFormat(locale, {
                  month: "long",
                  year: "numeric",
                }).format(month)}
              </span>
              <button
                type="button"
                aria-label={t.platform.nextMonth}
                className="rounded-control p-1 text-text-secondary hover:bg-bg-subtle"
                onClick={() => step(1)}
              >
                <Icon icon={ChevronRight} />
              </button>
            </div>
            <div className="grid grid-cols-7 gap-0.5 text-center text-caption text-text-muted">
              {weekdays.map((w, i) => (
                <span key={i}>{w}</span>
              ))}
            </div>
            <div className="grid grid-cols-7 gap-0.5">
              {cells.map((d, i) =>
                d === null ? (
                  <span key={`blank-${i}`} />
                ) : (
                  <button
                    key={d}
                    type="button"
                    aria-label={d}
                    aria-pressed={lo !== "" && d >= lo && d <= hi}
                    className={`h-8 rounded-control text-small ${
                      lo !== "" && d >= lo && d <= hi
                        ? "bg-accent-subtle text-accent-text"
                        : "text-text-primary hover:bg-bg-subtle"
                    }`}
                    onClick={() => pick(d)}
                  >
                    {asDate(d).getDate()}
                  </button>
                ),
              )}
            </div>
          </div>
        </div>
      )}
    </div>
  );
}

/**
 * `/platform/audit-log` from the mock-ups, with the platform_admin feature: filters by
 * organisation, who acted, action, target and period; newest first; a record opens to its before
 * and after as a difference of fields, and to its request. The log is read on opening, then only
 * when the filters are applied, since every read is itself recorded. See
 * docs/web/platform.md#audit-log.
 */
export function PlatformAuditLog({ filters = false }: { filters?: boolean }) {
  const organisations = usePlatformOrganisations(true, "");
  const [draft, setDraft] = useState<Filters>(NO_FILTERS);
  const [applied, setApplied] = useState<Filters>(NO_FILTERS);
  const [open, setOpen] = useState<string | null>(null);
  const records = useRecords(applied);
  // With audit_filters: who acted within the chosen organisation, for the list and the names.
  const actors = useAuditActors(applied.org_id, filters);
  const actions = useAuditActions(applied.org_id, filters);
  const names = new Map((actors.data ?? []).map((a) => [a.id, a.name]));
  const orgs = new Map((organisations.data ?? []).map((o) => [o.id, o.name]));
  const t = useT();
  const locale = useLocale();
  const set = (key: keyof Filters) => (e: { target: { value: string } }) =>
    setDraft({ ...draft, [key]: e.target.value });
  // With audit_filters every filter but the target reads the log on choosing; the target only on
  // Enter or on leaving its field. A filter not yet committed (a target being typed) is not read.
  const choose = (key: keyof Filters, v: string) => {
    setDraft({ ...draft, [key]: v });
    setApplied({ ...applied, [key]: v });
  };
  const commitTarget = () => {
    if (draft.target_id.trim() !== applied.target_id) {
      setApplied({ ...applied, target_id: draft.target_id.trim() });
    }
  };

  if (records.data === null) {
    return <NoRight what="noRightAudit" />;
  }
  let body: ReactNode;
  if (records.isError) {
    body = (
      <ErrorPanel
        title={t.platform.auditFailed}
        help={t.platform.checkFilters}
        onRetry={() => void records.refetch()}
      />
    );
  } else if (records.data === undefined) {
    body = <SkeletonRows />;
  } else if (records.data.length === 0) {
    body = (
      <EmptyState title={t.platform.noRecords} help={t.platform.noMatch} />
    );
  } else {
    body = (
      <ul className="flex flex-col overflow-hidden rounded-card border border-border-default">
        <li
          aria-hidden="true"
          className="grid grid-cols-[8rem_10rem_10rem_1fr_1fr] gap-4 border-b border-border-default bg-bg-subtle px-4 py-2 text-caption font-semibold text-text-muted max-md:hidden"
        >
          <span>{t.platform.when}</span>
          <span>{t.platform.who}</span>
          <span>{t.platform.organisation}</span>
          <span>{t.platform.action}</span>
          <span>{t.platform.target}</span>
        </li>
        {records.data.map((r) => {
          const isOpen = open === r.id;
          const org =
            r.org_id === undefined ? "—" : (orgs.get(r.org_id) ?? r.org_id);
          const when = new Intl.DateTimeFormat(locale, {
            day: "numeric",
            month: "short",
            hour: "2-digit",
            minute: "2-digit",
            hourCycle: "h23",
          }).format(new Date(r.occurred_at));
          // With audit_filters who acted reads as a name.
          const who =
            r.user_id === undefined
              ? ""
              : (names.get(r.user_id) ?? r.user_id.slice(0, 8));
          return (
            <li
              key={r.id}
              aria-label={`${r.action} ${r.occurred_at}`}
              className="border-b border-border-default last:border-b-0"
            >
              {filters ? (
                // With audit_filters who acted and the target set their filter: the history of one
                // person or one row without copying an id; the rest of the row opens the record.
                <div className="grid w-full gap-x-4 gap-y-0.5 px-4 py-3 text-left text-small hover:bg-bg-subtle md:grid-cols-[8rem_10rem_10rem_1fr_1fr]">
                  <button
                    type="button"
                    aria-expanded={isOpen}
                    className="text-left text-text-secondary"
                    onClick={() => setOpen(isOpen ? null : r.id)}
                  >
                    {when}
                  </button>
                  {r.user_id === undefined ? (
                    <span className="truncate text-text-primary">
                      {t.platform.system}
                    </span>
                  ) : (
                    <button
                      type="button"
                      aria-label={fill(t.platform.onlyThisUser, { name: who })}
                      title={fill(t.platform.onlyThisUser, { name: who })}
                      className="truncate text-left text-text-primary hover:text-accent-text hover:underline"
                      onClick={() => choose("user_id", r.user_id ?? "")}
                    >
                      {who}
                    </button>
                  )}
                  <span className="truncate text-text-secondary">{org}</span>
                  <button
                    type="button"
                    className="truncate text-left text-accent-text"
                    onClick={() => setOpen(isOpen ? null : r.id)}
                  >
                    {r.action}
                  </button>
                  {r.target_id === undefined ? (
                    <span className="truncate text-text-primary">
                      {r.target_type ?? ""}
                    </span>
                  ) : (
                    <button
                      type="button"
                      aria-label={t.platform.onlyThisTarget}
                      title={t.platform.onlyThisTarget}
                      className="truncate text-left text-text-primary hover:text-accent-text hover:underline"
                      onClick={() => choose("target_id", r.target_id ?? "")}
                    >
                      {[r.target_type, r.target_id].filter(Boolean).join(" · ")}
                    </button>
                  )}
                </div>
              ) : (
                <button
                  type="button"
                  aria-expanded={isOpen}
                  onClick={() => setOpen(isOpen ? null : r.id)}
                  className="grid w-full gap-x-4 gap-y-0.5 px-4 py-3 text-left text-small hover:bg-bg-subtle md:grid-cols-[8rem_10rem_10rem_1fr_1fr]"
                >
                  <span className="text-text-secondary">{when}</span>
                  <span
                    className="truncate text-text-primary"
                    title={r.user_id}
                  >
                    {r.user_id === undefined
                      ? t.platform.system
                      : r.user_id.slice(0, 8)}
                  </span>
                  <span className="truncate text-text-secondary">{org}</span>
                  <span className="truncate text-accent-text">{r.action}</span>
                  <span className="truncate text-text-primary">
                    {[r.target_type, r.target_id].filter(Boolean).join(" · ")}
                  </span>
                </button>
              )}
              {isOpen && filters && (
                <div className="bg-bg-subtle px-4 pb-4">
                  <RecordDetail record={r} />
                </div>
              )}
              {isOpen && !filters && (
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
                      {t.platform.onlyUser}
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

  if (filters) {
    return (
      <section>
        <PageHeader
          title={t.platform.auditLog}
          subtitle={t.platform.auditSubtitle}
        />
        {/* No Apply button: every read of the log is recorded, so nothing reads it per keystroke. */}
        <form
          aria-label={t.platform.filters}
          className="mb-4 flex flex-wrap items-end gap-3"
          onSubmit={(e) => {
            e.preventDefault();
            commitTarget();
          }}
        >
          <select
            aria-label={t.platform.organisation}
            className={filterInput}
            value={applied.org_id}
            onChange={(e) => choose("org_id", e.target.value)}
          >
            <option value="">{t.platform.allOrganisations}</option>
            {(organisations.data ?? []).map((o) => (
              <option key={o.id} value={o.id}>
                {o.name}
              </option>
            ))}
          </select>
          <WhoActed
            actors={actors.data ?? []}
            value={applied.user_id}
            onChoose={(id) => choose("user_id", id)}
          />
          <select
            aria-label={t.platform.action}
            className={filterInput}
            value={applied.action}
            onChange={(e) => choose("action", e.target.value)}
          >
            <option value="">{t.platform.allActions}</option>
            {/* The chosen action stays listed when another organisation has none of it. */}
            {applied.action !== "" &&
              !(actions.data ?? []).includes(applied.action) && (
                <option value={applied.action}>{applied.action}</option>
              )}
            {(actions.data ?? []).map((a) => (
              <option key={a} value={a}>
                {a}
              </option>
            ))}
          </select>
          <input
            aria-label={t.platform.targetId}
            placeholder={t.platform.targetId}
            className={filterInput}
            value={draft.target_id}
            onChange={set("target_id")}
            onBlur={commitTarget}
            onKeyDown={(e) => {
              if (e.key === "Enter") {
                e.preventDefault();
                commitTarget();
              }
            }}
          />
          <Period
            from={applied.from}
            to={applied.to}
            onChoose={(from, to) => {
              setDraft({ ...draft, from, to });
              setApplied({ ...applied, from, to });
            }}
          />
        </form>
        {body}
      </section>
    );
  }

  return (
    <section>
      <PageHeader
        title={t.platform.auditLog}
        subtitle={t.platform.auditSubtitle}
      />
      <form
        aria-label={t.platform.filters}
        className="mb-4 flex flex-wrap items-end gap-3"
        onSubmit={(e) => {
          e.preventDefault();
          setApplied(draft);
        }}
      >
        <select
          aria-label={t.platform.organisation}
          className={filterInput}
          value={draft.org_id}
          onChange={set("org_id")}
        >
          <option value="">{t.platform.allOrganisations}</option>
          {(organisations.data ?? []).map((o) => (
            <option key={o.id} value={o.id}>
              {o.name}
            </option>
          ))}
        </select>
        <input
          aria-label={t.platform.whoActed}
          placeholder={t.platform.anyone}
          className={filterInput}
          value={draft.user_id}
          onChange={set("user_id")}
        />
        <input
          aria-label={t.platform.action}
          placeholder={t.platform.allActions}
          className={filterInput}
          value={draft.action}
          onChange={set("action")}
        />
        <input
          aria-label={t.platform.targetTable}
          placeholder={t.platform.target}
          className={filterInput}
          value={draft.target_type}
          onChange={set("target_type")}
        />
        <input
          aria-label={t.platform.targetId}
          placeholder={t.platform.targetId}
          className={filterInput}
          value={draft.target_id}
          onChange={set("target_id")}
        />
        <input
          aria-label={t.platform.from}
          type="date"
          className={filterInput}
          value={draft.from}
          onChange={set("from")}
        />
        <input
          aria-label={t.platform.to}
          type="date"
          className={filterInput}
          value={draft.to}
          onChange={set("to")}
        />
        <Button type="submit" variant="primary">
          {t.platform.apply}
        </Button>
      </form>
      {body}
    </section>
  );
}
