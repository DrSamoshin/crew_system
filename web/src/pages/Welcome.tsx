import { ChevronRight, CircleAlert, Search } from "lucide-react";
import { type ReactNode } from "react";
import { Link, useSearchParams } from "react-router";

import { useSignOut } from "../components/DesignFrame";
import { SignedIn } from "../components/Frame";
import { Icon } from "../components/Icon";
import { Banner } from "../components/ui/Banner";
import { Button } from "../components/ui/Button";
import { EmptyState } from "../components/ui/EmptyState";
import { ErrorPanel, SkeletonRows } from "../components/ui/States";
import { consentShown, LEGAL, type LegalDocument } from "../lib/legal";
import { LanguageLinks } from "../components/LanguageSwitch";
import { useLanguage, useT } from "../lib/language";
import { useListPlace, useListView } from "../lib/listView";
import { Markdown } from "../lib/markdown";
import {
  useMe,
  useMyOrganisations,
  useSession,
  useSignInProviders,
} from "../lib/queries";
import { returnTo, useSignInFailure } from "./SignIn";

// The screens before entering an organisation, built from the mock-ups (the design flag): sign-in,
// the Terms of Service and Privacy Policy pages, choosing an organisation and the no-access page.
// See docs/web/sign-in.md and docs/web/design.md.

/** Crew's mark: the letter on the accent square. */
export function Mark({ large = false }: { large?: boolean }) {
  return (
    <span
      aria-hidden="true"
      className={`inline-flex shrink-0 items-center justify-center bg-accent-default text-bg-canvas ${
        large
          ? "h-12 w-12 rounded-large-card text-[22px]"
          : "h-6 w-6 rounded-control text-small"
      }`}
    >
      C
    </span>
  );
}

/**
 * The top bar of a page outside an organisation: the mark, and Sign out for a signed-in user.
 */
export function PlainTopBar({ signedIn = true }: { signedIn?: boolean }) {
  const leave = useSignOut();
  const t = useT();
  return (
    <header className="flex h-top-bar shrink-0 items-center justify-between gap-4 border-b border-border-default bg-bg-canvas px-5">
      <Mark />
      {signedIn && (
        <button
          type="button"
          className="text-small text-text-secondary"
          onClick={() => void leave()}
        >
          {t.common.signOut}
        </button>
      )}
    </header>
  );
}

/** Google's "G", as Google's sign-in branding guidelines give it. */
function GoogleMark() {
  return (
    <svg aria-hidden="true" viewBox="0 0 48 48" width="16" height="16">
      <path
        fill="#EA4335"
        d="M24 9.5c3.54 0 6.71 1.22 9.21 3.6l6.85-6.85C35.9 2.38 30.47 0 24 0 14.62 0 6.51 5.38 2.56 13.22l7.98 6.19C12.43 13.72 17.74 9.5 24 9.5z"
      />
      <path
        fill="#4285F4"
        d="M46.98 24.55c0-1.57-.15-3.09-.38-4.55H24v9.02h12.94c-.58 2.96-2.26 5.48-4.78 7.18l7.73 6c4.51-4.18 7.09-10.36 7.09-17.65z"
      />
      <path
        fill="#FBBC05"
        d="M10.53 28.59c-.48-1.45-.76-2.99-.76-4.59s.27-3.14.76-4.59l-7.98-6.19C.92 16.46 0 20.12 0 24c0 3.88.92 7.54 2.56 10.78l7.97-6.19z"
      />
      <path
        fill="#34A853"
        d="M24 48c6.48 0 11.93-2.13 15.89-5.81l-7.73-6c-2.15 1.45-4.92 2.3-8.16 2.3-6.26 0-11.57-4.22-13.47-9.91l-7.98 6.19C6.51 42.62 14.62 48 24 48z"
      />
    </svg>
  );
}

