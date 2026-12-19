import { useState } from "react";
import { Link, Navigate, useParams } from "react-router";

import { useSignOut } from "../components/DesignFrame";
import { Button } from "../components/ui/Button";
import { Input } from "../components/ui/Input";
import { ErrorPanel, SkeletonRows } from "../components/ui/States";
import { useSession } from "../lib/queries";
import { type Refusal, useAcceptOnce, useInvitation } from "./Invite";
import {
  type Status,
  useCreateOrganisation,
  useRegistration,
} from "./Register";
import { Centered, Mark, PlainTopBar, SignInChoices } from "./Welcome";

// An employee's invitation and registering an organisation, built from the mock-ups (the design
// flag). See docs/web/sign-in.md#an-employees-invitation and #registering-an-organisation.

type Failure = { title: string; body: string };

// An invitation's failures, the texts of the "invitation errors texts" mock-up. The organisation's
// name is not known once an invitation is not valid, so no text names it.
const INVITATION_FAILURES: Record<Refusal | "missing", Failure> = {
  missing: {
    title: "This link doesn’t work",
    body: "Check that you opened the whole link, or ask your manager for a new one.",
  },
  expired: {
    title: "This invitation has expired",
    body: "Invitations work for 7 days. Ask your manager to send you a new one.",
  },
  used: {
    title: "This invitation has been used",
    body: "Someone has already accepted it. If it was you, just sign in.",
  },
  revoked: {
    title: "This invitation was withdrawn",
    body: "Your manager cancelled it. Ask them to send you a new one.",
  },
  deactivated: {
    title: "This organisation is not available",
    body: "It can’t be joined at the moment. Ask your manager.",
  },
  linked: {
    title: "Already linked to an account",
    body: "This employee already has an account. If it’s yours, just sign in.",
  },
  other_employee: {
    title: "This account is already in the organisation",
    body: "You signed in with an account that belongs to another employee here. Sign in with another account or ask your manager.",
  },
};

// A registration invitation's failures, the texts of the "registration errors texts" mock-up: it
// comes from the platform, so the texts send the person to the Crew team, not a manager.
const REGISTRATION_FAILURES: Record<
  Exclude<Status, "valid"> | "missing",
  Failure
> = {
  missing: {
    title: "This link doesn’t work",
    body: "Check that you opened the whole link, or ask the Crew team for a new one.",
  },
  expired: {
    title: "This invitation has expired",
    body: "Invitations to create an organisation work for 14 days. Ask the Crew team for a new one.",
  },
  used: {
    title: "This invitation has been used",
    body: "An organisation has already been created with it. If it was you, just sign in.",
  },
  revoked: {
    title: "This invitation was withdrawn",
    body: "Ask the Crew team to send you a new one.",
  },
};

/** The one template of every failure: an icon, the title, the body and one button. */
function FailurePage({
  failure,
  signedIn,
  action,
}: {
  failure: Failure;
  signedIn: boolean;
  // The button; Go to sign-in unless given.
  action?: { label: string; onClick: () => void };
}) {
  return (
    <Centered top={<PlainTopBar signedIn={signedIn} />}>
      <span
        aria-hidden="true"
        className="inline-flex h-14 w-14 items-center justify-center rounded-full bg-status-absence-bg text-h2 text-status-absence-text"
      >
        !
      </span>
      <div className="flex flex-col items-center gap-3 text-center">
        <h1 className="text-h1 text-text-primary">{failure.title}</h1>
        <p className="text-body text-text-secondary">{failure.body}</p>
      </div>
      {action === undefined ? (
        <Link
          to="/sign-in"
          className="inline-flex h-11 w-full items-center justify-center rounded-control border border-border-control bg-bg-canvas text-body-strong text-text-primary"
        >
          Go to sign-in
        </Link>
      ) : (
        <Button large className="w-full" onClick={action.onClick}>
          {action.label}
        </Button>
      )}
    </Centered>
  );
}

/** What could not be loaded, with Try again, on the page's card. */
function LoadFailed({ onRetry }: { onRetry: () => void }) {
  return (
    <Centered>
      <div className="w-full">
        <ErrorPanel
          title="The invitation could not be loaded"
          onRetry={onRetry}
        />
      </div>
    </Centered>
  );
}

/** The invitation while it loads: skeleton rows in the card, never a spinner over the page. */
function Loading() {
  return (
    <Centered>
      <div className="w-full">
        <SkeletonRows rows={2} />
      </div>
    </Centered>
  );
}

/** Before signing in: where the invitation leads, and the sign-in buttons coming back here. */
function Invitation({
  title,
  text,
  page,
}: {
  title: string;
  text: string;
  page: string;
}) {
  return (
    <Centered>
      <Mark large />
      <div className="flex flex-col items-center gap-2 text-center">
        <h1 className="text-h1 text-text-primary">{title}</h1>
        <p className="text-body text-text-secondary">{text}</p>
      </div>
      <SignInChoices page={page} />
    </Centered>
  );
}

