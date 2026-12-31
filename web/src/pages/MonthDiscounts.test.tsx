import {
  cleanup,
  fireEvent,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { november, showProfit } from "../test/monthProfit";

vi.mock("../lib/session", () => ({
  token: vi.fn(),
  signOut: vi.fn(),
  userId: vi.fn(),
}));

afterEach(() => {
  cleanup();
  window.localStorage.clear();
  vi.restoreAllMocks();
});

const PATH = "/v1/orgs/{org_id}/month-discounts";

const discounts = {
  month: "2026-11",
  full_price: "25620.40",
  discounts: [
    {
      name: "Staff",
      figures: { orders: 412, pieces: "655", amount: "480.00" },
    },
    { name: "Own cup", figures: { orders: 1, pieces: "1", amount: "80.00" } },
  ],
  total: { orders: 413, pieces: "656", amount: "560.00" },
  points: [
    {
      point_id: "pA",
      point_name: "Gedimino 12",
      full_price: "25620.40",
      amount: "560.00",
    },
  ],
};

const rows = (table: HTMLElement) =>
  within(table)
    .getAllByRole("row")
    .map((r) => Array.from(r.children).map((c) => c.textContent));

test("the figure of Discounts opens each by name, for the organisation by point too", async () => {
  const { router, get } = showProfit(november, "", { [PATH]: discounts });
  const table = await screen.findByRole("table");
  const line = within(table)
    .getByRole("rowheader", { name: "Discounts" })
    .closest("tr") as HTMLElement;
  fireEvent.click(within(line).getAllByRole("link")[0] as HTMLElement);
  const drawer = await screen.findByRole("dialog", { name: "Discounts" });
  within(drawer).getByText("Organisation · November 2026");
  const byName = (await within(drawer).findAllByRole("table"))[0];
  expect(rows(byName as HTMLElement)).toEqual([
    ["Discount", "Orders", "Pieces", "Sum", "Of the sales"],
    ["Staff", "412", "655", "480.00", "1.9%"],
    ["Own cup", "1", "1", "80.00", "0.3%"],
    ["Total", "413", "656", "560.00", "2.2%"],
  ]);
  expect(get).toHaveBeenCalledWith(PATH, {
    params: { path: { org_id: "o1" }, query: { month: "2026-11" } },
  });
  // On a phone each is a card.
  const card = within(drawer).getByRole("listitem", { name: "Own cup" });
  within(card).getByText("1 order · 1 piece");
  within(card).getByText("0.3% of the sales");

  // A point's sum opens that point's.
  const byPoint = within(drawer).getAllByRole("table", { name: "By point" })[0];
  expect(rows(byPoint as HTMLElement)).toEqual([
    ["Gedimino 12", "560.00", "2.2%"],
  ]);
  fireEvent.click(
    within(byPoint as HTMLElement).getByRole("link", { name: "560.00" }),
  );
  await within(drawer).findByText("Gedimino 12 · November 2026");
  await waitFor(() =>
    expect(get).toHaveBeenCalledWith(PATH, {
      params: {
        path: { org_id: "o1" },
        query: { month: "2026-11", point: "pA" },
      },
    }),
  );
  fireEvent.click(
    within(drawer).getAllByRole("button", { name: "Close" })[0] as HTMLElement,
  );
  await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  expect(router.state.location.search).toBe("?month=2026-11");
});

test("they open from the page of one column, and close back to it", async () => {
  const { router } = showProfit(november, "&of=pA", {
    [PATH]: { ...discounts, points: undefined },
  });
  fireEvent.click(await screen.findByRole("link", { name: "−560.00" }));
  const drawer = await screen.findByRole("dialog", { name: "Discounts" });
  within(drawer).getByText("Gedimino 12 · November 2026");
  await within(drawer).findByRole("rowheader", { name: "Staff" });
  expect(within(drawer).queryByText("By point")).toBeNull();
  // The arrow of a phone.
  fireEvent.click(within(drawer).getByRole("button", { name: "Back" }));
  await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  expect(router.state.location.search).toBe("?month=2026-11&of=pA");
});

test("discounts of what the reader does not see are not opened", async () => {
  const { get } = showProfit(
    { ...november, organisation: undefined },
    "&discounts=org",
  );
  await screen.findByRole("table");
  expect(screen.queryByRole("dialog")).toBeNull();
  expect(get).not.toHaveBeenCalledWith(PATH, expect.anything());
});

test("discounts that cannot be read say so", async () => {
  showProfit(november, "&discounts=org");
  await screen.findByText("The discounts could not be loaded");
});
