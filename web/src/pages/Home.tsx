import { Navigate } from "react-router";

import { SignedIn } from "../components/Frame";
import { ErrorPanel, SkeletonRows } from "../components/ui/States";
import { ORGS } from "../lib/feature";
import { useT } from "../lib/language";
import { useMyOrganisations, useSession } from "../lib/queries";
import { Centered, DesignNoAccess, PlainTopBar } from "./Welcome";

/**
 * Where a sign-in lands. Without a session it sends the person to sign in; a user with no
 * organisation and no platform role is told to ask their manager for an invitation. With the orgs
 * feature an employee of one organisation enters it, and an employee of several or an
 * administrator chooses one. See docs/web/sign-in.md#sign-in.
 */
export function Home({
  orgs = ORGS,
  landing = false,
  meEmail = false,
}: {
  orgs?: boolean;
  landing?: boolean;
  // The me_email feature: the no-access page names the account by its email.
  meEmail?: boolean;
}) {
  const session = useSession();
  const mine = useMyOrganisations(session.data === true);
  const t = useT();

  if (orgs && mine.data !== undefined) {
    // The landing feature: a platform administrator lands in Platform administration, whether or
    // not they are an employee somewhere.
    if (landing && mine.data.platform) {
      return <Navigate to="/platform" replace />;
    }
    if (mine.data.platform || mine.data.organisations.length > 1) {
      return <Navigate to="/orgs" replace />;
    }
    const [only] = mine.data.organisations;
    if (only !== undefined) {
      return <Navigate to={`/orgs/${only.id}`} replace />;
    }
  }
  // The user's menu, with sign-out, is there whatever the organisations request answers.
  const none =
    mine.data !== undefined &&
    !mine.data.platform &&
    mine.data.organisations.length === 0;
  if (none) {
    return (
      <SignedIn>
        <DesignNoAccess meEmail={meEmail} />
      </SignedIn>
    );
  }
  return (
    <SignedIn>
      <Centered top={<PlainTopBar />}>
        {mine.isError ? (
          <ErrorPanel
            title={t.noAccess.loadFailed}
            onRetry={() => void mine.refetch()}
          />
        ) : (
          <div className="w-full">
            <SkeletonRows rows={2} />
          </div>
        )}
      </Centered>
    </SignedIn>
  );
}
