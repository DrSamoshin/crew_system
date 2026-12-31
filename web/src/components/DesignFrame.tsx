import { useQueryClient } from "@tanstack/react-query";
import { ChevronDown, ChevronRight, Menu, User, X } from "lucide-react";
import { type ReactNode, useEffect, useRef, useState } from "react";
import {
  Link,
  NavLink,
  Outlet,
  useLocation,
  useNavigate,
  useOutletContext,
  useParams,
} from "react-router";

import {
  useAccess,
  useMe,
  useMyClaude,
  useMyOrganisations,
  useSession,
} from "../lib/queries";
import { menu, type MenuSection, sectionOf, type Tab } from "../lib/sections";
import type { Dictionary } from "../lib/dictionaries/en";
import { fill, useT } from "../lib/language";
import { forgetLists } from "../lib/listView";
import { signOut } from "../lib/session";
import { SignedIn } from "./Frame";
import { LanguageList, LanguageSegmented } from "./LanguageSwitch";
import { Icon } from "./Icon";
import { Banner } from "./ui/Banner";
import { SkeletonRows } from "./ui/States";

// The frame of an organisation built from the mock-ups (the design flag): the top bar with the
// organisation and its switcher, the side menu on a desktop and the menu over a scrim on a phone,
// the sections of docs/web/_index.md#the-frame and their tabs, and the permanent bar inside
// somebody else's organisation (docs/web/sign-in.md#choosing-an-organisation).

type FrameContext = { section: MenuSection | undefined };

/** The section of the page being shown, for its header and tabs. */
export function useSection(): MenuSection | undefined {
  return useOutletContext<FrameContext | undefined>()?.section;
}

/**
 * A section's page header: the section's name on the left, the page's main action on the right,
 * and the section's tabs under it (docs/web/design.md, Patterns).
 */
export function SectionHeader({
  action,
  subtitle,
  tabs,
}: {
  action?: ReactNode;
  // A line under the title, such as the organisation's name.
  subtitle?: ReactNode;
  // The tabs of a section whose tabs belong to the page, such as Stock's of the chosen point.
  tabs?: Tab[];
}) {
  const found = useSection();
  const section =
    found === undefined || tabs === undefined ? found : { ...found, tabs };
  const { search, pathname } = useLocation();
  // On a phone the tabs scroll sideways (docs/web/stock.md): the open one is brought into sight.
  const strip = useRef<HTMLDivElement>(null);
  const count = section?.tabs.length ?? 0;
  useEffect(() => {
    const open = strip.current?.querySelector<HTMLElement>(
      '[aria-current="page"]',
    );
    if (strip.current !== null && open) {
      strip.current.scrollLeft =
        open.offsetLeft - (strip.current.clientWidth - open.offsetWidth) / 2;
    }
  }, [pathname, count]);
  if (section === undefined) {
    return null;
  }
  // The month chosen in Economics is kept between its tabs (docs/web/costs.md), once it has more
  // than Payroll: with the costs feature.
  const month =
    section.key === "economics" && section.tabs.length > 1
      ? new URLSearchParams(search).get("month")
      : null;
  const tabTo = (to: string) =>
    month === null ? to : `${to}?${new URLSearchParams({ month }).toString()}`;
  return (
    <div className="mb-6 flex flex-col gap-3">
      <div className="flex items-center justify-between gap-4">
        <div className="flex flex-col gap-0.5">
          <h1 className="text-h1 text-text-primary">{section.label}</h1>
          {subtitle !== undefined && (
            <p className="text-small text-text-muted max-md:hidden">
              {subtitle}
            </p>
          )}
        </div>
        {action}
      </div>
      {section.tabs.length > 0 && (
        <div ref={strip} className="relative max-md:overflow-x-auto">
          <nav
            aria-label={section.label}
            className="flex gap-6 border-b border-border-default max-md:w-max max-md:min-w-full"
          >
            {section.tabs.map((tab) => (
              <NavLink
                key={tab.to}
                to={tabTo(tab.to)}
                end={tab.end === true}
                className={({ isActive }) =>
                  `-mb-px border-b-2 pb-2 text-body max-md:whitespace-nowrap ${
                    isActive
                      ? "border-accent-default text-accent-text"
                      : "border-transparent text-text-secondary hover:text-text-primary"
                  }`
                }
              >
                {tab.label}
              </NavLink>
            ))}
          </nav>
        </div>
      )}
    </div>
  );
}

