import { useSearchParams } from "react-router";

import { sentence } from "../lib/errors";
import { useLanguage, useT } from "../lib/language";

// The longest consent page a sign-in comes back to, with its query.
const CONSENT_MAX = 2048;

// The pages a sign-in may come back to; the server checks the same list. The consent page Claude
// opens comes back with its query (docs/web/claude.md#consent); the server takes it only while the
// claude feature is on.
export function returnTo(page: string | null): string {
  if (page === null) {
    return "/";
  }
  if (/^\/(invite|register)\/[A-Za-z0-9]{1,32}$/.test(page)) {
    return page;
  }
  return page.length <= CONSENT_MAX &&
    /^\/oauth\/authorize\?[\x21-\x7e]+$/.test(page) &&
    !/[#\\]/.test(page)
    ? page
    : "/";
}

/**
 * A sign-in that failed: the server comes back to the page with `?error=<code>`, and the page
 * writes the code's sentence in the current language. Undefined without a failure or while the
 * languages feature is off. See docs/web/sign-in.md#sign-in.
 */
export function useSignInFailure():
  { title?: string; body: string } | undefined {
  const [params] = useSearchParams();
  const { on, language } = useLanguage();
  const t = useT();
  const code = params.get("error");
  if (!on || code === null) {
    return undefined;
  }
  if (code === "sign_in_expired") {
    return {
      title: t.signInFailed.expiredTitle,
      body: t.signInFailed.expiredBody,
    };
  }
  return { body: sentence(language, code) };
}
