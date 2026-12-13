import { useQuery } from "@tanstack/react-query";

import { client } from "./lib/client";

export function App() {
  const version = useQuery({
    queryKey: ["version"],
    queryFn: async () => {
      const { data, error } = await client.GET("/v1/version");
      if (error !== undefined) {
        throw new Error("version request failed");
      }
      return data;
    },
  });

  return (
    <main className="mx-auto max-w-xl p-8">
      <h1 className="text-2xl font-semibold">Crew System</h1>
      <p className="mt-2 text-sm text-gray-500">
        Version: {version.data?.sha ?? (version.isError ? "unavailable" : "…")}
      </p>
    </main>
  );
}
