import { useSearchParams } from "react-router";

import { useSignInProviders } from "../lib/queries";

// The pages a sign-in may come back to; the server checks the same list.
export function returnTo(page: string | null): string {
  return page !== null && /^\/(invite|register)\/[A-Za-z0-9]{1,32}$/.test(page)
    ? page
    : "/";
}

const buttons = {
  google: {
    label: "Sign in with Google",
    className:
      "rounded-lg border border-gray-300 px-4 py-3 text-center font-medium",
  },
  apple: {
    label: "Sign in with Apple",
    className:
      "rounded-lg bg-black px-4 py-3 text-center font-medium text-white",
  },
};

/** A button for each provider that is on, coming back to `page` after signing in. */
export function SignInButtons({ page }: { page: string }) {
  const providers = useSignInProviders();
  const back = encodeURIComponent(returnTo(page));
  if (providers.isError) {
    return <p>Something went wrong.</p>;
  }
  if (providers.data === undefined) {
    return <p className="text-sm text-gray-500">Loading…</p>;
  }
  return (
    <>
      {providers.data.map((provider) => (
        <a
          key={provider}
          className={buttons[provider].className}
          href={`/v1/auth/${provider}?return_to=${back}`}
        >
          {buttons[provider].label}
        </a>
      ))}
    </>
  );
}

/** `/sign-in`: a button for each provider that is on; there is no other way in. */
export function SignIn() {
  const [params] = useSearchParams();
  return (
    <main className="mx-auto flex min-h-svh max-w-sm flex-col justify-center gap-4 p-6">
      <h1 className="text-2xl font-semibold">Crew System</h1>
      <SignInButtons page={params.get("return_to") ?? "/"} />
    </main>
  );
}