/** Signs out, forgets everything of the user, and goes to `to`: sign-in unless said otherwise. */
export function useSignOut(to = "/sign-in") {
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  return async () => {
    try {
      await signOut();
    } finally {
      // Nothing of the previous user stays on a shared device.
      queryClient.clear();
      forgetLists();
      navigate(to, { replace: true });
    }
  };
}

/** The initials of a name: the first letters of its first and last words, "Tomas Paulauskas" → "TP". */
export function initials(name: string): string {
  const words = name
    .trim()
    .split(/\s+/)
    .filter((w) => w !== "");
  const first = words[0];
  const last = words.length > 1 ? words[words.length - 1] : undefined;
  return [first, last]
    .map((w) => (w === undefined ? "" : (Array.from(w)[0] ?? "")))
    .join("")
    .toUpperCase();
}

/** The user's initials (the me feature), or a generic figure before the name is known. */
export function Avatar({ user }: { user?: string | undefined }) {
  const letters = user === undefined ? "" : initials(user);
  return (
    <span className="inline-flex h-7 w-7 items-center justify-center rounded-full bg-bg-muted text-micro text-text-secondary">
      {letters === "" ? (
        <Icon icon={User} />
      ) : (
        <span aria-hidden="true">{letters}</span>
      )}
    </span>
  );
}

/**
 * The user's menu under the avatar: their name, who they are here, Claude while it is theirs, and
 * sign-out.
 */
export function UserMenu({
  who,
  user,
  claude,
}: {
  who: string;
  user?: string | undefined;
  // The claude feature: the organisation My Claude is drawn in, shown to whoever holds claude in
  // any organisation (docs/web/claude.md#my-claude).
  claude?: string | undefined;
}) {
  const [open, setOpen] = useState(false);
  const leave = useSignOut();
  const box = useRef<HTMLDivElement>(null);
  const t = useT();
  useEffect(() => {
    if (!open) {
      return;
    }
    const close = (event: MouseEvent | KeyboardEvent) => {
      if (
        event instanceof KeyboardEvent
          ? event.key === "Escape"
          : !box.current?.contains(event.target as Node)
      ) {
        setOpen(false);
      }
    };
    document.addEventListener("mousedown", close);
    document.addEventListener("keydown", close);
    return () => {
      document.removeEventListener("mousedown", close);
      document.removeEventListener("keydown", close);
    };
  }, [open]);
  return (
    <div ref={box} className="relative">
      <button
        type="button"
        aria-label={t.common.yourMenu}
        aria-expanded={open}
        onClick={() => setOpen(!open)}
        className="rounded-full focus-visible:outline-2 focus-visible:outline-accent-default"
      >
        <Avatar user={user} />
      </button>
      {open && (
        <div className="absolute top-10 right-0 z-40 w-60 rounded-small-card border border-border-default bg-bg-canvas py-2 shadow-lg">
          <div className="flex flex-col border-b border-border-default px-4 pb-2">
            {user !== undefined && (
              <span className="text-body-strong text-text-primary">{user}</span>
            )}
            <span className="text-caption text-text-muted">{who}</span>
          </div>
          {claude !== undefined && (
            <Link
              to="/me/claude"
              state={{ orgId: claude }}
              onClick={() => setOpen(false)}
              className="mt-2 block w-full px-4 py-2 text-left text-body text-text-primary hover:bg-bg-subtle"
            >
              {t.claude.mine.menu}
            </Link>
          )}
          <LanguageList />
          <button
            type="button"
            onClick={leave}
            className="mt-2 w-full px-4 py-2 text-left text-body text-status-missed-text hover:bg-bg-subtle"
          >
            {t.common.signOut}
          </button>
        </div>
      )}
    </div>
  );
}

function Logo() {
  return (
    <span
      aria-hidden="true"
      className="inline-block h-6 w-6 shrink-0 rounded-control bg-accent-default"
    />
  );
}

