import { useMutation, useQuery } from "@tanstack/react-query";
import { Check } from "lucide-react";
import { Navigate, useLocation, useSearchParams } from "react-router";

import type { components } from "../api/schema";
import { Avatar, useSignOut } from "../components/DesignFrame";
import { Icon } from "../components/Icon";
import { Banner } from "../components/ui/Banner";
import { Button } from "../components/ui/Button";
import { ErrorPanel, SkeletonRows } from "../components/ui/States";
import { client } from "../lib/client";
import { CodedError, message, refused } from "../lib/errors";
import { fill, useT } from "../lib/language";
import { useSession } from "../lib/queries";
import { Centered, Mark, PlainTopBar } from "./Welcome";

// The consent page Claude opens at /oauth/authorize, built from the mock-ups (behind the claude
// flag). See docs/web/claude.md#consent and docs/operations/access/claude.md#connecting.

type Consent = components["schemas"]["ClaudeConsent"];
type Authorisation = components["schemas"]["ClaudeAuthorisation"];

/** Where the browser goes; a seam for the tests, which cannot leave the page. */
export const browser = {
  go: (address: string) => window.location.assign(address),
};

/** The request Claude opened the page with, from its query. */
function useAuthorisation(): Authorisation {
  const [params] = useSearchParams();
  const state = params.get("state");
  return {
    client_id: params.get("client_id") ?? "",
    redirect_uri: params.get("redirect_uri") ?? "",
    response_type: params.get("response_type") ?? "",
    code_challenge: params.get("code_challenge") ?? "",
    code_challenge_method: params.get("code_challenge_method") ?? "",
    ...(state === null ? {} : { state }),
  };
}

/** What the page shows: the application, where it returns, the user and what it will read. */
function useConsent(request: Authorisation, enabled: boolean) {
  return useQuery({
    queryKey: ["claude", "consent", request],
    enabled,
    queryFn: async (): Promise<Consent> => {
      const { data, error, response } = await client.GET("/v1/claude/consent", {
        params: {
          query: {
            client_id: request.client_id,
            redirect_uri: request.redirect_uri,
            response_type: request.response_type,
            code_challenge: request.code_challenge,
            code_challenge_method: request.code_challenge_method,
          },
        },
      });
      return data ?? refused(response, error);
    },
  });
}

/** Allow or Cancel: the server answers where the browser returns, and it goes there. */
function useAnswer(request: Authorisation) {
  return useMutation({
    mutationFn: async (allow: boolean) => {
      const { data, error, response } = allow
        ? await client.POST("/v1/claude/consent/allow", { body: request })
        : await client.POST("/v1/claude/consent/cancel", {
            body: {
              client_id: request.client_id,
              redirect_uri: request.redirect_uri,
              ...(request.state === undefined ? {} : { state: request.state }),
            },
          });
      return (data ?? refused(response, error)).redirect;
    },
    onSuccess: (redirect) => browser.go(redirect),
  });
}

/**
 * A request refused on the page — an unknown application or return address, or an invalid
 * request from a known one: the person reads what happened, and nothing goes back to the
 * application.
 */
function Refused({ error }: { error: CodedError }) {
  const t = useT();
  return (
    <Centered top={<PlainTopBar />}>
      <span
        aria-hidden="true"
        className="inline-flex h-14 w-14 items-center justify-center rounded-full bg-status-absence-bg text-h2 text-status-absence-text"
      >
        !
      </span>
      <div className="flex flex-col items-center gap-3 text-center">
        <h1 className="text-h1 text-text-primary">
          {t.claude.consent.refusedTitle}
        </h1>
        <p className="text-body text-text-secondary">{message(error)}</p>
      </div>
    </Centered>
  );
}

