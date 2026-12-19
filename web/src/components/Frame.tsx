import { useQueryClient } from "@tanstack/react-query";
import type { ReactNode } from "react";
import {
  Link,
  Navigate,
  NavLink,
  Outlet,
  useNavigate,
  useParams,
} from "react-router";

import { useAccess, useMyOrganisations, useSession } from "../lib/queries";
import { landing, landingIn, sections } from "../lib/sections";
import { signOut } from "../lib/session";

/** The user's menu in the top bar, with sign-out. */
function UserMenu() {
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  return (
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
  );
}

/** The top bar: the current organisation, if any, and the user's menu. */
export function TopBar({ children }: { children?: ReactNode }) {
  return (
    <header className="flex items-center justify-between gap-4 border-b border-gray-200 p-3">
      <div className="flex items-center gap-3">{children}</div>
      <UserMenu />
    </header>
  );
}

/**
 * Pages for a signed-in person. Without a session it sends the person to sign in; the top bar
 * comes with the page, since inside an organisation it names it.
 */
export function SignedIn({ children }: { children: ReactNode }) {
  const session = useSession();
  if (session.data === false) {
    return <Navigate to="/sign-in" replace />;
  }
  if (session.data !== true) {
    return <p className="p-6 text-sm text-gray-500">Loading…</p>;
  }
  return <div className="min-h-svh">{children}</div>;
}

/**
 * The frame inside an organisation: the top bar with the organisation and a switcher when there is
 * more than one, the side menu of sections by rights, and the bar that marks somebody else's
 * organisation. See docs/web/_index.md#the-frame.
 */
export function OrgFrame() {
  const { orgId = "" } = useParams();
  const session = useSession();
  const mine = useMyOrganisations(session.data === true);
  const access = useAccess(orgId, session.data === true);

  const organisations = mine.data?.organisations ?? [];
  const current = organisations.find((o) => o.id === orgId);
  const list =
    access.data === undefined
      ? []
      : sections(orgId, access.data, mine.data?.platform ?? false);

  return (
    <SignedIn>
      <TopBar>
        <span className="font-semibold">{current?.name ?? ""}</span>
        {organisations.length > 1 && (
          <Link className="text-sm text-gray-700 underline" to="/orgs">
            Switch organisation
          </Link>
        )}
      </TopBar>
      {access.data !== undefined && access.data.employee_id === undefined && (
        <p
          className="bg-amber-100 px-3 py-2 text-sm text-amber-900"
          role="status"
        >
          You are acting as the platform in this organisation. Your actions are
          recorded.
        </p>
      )}
      <div className="flex flex-col sm:flex-row">
        <nav
          aria-label="Sections"
          className="border-gray-200 p-3 sm:w-48 sm:border-r"
        >
          <ul className="flex flex-wrap gap-3 sm:flex-col">
            {list.map((s) => (
              <li key={s.key}>
                <NavLink to={s.to}>{s.label}</NavLink>
              </li>
            ))}
          </ul>
        </nav>
        <main className="flex-1 p-6">
          {access.isError && <p>This organisation is not available.</p>}
          {access.isPending && (
            <p className="text-sm text-gray-500">Loading…</p>
          )}
          {access.data !== undefined && <Outlet />}
        </main>
      </div>
    </SignedIn>
  );
}

/** `/orgs/{org_id}`: entering an organisation lands in its first section. */
export function OrgLanding({
  landing: byRole = false,
  design = false,
}: {
  landing?: boolean;
  design?: boolean;
}) {
  const { orgId = "" } = useParams();
  const mine = useMyOrganisations();
  const access = useAccess(orgId);
  if (mine.isError) {
    return <p>Something went wrong.</p>;
  }
  if (access.data === undefined || mine.data === undefined) {
    return <p className="text-sm text-gray-500">Loading…</p>;
  }
  // The landing feature: an owner in Points, anybody else in their first section.
  const to = byRole
    ? landingIn(orgId, access.data, mine.data.platform, design)
    : landing(sections(orgId, access.data, mine.data.platform))?.to;
  if (to === undefined) {
    return <p>There is nothing here you may see.</p>;
  }
  return <Navigate to={to} replace />;
}