/** After signing in the user is linked at once, then lands as after an ordinary sign-in. */
function Linking({
  code,
  organisation,
}: {
  code: string;
  // The organisation's name; the line naming it is left out when it is empty.
  organisation: string;
}) {
  const accept = useAcceptOnce(code);
  // Signing out comes back to the invitation, to sign in with another account.
  const again = useSignOut(`/invite/${code}`);
  if (accept.data?.kind === "linked") {
    return <Navigate to="/" replace />;
  }
  if (accept.data?.kind === "refused") {
    const status = accept.data.status;
    return (
      <FailurePage
        failure={INVITATION_FAILURES[status]}
        signedIn
        action={
          status === "other_employee"
            ? {
                label: "Sign in with another account",
                onClick: () => void again(),
              }
            : undefined
        }
      />
    );
  }
  if (accept.isError) {
    return (
      <Centered>
        <div className="w-full">
          <ErrorPanel
            title="Your account could not be linked"
            onRetry={() => accept.mutate()}
          />
        </div>
      </Centered>
    );
  }
  return (
    <Centered>
      <div
        role="status"
        className="flex flex-col items-center gap-3 text-center"
      >
        <span
          aria-hidden="true"
          className="h-8 w-8 animate-spin rounded-full border-3 border-bg-muted border-t-accent-default"
        />
        <p className="text-h3 text-text-primary">Linking your account…</p>
        {organisation !== "" && (
          <p className="text-small text-text-muted">
            {organisation} will open in a moment
          </p>
        )}
      </div>
    </Centered>
  );
}

/**
 * `/invite/{code}` from the mock-ups: before signing in it says where it leads, with the sign-in
 * buttons; after, the user is linked and lands in the organisation. Each failure has its own text.
 * See docs/web/sign-in.md#an-employees-invitation.
 */
export function DesignInvite() {
  const { code = "" } = useParams();
  const session = useSession();
  const invitation = useInvitation(code);

  if (invitation.isError || session.isError) {
    return (
      <LoadFailed
        onRetry={() => {
          void invitation.refetch();
          void session.refetch();
        }}
      />
    );
  }
  if (invitation.data === undefined || session.data === undefined) {
    return <Loading />;
  }
  if (invitation.data === null) {
    return (
      <FailurePage
        failure={INVITATION_FAILURES.missing}
        signedIn={session.data}
      />
    );
  }
  // A valid invitation answers both names.
  const { status, organisation = "", employee = "" } = invitation.data;
  if (status !== "valid") {
    return (
      <FailurePage
        failure={INVITATION_FAILURES[status]}
        signedIn={session.data}
      />
    );
  }
  if (!session.data) {
    return (
      <Invitation
        title={`Join ${organisation}`}
        text={`${organisation} invites you as ${employee}. Sign in to accept — your account will be linked to this employee.`}
        page={`/invite/${code}`}
      />
    );
  }
  return <Linking code={code} organisation={organisation} />;
}

/** After signing in: one field, the organisation's name, and Create organisation. */
function NameOrganisation({ code }: { code: string }) {
  const [name, setName] = useState("");
  const create = useCreateOrganisation(code);

  const result = create.data;
  if (result?.kind === "created") {
    // The owner lands in the Points section, as an owner always does.
    return <Navigate to={`/orgs/${result.id}/points`} replace />;
  }
  if (result?.kind === "failed") {
    return (
      <FailurePage failure={REGISTRATION_FAILURES[result.status]} signedIn />
    );
  }
  return (
    <Centered top={<PlainTopBar />}>
      <form
        className="flex w-full flex-col gap-6"
        onSubmit={(e) => {
          e.preventDefault();
          create.mutate(name);
        }}
      >
        <div className="flex flex-col gap-2">
          <h1 className="text-h1 text-text-primary">Name your organisation</h1>
          <p className="text-body text-text-secondary">
            You will be its owner. Next you add your points, then roles and
            employees.
          </p>
        </div>
        <Input
          label="Organisation name"
          maxLength={100}
          required
          value={name}
          onChange={(e) => setName(e.target.value)}
          hint="Up to 100 characters. Employees see this name."
          error={
            result?.kind === "name"
              ? "Enter a name of up to 100 characters."
              : undefined
          }
        />
        {create.isError && (
          <ErrorPanel
            title="The organisation could not be created"
            onRetry={() => create.mutate(name)}
          />
        )}
        <Button
          large
          variant="primary"
          type="submit"
          disabled={create.isPending || name.trim() === ""}
        >
          Create organisation
        </Button>
      </form>
    </Centered>
  );
}

/**
 * `/register/{code}` from the mock-ups: before signing in an invitation to create an organisation,
 * with the sign-in buttons; after, one field and Create organisation. Each failure has its own
 * text. See docs/web/sign-in.md#registering-an-organisation.
 */
export function DesignRegister() {
  const { code = "" } = useParams();
  const session = useSession();
  const invitation = useRegistration(code);

  if (invitation.isError || session.isError) {
    return (
      <LoadFailed
        onRetry={() => {
          void invitation.refetch();
          void session.refetch();
        }}
      />
    );
  }
  if (invitation.data === undefined || session.data === undefined) {
    return <Loading />;
  }
  if (invitation.data === null) {
    return (
      <FailurePage
        failure={REGISTRATION_FAILURES.missing}
        signedIn={session.data}
      />
    );
  }
  if (invitation.data !== "valid") {
    return (
      <FailurePage
        failure={REGISTRATION_FAILURES[invitation.data]}
        signedIn={session.data}
      />
    );
  }
  if (!session.data) {
    return (
      <Invitation
        title="Create your organisation"
        text="You are invited to run your coffee business in Crew. Sign in to start — you will be its owner."
        page={`/register/${code}`}
      />
    );
  }
  return <NameOrganisation code={code} />;
}