function MenuLinks({
  list,
  active,
  onPick,
}: {
  list: MenuSection[];
  active: MenuSection["key"] | undefined;
  onPick?: () => void;
}) {
  const item = (section: MenuSection) => (
    <li key={section.key}>
      <Link
        to={section.to}
        onClick={onPick}
        aria-current={section.key === active ? "page" : undefined}
        className={`flex h-9 items-center rounded-control px-3 text-body ${
          section.key === active
            ? "bg-accent-subtle font-semibold text-accent-text"
            : "text-text-secondary hover:bg-bg-muted"
        }`}
      >
        {section.label}
      </Link>
    </li>
  );
  const top = list.filter((s) => !s.bottom);
  const bottom = list.filter((s) => s.bottom);
  return (
    <>
      <ul className="flex flex-col gap-1">{top.map(item)}</ul>
      {bottom.length > 0 && (
        <ul className="mt-auto flex flex-col gap-1 border-t border-border-default pt-3">
          {bottom.map(item)}
        </ul>
      )}
    </>
  );
}

/** The phone's menu: over a scrim, opened from the top bar. */
function PhoneMenu({
  name,
  who,
  user,
  claude,
  switcher,
  list,
  active,
  onClose,
}: {
  name: string;
  who: string;
  user: string | undefined;
  claude: string | undefined;
  switcher: boolean;
  list: MenuSection[];
  active: MenuSection["key"] | undefined;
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
      <div
        data-testid="menu-scrim"
        className="absolute inset-0 bg-overlay-scrim"
        onClick={onClose}
      />
      <div
        role="dialog"
        aria-modal="true"
        aria-label={t.frame.menu}
        className="absolute inset-y-0 right-0 left-15 flex flex-col bg-bg-canvas"
      >
        <div className="flex justify-end px-4 pt-4">
          <button
            type="button"
            onClick={onClose}
            className="rounded-control p-1 text-text-secondary"
          >
            <Icon icon={X} place="bar" label={t.frame.closeMenu} />
          </button>
        </div>
        <nav
          aria-label={t.frame.sections}
          className="flex flex-1 flex-col gap-3 overflow-y-auto px-4 py-3"
        >
          <div className="flex items-center gap-3 rounded-small-card border border-border-default bg-bg-subtle p-3">
            <span className="inline-flex h-10 w-10 items-center justify-center rounded-small-card bg-accent-subtle text-h3 text-accent-text">
              {name.slice(0, 1).toUpperCase()}
            </span>
            <div className="flex flex-col">
              <span className="text-body-strong text-text-primary">{name}</span>
              {switcher && (
                <Link
                  to="/orgs"
                  onClick={onClose}
                  className="inline-flex items-center text-caption text-accent-text"
                >
                  {t.frame.switchOrganisation}
                  <Icon icon={ChevronRight} />
                </Link>
              )}
            </div>
          </div>
          <MenuLinks list={list} active={active} onPick={onClose} />
        </nav>
        {claude !== undefined && (
          <Link
            to="/me/claude"
            state={{ orgId: claude }}
            onClick={onClose}
            className="border-t border-border-default px-4 py-3 text-body text-text-primary"
          >
            {t.claude.mine.menu}
          </Link>
        )}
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
              <span className="text-caption text-text-muted">{who}</span>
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

/** The menu's sections and tabs named in the interface's language (lib/sections names them in English). */
function spoken(list: MenuSection[], t: Dictionary): MenuSection[] {
  const name = (label: string) => {
    const key = label.toLowerCase();
    return Object.hasOwn(t.menu, key)
      ? t.menu[key as keyof Dictionary["menu"]]
      : label;
  };
  return list.map((s) => ({
    ...s,
    label: name(s.label),
    tabs: s.tabs.map((tab) => ({ ...tab, label: name(tab.label) })),
  }));
}

/** The frame inside an organisation, from the mock-ups. See docs/web/_index.md#the-frame. */
export function DesignOrgFrame({
  me = false,
  costs = false,
  report = false,
  equipment = false,
  catalogue = false,
  stock = false,
  purchasing = false,
  sales = false,
  profit = false,
  claude = false,
  orgId: given,
}: {
  // The organisation, when the page's address does not name it (My Claude).
  orgId?: string;
  me?: boolean;
  // The costs feature: Economics shows with costs too, with its Costs tab.
  costs?: boolean;
  // The month_report feature: the Month report tab, where Economics opens with costs.
  report?: boolean;
  // The equipment feature: the Equipment tab.
  equipment?: boolean;
  // The catalogue feature: Catalogue in the menu.
  catalogue?: boolean;
  // The stock feature: Stock in the menu.
  stock?: boolean;
  // The restocking feature: Stock in the menu with purchasing too (#1036).
  purchasing?: boolean;
  // The sales feature: Sales in the menu (#1128).
  sales?: boolean;
  // The month_economics feature: the tab Profit in place of Month report (#1313).
  profit?: boolean;
  // The claude feature: Claude in the user's menu while it is theirs.
  claude?: boolean;
}) {
  const params = useParams();
  const orgId = given ?? params.orgId ?? "";
  const { pathname } = useLocation();
  const session = useSession();
  const mine = useMyOrganisations(session.data === true);
  // The me feature: the user's own name from /v1/me, the same in every organisation.
  const user = useMe(me && session.data === true).data?.display_name;
  const access = useAccess(orgId, session.data === true && orgId !== "");
  // Claude is the user's while /v1/me/claude answers: claude held in some organisation.
  const myClaude = useMyClaude(claude && session.data === true).data;
  const claudeAddress =
    claude && myClaude !== undefined && myClaude !== null ? orgId : undefined;
  const [phoneMenu, setPhoneMenu] = useState(false);
  const t = useT();

  const organisations = mine.data?.organisations ?? [];
  const current = organisations.find((o) => o.id === orgId);
  const name = current?.name ?? "";
  // The user's roles here and the organisation, under their name.
  const who = [current?.roles.join(", "), name].filter(Boolean).join(" · ");
  const switcher = organisations.length > 1;
  const list =
    access.data === undefined
      ? []
      : spoken(
          menu(
            orgId,
            access.data,
            mine.data?.platform ?? false,
            costs,
            report,
            equipment,
            catalogue,
            stock,
            purchasing,
            sales,
            profit,
          ),
          t,
        );
  const activeKey = sectionOf(orgId, pathname);
  const section = list.find((s) => s.key === activeKey);
  const asPlatform =
    access.data !== undefined && access.data.employee_id === undefined;

  return (
    <SignedIn>
      <div className="flex min-h-svh flex-col bg-bg-canvas">
        <header className="flex h-top-bar shrink-0 items-center justify-between gap-4 border-b border-border-default px-5">
          <div className="flex min-w-0 items-center gap-3">
            <Logo />
            {switcher ? (
              <>
                <span className="truncate text-h3 text-text-primary max-md:hidden">
                  {name}
                </span>
                <Link
                  to="/orgs"
                  className="inline-flex items-center gap-1 text-small text-text-secondary max-md:hidden"
                >
                  {t.frame.switchOrganisation}
                  <Icon icon={ChevronDown} />
                </Link>
                <Link
                  to="/orgs"
                  aria-label={fill(t.frame.nameSwitch, { name })}
                  className="inline-flex items-center gap-1 truncate text-h3 text-text-primary md:hidden"
                >
                  {name}
                  <Icon icon={ChevronDown} />
                </Link>
              </>
            ) : (
              <span className="truncate text-h3 text-text-primary">{name}</span>
            )}
          </div>
          <div className="max-md:hidden">
            <UserMenu who={who} user={user} claude={claudeAddress} />
          </div>
          <button
            type="button"
            onClick={() => setPhoneMenu(true)}
            className="rounded-control p-1 text-text-primary md:hidden"
          >
            <Icon icon={Menu} place="bar" label={t.frame.openMenu} />
          </button>
        </header>
        {asPlatform && (
          <p
            role="status"
            className="border-b border-status-warning-border bg-status-warning-surface px-5 py-2 text-small text-status-absence-text"
          >
            {t.platform.actingAsPlatform}
          </p>
        )}
        <div className="flex flex-1">
          <nav
            aria-label={t.frame.sections}
            className="flex w-side-menu shrink-0 flex-col border-r border-border-default bg-bg-subtle p-3 max-md:hidden"
          >
            <MenuLinks list={list} active={activeKey} />
          </nav>
          <main className="min-w-0 flex-1 px-5 py-6 md:px-8">
            {access.isError && (
              <Banner tone="error">{t.frame.notAvailable}</Banner>
            )}
            {access.isPending && <SkeletonRows />}
            {access.data !== undefined && (
              <Outlet context={{ section } satisfies FrameContext} />
            )}
          </main>
        </div>
      </div>
      {phoneMenu && (
        <PhoneMenu
          name={name}
          who={who}
          user={user}
          claude={claudeAddress}
          switcher={switcher}
          list={list}
          active={activeKey}
          onClose={() => setPhoneMenu(false)}
        />
      )}
    </SignedIn>
  );
}