/** The consent itself: who asks, as whom, what it will read, and Allow and Cancel. */
function Ask({
  consent,
  request,
  page,
}: {
  consent: Consent;
  request: Authorisation;
  page: string;
}) {
  const t = useT();
  const c = t.claude.consent;
  const answer = useAnswer(request);
  // "Not you?" signs out and asks again: sign-in comes back to this page.
  const again = useSignOut(`/sign-in?return_to=${encodeURIComponent(page)}`);
  if (answer.error instanceof CodedError) {
    return <Refused error={answer.error} />;
  }
  const application = consent.application;
  const nothing = consent.organisations.length === 0;
  return (
    <Centered>
      <Mark large />
      <div className="flex flex-col items-center gap-2 text-center">
        <h1 className="text-h1 text-text-primary">
          {fill(c.title, { application })}
        </h1>
        <p className="text-body text-text-secondary">
          {fill(c.asks, { application, host: consent.return_host })}
        </p>
      </div>
      <div className="flex w-full items-center gap-3 rounded-small-card border border-border-default bg-bg-subtle px-3 py-3">
        <Avatar user={consent.user_name} />
        <span className="min-w-0 flex-1 truncate text-body-strong text-text-primary">
          {consent.user_name}
        </span>
        <button
          type="button"
          className="text-body text-accent-text"
          onClick={() => void again()}
        >
          {c.notYou}
        </button>
      </div>
      {nothing ? (
        <div className="w-full">
          <Banner tone="warning">
            {message(new CodedError("claude_nothing_to_allow", {}))}
          </Banner>
        </div>
      ) : (
        <>
          <section className="flex w-full flex-col gap-2">
            <h2 className="text-body text-text-primary">{c.willRead}</h2>
            <ul className="flex flex-col gap-1">
              {consent.organisations.map((o) => (
                <li key={o.id} className="text-body text-text-primary">
                  {o.name}
                </li>
              ))}
            </ul>
            <p className="text-small text-text-secondary">{c.everything}</p>
          </section>
          <div className="w-full">
            <Banner tone="success">
              <span className="flex items-center gap-2">
                <Icon icon={Check} />
                {c.cannotChange}
              </span>
            </Banner>
          </div>
        </>
      )}
      {answer.isError && (
        <div className="w-full">
          <ErrorPanel title={c.sendFailed} onRetry={() => answer.reset()} />
        </div>
      )}
      <div className="flex w-full flex-col gap-3">
        {!nothing && (
          <Button
            large
            variant="primary"
            className="w-full"
            disabled={answer.isPending || answer.isSuccess}
            onClick={() => answer.mutate(true)}
          >
            {c.allow}
          </Button>
        )}
        <Button
          large
          className="w-full"
          disabled={answer.isPending || answer.isSuccess}
          onClick={() => answer.mutate(false)}
        >
          {c.cancel}
        </Button>
      </div>
      <p className="text-caption text-text-muted">{c.disconnectLater}</p>
    </Centered>
  );
}

/**
 * `/oauth/authorize` from the mock-ups: a user not signed in signs in first and comes back here;
 * then the page names the application and where it returns, the user with "Not you?", the
 * organisations it will read and that it cannot change anything, with Allow and Cancel. With
 * claude in no organisation there is nothing to allow. See docs/web/claude.md#consent.
 */
export function ClaudeConsent() {
  const location = useLocation();
  // A sign-in that failed comes back here with ?error=<code>: the sign-in page shows it, and this
  // page is asked for again without it.
  // Only the error is taken out; the rest of the query stays as Claude wrote it.
  const failure = new URLSearchParams(location.search).get("error");
  const rest = location.search
    .replace(/^\?/, "")
    .split("&")
    .filter((p) => p !== "" && !p.startsWith("error="))
    .join("&");
  const page = `${location.pathname}?${rest}`;
  const request = useAuthorisation();
  const session = useSession();
  const consent = useConsent(request, session.data === true);
  const t = useT();

  if (session.data === false) {
    return (
      <Navigate
        to={`/sign-in?return_to=${encodeURIComponent(page)}${
          failure === null ? "" : `&error=${encodeURIComponent(failure)}`
        }`}
        replace
      />
    );
  }
  if (consent.error instanceof CodedError) {
    return <Refused error={consent.error} />;
  }
  if (session.isError || consent.isError) {
    return (
      <Centered>
        <div className="w-full">
          <ErrorPanel
            title={t.claude.consent.loadFailed}
            onRetry={() => {
              void session.refetch();
              void consent.refetch();
            }}
          />
        </div>
      </Centered>
    );
  }
  if (consent.data === undefined) {
    return (
      <Centered>
        <div className="w-full">
          <SkeletonRows rows={3} />
        </div>
      </Centered>
    );
  }
  return <Ask consent={consent.data} request={request} page={page} />;
}