const providerButtons = {
  google: {
    label: "google" as const,
    mark: <GoogleMark />,
    className: "border-border-control bg-bg-canvas text-text-primary",
  },
  apple: {
    label: "apple" as const,
    // Apple's own mark comes with its official asset; see the task's pull request.
    mark: null,
    className: "border-platform-brand bg-platform-brand text-bg-canvas",
  },
};

/** A button for each provider that is on, coming back to `page` after signing in. */
function ProviderButtons({ page }: { page: string }) {
  const providers = useSignInProviders();
  const t = useT();
  const back = encodeURIComponent(returnTo(page));
  if (providers.isError) {
    return (
      <ErrorPanel
        title={t.signIn.providersFailed}
        onRetry={() => void providers.refetch()}
      />
    );
  }
  if (providers.data === undefined) {
    return <SkeletonRows rows={2} />;
  }
  return (
    <div className="flex flex-col gap-3">
      {providers.data.map((provider) => (
        <a
          key={provider}
          className={`inline-flex h-12 items-center justify-center gap-3 rounded-control border text-body ${providerButtons[provider].className}`}
          href={`/v1/auth/${provider}?return_to=${back}`}
        >
          {providerButtons[provider].mark}
          {t.signIn[providerButtons[provider].label]}
        </a>
      ))}
    </div>
  );
}

/** A page before entering an organisation: a card on a desktop, the plain page on a phone. */
export function Centered({
  top,
  children,
  below,
}: {
  top?: ReactNode;
  children: ReactNode;
  below?: ReactNode;
}) {
  const languages = useLanguage().on;
  return (
    <div className="flex min-h-svh flex-col bg-bg-canvas md:bg-bg-subtle">
      {top}
      <main className="flex flex-1 flex-col items-center justify-center px-5 py-10">
        <div className="flex w-full max-w-[390px] flex-col items-center gap-6 md:rounded-large-card md:border md:border-border-default md:bg-bg-canvas md:p-6 md:py-10">
          {children}
        </div>
      </main>
      {(below !== undefined || languages) && (
        <footer className="flex flex-col items-center gap-2 px-5 pb-6 text-caption text-text-muted">
          {below}
          <LanguageLinks />
        </footer>
      )}
    </div>
  );
}

/**
 * `/sign-in`: a button for each provider that is on, and no other way in. The consent line shows
 * only once both documents are written. See docs/web/sign-in.md#sign-in.
 */
export function DesignSignIn() {
  const [params] = useSearchParams();
  const t = useT();
  return (
    <Centered below={<p>{t.signIn.invited}</p>}>
      <Mark large />
      <div className="flex flex-col items-center gap-2 text-center">
        <h1 className="text-h1 text-text-primary">{t.signIn.title}</h1>
        <p className="text-body text-text-secondary">{t.signIn.subtitle}</p>
      </div>
      <SignInChoices page={params.get("return_to") ?? "/"} />
    </Centered>
  );
}

/**
 * The sign-in buttons coming back to `page`, the no-password line, and the consent line once both
 * documents are written: the same on sign-in and on an invitation.
 */
export function SignInChoices({ page }: { page: string }) {
  const failure = useSignInFailure();
  const t = useT();
  return (
    <div className="mt-4 flex w-full flex-col gap-6">
      {failure !== undefined && (
        <Banner tone="error">
          <div className="flex gap-3">
            <Icon icon={CircleAlert} className="mt-0.5 shrink-0" />
            <div className="flex flex-col gap-0.5">
              {failure.title !== undefined && (
                <p className="text-body-strong text-text-primary">
                  {failure.title}
                </p>
              )}
              <p className="text-text-secondary">{failure.body}</p>
            </div>
          </div>
        </Banner>
      )}
      <ProviderButtons page={page} />
      <p className="text-center text-caption text-text-muted">
        {t.signIn.noPassword}
      </p>
      {consentShown() && (
        <p className="text-center text-caption text-text-muted">
          {t.signIn.consent}
          {t.signIn.consentBreak === "afterIntro" ? <br /> : " "}
          <Link to="/terms" className="text-accent-text">
            {t.signIn.consentTerms}
          </Link>
          {t.signIn.consentBreak === "afterTerms" ? <br /> : " "}
          {t.signIn.consentAnd}{" "}
          <Link to="/privacy" className="text-accent-text">
            {t.signIn.consentPrivacy}
          </Link>
        </p>
      )}
    </div>
  );
}

