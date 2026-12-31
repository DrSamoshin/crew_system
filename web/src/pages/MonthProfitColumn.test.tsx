import {
  act,
  cleanup,
  fireEvent,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { STORAGE_KEY } from "../lib/language";
import {
  november,
  shop,
  showProfit,
  withoutPay,
  withTax,
} from "../test/monthProfit";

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

/** The rows of a table as their texts. */
const rows = (table: HTMLElement) =>
  within(table)
    .getAllByRole("row")
    .map((r) => Array.from(r.children).map((c) => c.textContent));

test("the organisation alone has the share of the revenue of each line, and a way back", async () => {
  const { router } = showProfit(november);
  fireEvent.click(await screen.findByRole("link", { name: "Organisation" }));
  await screen.findByRole("heading", { level: 1, name: "Organisation" });
  expect(router.state.location.search).toBe("?month=2026-11&of=org");
  const table = screen.getByRole("table");
  expect(rows(table)).toEqual([
    ["", "Sum", "Of the revenue"],
    ["Sales at full price", "25,620.40", "103.2%"],
    ["Discounts", "−560.00", "2.3%"],
    ["Refunds", "−240.00", "1.0%"],
    ["Revenue", "24,820.40", "100%"],
    ["Ingredients", "5,400.00", "21.8%"],
    ["Labour with taxes", "15,000.00", "60.4%"],
    ["Costs", "2,871.80", "11.6%"],
    ["Equipment", "410.00", "1.7%"],
    ["Profit before common costs", "1,138.60", "4.6%"],
    ["Common costs", "750.00", "3.0%"],
    ["Net profit", "388.60", "1.6%"],
  ]);
  // The month chosen here is the month of the table come back to.
  fireEvent.click(screen.getByRole("button", { name: "Previous month" }));
  await waitFor(() =>
    expect(router.state.location.search).toBe("?month=2026-10&of=org"),
  );
  const page = within(screen.getByRole("main"));
  fireEvent.click(page.getByRole("link", { name: "Economics" }));
  await waitFor(() =>
    expect(router.state.location.search).toBe("?month=2026-10"),
  );
  await screen.findByRole("columnheader", { name: "Kitchen" });
});

test("the card fee and the tax with its rate are lines of a column alone", async () => {
  showProfit(withTax, "&of=org");
  const texts = rows(await screen.findByRole("table"));
  expect(texts).toContainEqual(["Card fee", "248.20", "1.0%"]);
  expect(texts).toContainEqual(["Tax, 5% of the revenue", "1,241.02", "5.0%"]);
  expect(texts.at(-1)?.[0]).toBe("Net profit");
});

test("a point with internal income and no revenue has the shares of that, and says so", async () => {
  showProfit(november, "&of=pB");
  await screen.findByRole("heading", { level: 1, name: "Kitchen" });
  const texts = rows(screen.getByRole("table"));
  expect(texts[0]).toEqual(["", "Sum", "Of the internal income"]);
  expect(texts).toContainEqual(["Internal income", "3,620.00", "100%"]);
  expect(texts).toContainEqual(["Net profit", "−4,635.81", "−128.1%"]);
});

test("a dash stands for every share of a revenue below zero, at the top of the table too", async () => {
  const lines = {
    ...shop,
    full_price: "0.00",
    discounts: "0.00",
    refunds: "50.00",
    revenue: "-50.00",
    internal_income: "10.00",
    net: "-900.00",
  };
  const month = {
    ...november,
    organisation: { ...lines, expenses: "850.00" },
    points: [{ point_id: "pA", point_name: "Gedimino 12", lines }],
  };
  showProfit(month, "&of=pA");
  await screen.findByRole("heading", { level: 1, name: "Gedimino 12" });
  const [head, ...others] = rows(screen.getByRole("table"));
  expect(head?.[2]).toBe("Of the revenue");
  expect(others.map((r) => r[2])).toEqual(others.map(() => "—"));
  cleanup();

  showProfit(month);
  await screen.findByRole("table");
  expect(screen.queryByText(/of the revenue/)).toBeNull();
  // The figure at the top: its name, its amount and the dash.
  const net = screen
    .getAllByText("Net profit")
    .map((label) => label.parentElement?.textContent);
  expect(net).toContain("Net profit−900.00—");
});

test("without payroll.view the column ends at Equipment", async () => {
  showProfit(withoutPay, "&of=pA");
  await screen.findByRole("heading", { level: 1, name: "Gedimino 12" });
  expect(rows(screen.getByRole("table")).at(-1)?.[0]).toBe("Equipment");
});

test("a reader of points opens their point, and in place of the organisation the table", async () => {
  const ofPoints = {
    month: "2026-11",
    with_labour: true,
    points: [
      {
        point_id: "pA",
        point_name: "Gedimino 12",
        lines: { ...shop, labour: "8016.53", before_common: "7586.87" },
      },
    ],
    categories: [],
  };
  showProfit(ofPoints, "&of=pA");
  await screen.findByRole("heading", { level: 1, name: "Gedimino 12" });
  expect(rows(screen.getByRole("table")).at(-1)?.[0]).toBe(
    "Profit before common costs",
  );
  cleanup();

  const { router } = showProfit(ofPoints, "&of=org");
  await screen.findByRole("columnheader", { name: "Gedimino 12" });
  expect(router.state.location.search).toBe("?month=2026-11");
});

test("a point with nothing in the month says so", async () => {
  showProfit(november, "&of=pX");
  await screen.findByText("Nothing in November");
  screen.getByRole("heading", { level: 1, name: "Profit" });
});

test("back to the table of the current month is its bare address", async () => {
  const { router } = showProfit(november);
  await screen.findByRole("table");
  await act(() => router.navigate("/orgs/o1/costs/report"));
  fireEvent.click(await screen.findByRole("link", { name: "Organisation" }));
  await screen.findByRole("heading", { level: 1, name: "Organisation" });
  const page = within(screen.getByRole("main"));
  fireEvent.click(page.getByRole("link", { name: "Economics" }));
  await screen.findByRole("columnheader", { name: "Kitchen" });
  expect(router.state.location.search).toBe("");
});

test("the column is in Russian too", async () => {
  window.localStorage.setItem(STORAGE_KEY, "ru");
  showProfit(november, "&of=pB");
  await screen.findByRole("columnheader", { name: "От внутреннего дохода" });
});
