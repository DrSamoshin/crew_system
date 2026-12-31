import {
  cleanup,
  fireEvent,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { STORAGE_KEY } from "../lib/language";
import { november, showProfit, withoutPay, withVat } from "../test/monthProfit";

// VAT in Profit (the vat feature, #1321). See docs/web/economics.md#profit.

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

const rows = (table: HTMLElement) =>
  within(table)
    .getAllByRole("row")
    .map((r) => Array.from(r.children).map((c) => c.textContent));

test("VAT is a line between Common costs and Tax, which is of the revenue without VAT", async () => {
  showProfit(withVat);
  const texts = rows(await screen.findByRole("table"));
  const names = texts.map((r) => r[0]);
  expect(names.slice(names.indexOf("Common costs"))).toEqual([
    "Common costs",
    "VAT",
    "Tax, 5% of the revenue without VAT",
    "Net profit",
  ]);
  // A workshop's adds to its profit.
  expect(texts).toContainEqual(["VAT", "3,400.00", "3,700.00", "+362.00"]);
  screen.getByText("5% of the revenue without VAT");
  screen.getByText("Revenue with VAT");
});

test("the figure opens VAT of sales and VAT from suppliers", async () => {
  const { router } = showProfit(withVat);
  const table = await screen.findByRole("table");
  fireEvent.click(within(table).getByRole("link", { name: "+362.00" }));
  const drawer = await screen.findByRole("dialog", { name: "VAT" });
  expect(router.state.location.search).toBe("?month=2026-11&vat=pB");
  within(drawer).getByText(/Kitchen · /);
  const figures = Array.from(drawer.querySelectorAll("dl > div")).map((d) =>
    Array.from(d.children).map((c) => c.textContent),
  );
  expect(figures).toEqual([
    ["VAT of sales", "0.00"],
    ["VAT from suppliers", "−362.00"],
    ["VAT", "+362.00"],
  ]);
  fireEvent.keyDown(drawer, { key: "Escape" });
  await waitFor(() =>
    expect(router.state.location.search).toBe("?month=2026-11"),
  );
});

test("a column alone says its sums are with VAT, in Russian too", async () => {
  showProfit(withVat, "&of=pB");
  await screen.findByRole("heading", { level: 1, name: "Kitchen" });
  const texts = rows(await screen.findByRole("table"));
  expect(texts[0]).toEqual(["", "With VAT", "Of the internal income"]);
  expect(texts).toContainEqual(["VAT", "+362.00", "+10.0%"]);
  cleanup();

  window.localStorage.setItem(STORAGE_KEY, "ru");
  showProfit(withVat, "&of=org");
  await screen.findByRole("heading", { level: 1, name: "Организация" });
  const russian = rows(await screen.findByRole("table"));
  expect(russian[0]?.[1]).toBe("С НДС");
  expect(russian.map((r) => r[0])).toContain("НДС");
});

test("a reader without payroll.view has the sums with VAT and no line of it", async () => {
  showProfit({ ...withoutPay, with_vat: true }, "&of=org&vat=org");
  await screen.findByRole("heading", { level: 1, name: "Organisation" });
  const texts = rows(await screen.findByRole("table"));
  expect(texts[0]?.[1]).toBe("With VAT");
  expect(texts.at(-1)?.[0]).toBe("Equipment");
  expect(screen.queryByRole("dialog")).toBeNull();
});

test("a month without VAT says nothing of it", async () => {
  showProfit(november);
  await screen.findByRole("table");
  expect(screen.queryByText(/VAT/)).toBeNull();
});

test("with no VAT from suppliers the drawer says 0.00, with no minus", async () => {
  showProfit(
    {
      ...withVat,
      organisation: {
        ...withVat.organisation,
        vat: "4300.00",
        vat_from_suppliers: "0.00",
      },
    },
    "&vat=org",
  );
  const drawer = await screen.findByRole("dialog", { name: "VAT" });
  within(drawer).getByText("0.00");
});