/** `/terms` and `/privacy`: public, the document's Markdown as plain reading text. */
export function LegalPage({ document }: { document: LegalDocument }) {
  const { text } = LEGAL[document];
  const t = useT();
  // The page's frame is translated; the document is one English text in both languages.
  const title = t.legal[document];
  return (
    <div className="min-h-svh bg-bg-canvas">
      <main className="mx-auto flex min-h-svh max-w-[720px] flex-col gap-8 px-5 py-12">
        <div className="flex items-center gap-3">
          <Mark />
          <span className="text-body-strong text-text-primary">Crew</span>
        </div>
        <h1 className="text-h1 text-text-primary">{title}</h1>
        <div className="flex-1">
          <Markdown text={text} />
        </div>
        <div className="flex flex-wrap items-center justify-between gap-4">
          <Link to="/sign-in" className="text-small text-accent-text">
            {t.legal.back}
          </Link>
          <LanguageLinks />
        </div>
      </main>
    </div>
  );
}

/**
 * The page for a user with access to no organisation: ask the manager for an invitation. With the
 * me_email feature it names the account, "Signed in as <email>" from /v1/me, without the provider;
 * with no email the line is not shown. See docs/web/sign-in.md#sign-in.
 */
export function DesignNoAccess({ meEmail = false }: { meEmail?: boolean }) {
  const leave = useSignOut();
  const email = useMe(meEmail).data?.email;
  const t = useT();
  return (
    <Centered top={<PlainTopBar />}>
      <span
        aria-hidden="true"
        className="inline-flex h-14 w-14 items-center justify-center rounded-full bg-bg-muted text-h2 text-text-muted"
      >
        ?
      </span>
      <div className="flex flex-col items-center gap-3 text-center">
        <h1 className="text-h1 text-text-primary">{t.noAccess.title}</h1>
        <p className="text-body text-text-secondary">{t.noAccess.text}</p>
      </div>
      {meEmail && email && (
        <div className="flex w-full flex-col gap-0.5 rounded-small-card border border-border-default bg-bg-subtle px-4 py-2.5">
          <span className="text-caption text-text-muted">
            {t.noAccess.signedInAs}
          </span>
          <span className="text-body break-all text-text-primary">{email}</span>
        </div>
      )}
      <Button large className="w-full" onClick={() => void leave()}>
        {t.noAccess.anotherAccount}
      </Button>
    </Centered>
  );
}

type Organisation = {
  id: string;
  name: string;
  roles: string[];
  active: boolean;
  // Whether the user is an employee here; an administrator enters the others as the platform.
  employee: boolean;
};

/** An organisation to enter: its initial, its name, and the user's roles there. */
function OrganisationRow({
  org,
  platform,
}: {
  org: Organisation;
  platform: boolean;
}) {
  const yours = org.employee;
  const t = useT();
  return (
    <li>
      <Link
        to={`/orgs/${org.id}`}
        className={`flex items-center gap-4 rounded-card border border-border-default bg-bg-canvas px-4 py-3 ${
          org.active ? "" : "text-text-muted"
        }`}
      >
        <span
          aria-hidden="true"
          className={`inline-flex h-10 w-10 shrink-0 items-center justify-center rounded-card text-h3 ${
            yours
              ? "bg-accent-subtle text-accent-text"
              : `bg-bg-muted ${org.active ? "text-text-secondary" : "text-text-muted"}`
          }`}
        >
          {Array.from(org.name.trim())[0]?.toUpperCase() ?? ""}
        </span>
        <span className="flex min-w-0 flex-1 flex-col">
          <span
            className={`truncate text-body ${org.active ? "text-text-primary" : "text-text-muted"}`}
          >
            {org.name}
          </span>
          <span className="truncate text-small text-text-muted">
            {yours ? org.roles.join(", ") : platform ? t.orgs.asPlatform : ""}
          </span>
        </span>
        <span className="text-text-muted">
          <Icon icon={ChevronRight} />
        </span>
      </Link>
    </li>
  );
}

