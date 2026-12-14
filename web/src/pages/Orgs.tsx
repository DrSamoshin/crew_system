import { useState } from "react";
import { Link } from "react-router";

import { SignedIn, TopBar } from "../components/Frame";
import { useMyOrganisations, useSession } from "../lib/queries";

/**
 * `/orgs`: choosing an organisation. An employee sees their organisations with their roles; an
 * administrator sees every organisation of the platform with a search, their own first. See
 * docs/web/sign-in.md#choosing-an-organisation.
 */
export function Orgs() {
  const [search, setSearch] = useState("");
  const session = useSession();
  const all = useMyOrganisations(session.data === true);
  const platform = all.data?.platform === true;
  // Only an administrator searches; the server puts their own organisations first.
  const found = useMyOrganisations(platform && search !== "", search);
  const list =
    ((platform ? found.data : undefined) ?? all.data)?.organisations ?? [];

  return (
    <SignedIn>
      <TopBar />
      <main className="mx-auto max-w-xl p-6">
        <h1 className="mb-4 text-xl font-semibold">Choose an organisation</h1>
        {platform && (
          <input
            aria-label="Search organisations"
            className="mb-4 w-full rounded border border-gray-300 px-3 py-2"
            placeholder="Search by name"
            type="search"
            value={search}
            onChange={(e) => setSearch(e.target.value)}
          />
        )}
        {all.isError && <p>Something went wrong.</p>}
        {all.isPending && <p className="text-sm text-gray-500">Loading…</p>}
        <ul className="flex flex-col gap-2">
          {list.map((o) => (
            <li key={o.id}>
              <Link
                className="block rounded-lg border border-gray-200 p-3"
                to={`/orgs/${o.id}`}
              >
                <span className="font-medium">{o.name}</span>
                {!o.active && (
                  <span className="ml-2 text-sm text-gray-500">
                    deactivated
                  </span>
                )}
                {o.roles.length > 0 && (
                  <span className="block text-sm text-gray-500">
                    {o.roles.join(", ")}
                  </span>
                )}
              </Link>
            </li>
          ))}
        </ul>
      </main>
    </SignedIn>
  );
}
