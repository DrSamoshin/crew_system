import type { ReactNode } from "react";
import { Navigate, useParams } from "react-router";

import { useT } from "../lib/language";
import { useAccess, useMyOrganisations, useSession } from "../lib/queries";
import { landing, landingIn, sections } from "../lib/sections";

/**
 * Pages for a signed-in person. Without a session it sends the person to sign in; the top bar
 * comes with the page, since inside an organisation it names it.
 */
export function SignedIn({ children }: { children: ReactNode }) {
  const session = useSession();
  const t = useT();
  if (session.data === false) {
    return <Navigate to="/sign-in" replace />;
  }
  if (session.data !== true) {
    return (
      <p className="p-6 text-sm text-gray-500">{`${t.common.loading}…`}</p>
    );
  }
  return <div className="min-h-svh">{children}</div>;
}

/** `/orgs/{org_id}`: entering an organisation lands in its first section. */
export function OrgLanding({
  landing: byRole = false,
  costs = false,
  report = false,
}: {
  landing?: boolean;
  // The costs feature: Economics shows with costs too.
  costs?: boolean;
  // The month_report feature: Economics opens on Month report with costs.
  report?: boolean;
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
    ? landingIn(orgId, access.data, mine.data.platform, costs, report)
    : landing(sections(orgId, access.data, mine.data.platform))?.to;
  if (to === undefined) {
    return <p>There is nothing here you may see.</p>;
  }
  return <Navigate to={to} replace />;
}
