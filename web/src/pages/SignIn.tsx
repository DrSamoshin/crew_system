import { useSearchParams } from "react-router";

// The pages a sign-in may come back to; the server checks the same list.
function returnTo(page: string | null): string {
  return page !== null && /^\/(invite|register)\/[A-Za-z0-9]{1,32}$/.test(page)
    ? page
    : "/";
}

/** The Google and Apple buttons, coming back to `page` after signing in. */
export function SignInButtons({ page }: { page: string }) {
  const back = encodeURIComponent(returnTo(page));
  return (
    <>
      <a
        className="rounded-lg border border-gray-300 px-4 py-3 text-center font-medium"
        href={`/v1/auth/google?return_to=${back}`}
      >
        Sign in with Google
      </a>
      <a
        className="rounded-lg bg-black px-4 py-3 text-center font-medium text-white"
        href={`/v1/auth/apple?return_to=${back}`}
      >
        Sign in with Apple
      </a>
    </>
  );
}

/** `/sign-in`: two buttons, Google and Apple; there is no other way in. */
export function SignIn() {
  const [params] = useSearchParams();
  return (
    <main className="mx-auto flex min-h-svh max-w-sm flex-col justify-center gap-4 p-6">
      <h1 className="text-2xl font-semibold">Crew System</h1>
      <SignInButtons page={params.get("return_to") ?? "/"} />
    </main>
  );
}
