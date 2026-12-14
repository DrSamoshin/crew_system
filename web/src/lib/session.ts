import type { Middleware } from "openapi-fetch";

import { client } from "./client";

// The access token lives only in the page's memory and is lost with the tab. It is renewed
// through the refresh cookie, which script on the page cannot read: the refresh endpoint is the
// only place an access token is issued. See docs/operations/access/authentication.md#a-person.
let accessToken: string | null = null;
let expiresAt = 0;
let pending: Promise<boolean> | null = null;

// Renew a token this long before it runs out, so a request never carries an expired one.
const MARGIN_MS = 60_000;

/** Asks the refresh endpoint for an access token; false when the session has ended. */
export function refresh(): Promise<boolean> {
  pending ??= (async () => {
    try {
      const { data, error } = await client.POST("/v1/auth/refresh");
      if (error !== undefined || data === undefined) {
        accessToken = null;
        return false;
      }
      accessToken = data.access_token;
      expiresAt = Date.now() + data.expires_in * 1000;
      return true;
    } catch {
      accessToken = null;
      return false;
    } finally {
      pending = null;
    }
  })();
  return pending;
}

/** A valid access token, renewed through the cookie when needed; null when signed out. */
export async function token(): Promise<string | null> {
  if (accessToken !== null && Date.now() < expiresAt - MARGIN_MS) {
    return accessToken;
  }
  return (await refresh()) ? accessToken : null;
}

/**
 * The signed-in user's id, from the access token's subject; null when signed out. Only for
 * hiding what the user cannot do: the server reads the token itself.
 */
export async function userId(): Promise<string | null> {
  const t = await token();
  const payload = t?.split(".")[1];
  if (payload === undefined) {
    return null;
  }
  try {
    const b64 = payload.replace(/-/g, "+").replace(/_/g, "/");
    const json = atob(b64.padEnd(Math.ceil(b64.length / 4) * 4, "="));
    const sub: unknown = (JSON.parse(json) as { sub?: unknown }).sub;
    return typeof sub === "string" ? sub : null;
  } catch {
    return null;
  }
}

/** Ends the session: the server revokes it and clears the cookie; the token is forgotten. */
export async function signOut(): Promise<void> {
  accessToken = null;
  expiresAt = 0;
  await client.DELETE("/v1/auth/refresh");
}

// Every request but the refresh endpoint's own carries the access token.
export const withToken: Middleware = {
  async onRequest({ request, schemaPath }) {
    if (schemaPath === "/v1/auth/refresh") {
      return undefined;
    }
    const t = await token();
    if (t !== null) {
      request.headers.set("Authorization", `Bearer ${t}`);
    }
    return request;
  },
};

/** Adds the access token to every request; called only while sign-in is on. */
export function installSession(): void {
  client.use(withToken);
}
