import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen } from "@testing-library/react";
import { expect, test, vi } from "vitest";

import { token } from "./session";
import { stubGet } from "../test/render";
import { MoneyScope, useMoney } from "./money";

vi.mock("./session", () => ({ token: vi.fn(), signOut: vi.fn() }));

function Amount({ value }: { value: string }) {
  const money = useMoney();
  return <span>{money(value)}</span>;
}

function show(on: boolean) {
  render(
    <QueryClientProvider client={new QueryClient()}>
      <MoneyScope on={on}>
        <Amount value="1260" />
      </MoneyScope>
    </QueryClientProvider>,
  );
}

test("with the currency feature an amount is formatted in the deployment's currency", async () => {
  vi.mocked(token).mockResolvedValue("t1");
  stubGet({
    "/v1/me/organisations": {
      platform: false,
      currency: "EUR",
      organisations: [],
    },
  });
  show(true);
  expect(await screen.findByText("€1,260.00")).toBeTruthy();
});

test("the code comes from the server, not the web", async () => {
  vi.mocked(token).mockResolvedValue("t1");
  stubGet({
    "/v1/me/organisations": {
      platform: false,
      currency: "PLN",
      organisations: [],
    },
  });
  show(true);
  expect(await screen.findByText("PLN 1,260.00")).toBeTruthy();
});

test("while the feature is off an amount stays as the API gives it", async () => {
  vi.mocked(token).mockResolvedValue("t1");
  const get = stubGet({
    "/v1/me/organisations": {
      platform: false,
      currency: "EUR",
      organisations: [],
    },
  });
  show(false);
  expect(await screen.findByText("1260")).toBeTruthy();
  expect(get).not.toHaveBeenCalled();
});