/**
 * `/orgs`: an employee sees their organisations with their roles; an administrator sees every
 * organisation of the platform with a search, theirs first. See
 * docs/web/sign-in.md#choosing-an-organisation.
 */
export function DesignOrgs() {
  const [{ search }, set] = useListView({ search: "" });
  const session = useSession();
  const all = useMyOrganisations(session.data === true);
  const platform = all.data?.platform === true;
  // Only an administrator searches; the server puts their own organisations first.
  const found = useMyOrganisations(platform && search !== "", search);
  useListPlace(
    (platform && search !== "" ? found.data : all.data) !== undefined,
  );
  const list =
    ((platform ? found.data : undefined) ?? all.data)?.organisations ?? [];
  const yours = list.filter((o) => o.employee);
  const others = list.filter((o) => !o.employee);
  const t = useT();

  return (
    <SignedIn>
      <div className="flex min-h-svh flex-col bg-bg-canvas md:bg-bg-subtle">
        <PlainTopBar />
        <main className="mx-auto flex w-full max-w-[616px] flex-col gap-6 px-5 py-10 md:pt-16">
          <div className="flex flex-col gap-2">
            <h1 className="text-h1 text-text-primary">{t.orgs.title}</h1>
            <p className="text-body text-text-secondary">
              {platform ? t.orgs.platform : t.orgs.switchLater}
            </p>
          </div>
          {platform && (
            <label className="relative block">
              <span className="pointer-events-none absolute top-1/2 left-3 -translate-y-1/2 text-text-muted">
                <Icon icon={Search} />
              </span>
              <input
                aria-label={t.orgs.search}
                className="h-11 w-full rounded-control border border-border-control bg-bg-canvas pr-3 pl-10 text-body text-text-primary placeholder:text-text-muted focus:border-accent-default focus:ring-2 focus:ring-accent-border focus:outline-none"
                placeholder={t.orgs.searchPlaceholder}
                type="search"
                value={search}
                onChange={(e) => set({ search: e.target.value })}
              />
            </label>
          )}
          {all.isError && (
            <ErrorPanel
              title={t.orgs.loadFailed}
              onRetry={() => void all.refetch()}
            />
          )}
          {all.isPending && <SkeletonRows rows={3} />}
          {platform &&
            search !== "" &&
            found.data?.organisations.length === 0 && (
              <EmptyState title={t.orgs.noneFound} help={t.orgs.tryAnother} />
            )}
          {platform ? (
            <>
              {yours.length > 0 && (
                <Group label={t.orgs.yours} list={yours} platform />
              )}
              {others.length > 0 && (
                <Group label={t.orgs.others} list={others} platform />
              )}
            </>
          ) : (
            list.length > 0 && (
              <ul className="flex flex-col gap-3">
                {list.map((o) => (
                  <OrganisationRow key={o.id} org={o} platform={false} />
                ))}
              </ul>
            )
          )}
        </main>
      </div>
    </SignedIn>
  );
}

/** A labelled group of an administrator's list: theirs, then the other organisations. */
function Group({
  label,
  list,
  platform,
}: {
  label: string;
  list: Organisation[];
  platform: boolean;
}) {
  return (
    <section className="flex flex-col gap-3">
      <h2 className="text-micro text-text-muted uppercase">{label}</h2>
      <ul className="flex flex-col gap-3">
        {list.map((o) => (
          <OrganisationRow key={o.id} org={o} platform={platform} />
        ))}
      </ul>
    </section>
  );
}
