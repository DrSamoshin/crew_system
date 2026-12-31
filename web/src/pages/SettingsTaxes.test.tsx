import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, expect, test, vi } from "vitest";

import { client } from "../lib/client";
import { token } from "../lib/session";
import { scrollsAlone } from "../test/block";
import { renderAt, stubGet } from "../test/render";
import { choices, choose, shown } from "../test/select";
import { costOf } from "./SettingsTaxes";

vi.mock("../lib/session", () => ({
  token: vi.fn(),
  signOut: vi.fn(),
  userId: vi.fn(),
}));

beforeEach(() => {
  vi.useFakeTimers({ toFake: ["Date"] });
  vi.setSystemTime(new Date("2026-11-15T12:00:00Z"));
});

afterEach(() => {
  vi.useRealTimers();
  vi.restoreAllMocks();
});

const coffee = {
  id: "o1",
  name: "Northside Coffee",
  active: true,
  employee: true,
  roles: ["Owner"],
};
// The list of docs/operations/staff/pay-taxes.md#the-list-of-rates.
const january = {
  id: "l2",
  month: "2026-01",
  rates: [
    { name: "Income tax", kind: "withheld", percent: "13.00" },
    { name: "Social fund", kind: "withheld", percent: "1.00" },
    { name: "Social fund", kind: "on_top", percent: "34.00" },
    { name: "Accident insurance", kind: "on_top", percent: "0.60" },
  ],
};
const march = {
  id: "l1",
  month: "2025-03",
  rates: [
    { name: "Income tax", kind: "withheld", percent: "14.00" },
    { name: "Social fund", kind: "on_top", percent: "34.00" },
  ],
};
const base = {
  name: "Northside Coffee",
  vacation_norm: { id: "n1", days_per_year: 28, starts_on: "2026-01-01" },
  vacation_norms: [{ id: "n1", days_per_year: 28, starts_on: "2026-01-01" }],
};

function stub(rights: string[], taxes: object) {
  vi.mocked(token).mockResolvedValue("t1");
  return stubGet({
    "/v1/me/organisations": { platform: false, organisations: [coffee] },
    "/v1/orgs/{org_id}/me/access": {
      employee_id: "e1",
      rights: rights.map((right) => ({ right, via_platform_role: false })),
      points: [],
    },
    "/v1/orgs/{org_id}/settings": { ...base, ...taxes },
  });
}

const edit = ["org.settings.view", "org.settings.edit"];
const withLists = { pay_tax_list: january, pay_tax_lists: [january, march] };

test("the example is calculated as the server does: 1000.00 costs 1565.12", () => {
  expect(costOf(100000, january.rates as never)).toBe(156512);
  // Withheld rates reaching 100 leave nothing to take home.
  expect(
    costOf(100000, [{ name: "A", kind: "withheld", percent: "100" }]),
  ).toBeNull();
  expect(
    costOf(100000, [{ name: "A", kind: "on_top", percent: "x" }]),
  ).toBeNull();
});

test("with pay_taxes off Settings has no taxes on pay", async () => {
  stub(edit, withLists);
  renderAt("/orgs/o1/settings");

  await screen.findByText("28 days a year");
  expect(screen.queryByText("Taxes on pay")).toBeNull();
});

test("the list in force, its example, its month and the history", async () => {
  stub(edit, withLists);
  renderAt("/orgs/o1/settings", { payTaxes: true });

  await screen.findByText("Taxes on pay");
  screen.getByText("Take-home 1000.00 costs 1565.12");
  screen.getByText(
    "In force since January 2026 · the same rates for every employee",
  );
  expect(screen.getAllByText("Withheld from pay")).toHaveLength(2);
  expect(screen.getAllByText("Paid on top")).toHaveLength(2);
  screen.getByText("Accident insurance");
  screen.getByText("0.6%");
  // The rates and the history each scroll in a block of their own.
  for (const text of [
    "Accident insurance",
    "January 2026 – now · 14% withheld, 34.6% on top",
  ]) {
    await scrollsAlone(screen.getByText(text).closest("ul") as HTMLElement);
  }
  // In the order entered.
  const names = [
    "Income tax",
    "Social fund",
    "Social fund",
    "Accident insurance",
  ];
  const shown = screen
    .getAllByText(/^(Income tax|Social fund|Accident insurance)$/)
    .map((e) => e.textContent);
  expect(shown).toEqual(names);
  screen.getByText("January 2026 – now · 14% withheld, 34.6% on top");
  screen.getByText("March 2025 – December 2025 · 14% withheld, 34% on top");
  expect(screen.getAllByRole("button", { name: "Delete" })).toHaveLength(2);
});

test("with no list pay is counted without taxes, and taxes can be added", async () => {
  stub(edit, { pay_tax_lists: [] });
  renderAt("/orgs/o1/settings", { payTaxes: true });

  await screen.findByText("Pay is counted without taxes.");
  fireEvent.click(screen.getByRole("button", { name: "Add taxes" }));
  const dialog = screen.getByRole("dialog", { name: "Change taxes on pay" });
  // One empty line to fill in, and the month is this one.
  expect(within(dialog).getAllByLabelText("Name")).toHaveLength(1);
  expect(
    (within(dialog).getByLabelText("From the first day of") as HTMLInputElement)
      .value,
  ).toBe("2026-11");
});

test("without settings.edit the list is read-only", async () => {
  stub(["org.settings.view"], withLists);
  renderAt("/orgs/o1/settings", { payTaxes: true });

  await screen.findByText("Take-home 1000.00 costs 1565.12");
  expect(
    screen.queryByRole("button", { name: "Change from a month" }),
  ).toBeNull();
  expect(screen.queryByRole("button", { name: "Delete" })).toBeNull();
});

test("Change from a month opens the whole list, recalculates the example and names the months", async () => {
  stub(edit, withLists);
  const put = vi.spyOn(client, "PUT").mockImplementation((async () => ({
    data: { ...january, id: "l3", month: "2026-10" },
    error: undefined,
    response: new Response(null, { status: 200 }),
  })) as never);
  renderAt("/orgs/o1/settings", { payTaxes: true });

  fireEvent.click(
    await screen.findByRole("button", { name: "Change from a month" }),
  );
  const dialog = screen.getByRole("dialog", { name: "Change taxes on pay" });
  expect(within(dialog).getAllByLabelText("Name")).toHaveLength(4);
  within(dialog).getByText("Take-home 1000.00 will cost 1565.12");
  // This month is recalculated by a list from it.
  within(dialog).getByText("Recalculates November 2026");

  fireEvent.change(within(dialog).getByLabelText("From the first day of"), {
    target: { value: "2026-10" },
  });
  within(dialog).getByText("Recalculates October and November 2026");
  // A past month is recalculated up to the month before the next list.
  fireEvent.change(within(dialog).getByLabelText("From the first day of"), {
    target: { value: "2025-06" },
  });
  within(dialog).getByText("Recalculates June – December 2025");
  fireEvent.change(within(dialog).getByLabelText("From the first day of"), {
    target: { value: "2026-10" },
  });

  // Removing a line and changing a rate recalculate the example.
  fireEvent.click(
    within(dialog).getAllByRole("button", {
      name: "Remove the tax",
    })[3] as HTMLElement,
  );
  expect(within(dialog).getAllByLabelText("Rate")).toHaveLength(3);
  expect(
    (within(dialog).getAllByLabelText("Rate")[0] as HTMLInputElement).value,
  ).toBe("13%");
  fireEvent.change(within(dialog).getAllByLabelText("Rate")[0] as HTMLElement, {
    target: { value: "13,5%" },
  });
  // 1000 × 34 / 85.5 = 397.66, 1000 × 13.5 / 85.5 = 157.89, 1000 × 1 / 85.5 = 11.70.
  within(dialog).getByText("Take-home 1000.00 will cost 1567.25");

  // Who pays is a short list, without search.
  const payer = within(dialog).getAllByLabelText("Who pays")[1] as HTMLElement;
  expect(choices(payer)).toEqual(["Withheld from pay", "Paid on top"]);
  await choose(payer, "Paid on top");
  expect(shown(payer)).toBe("Paid on top");
  await choose(payer, "Withheld from pay");

  fireEvent.click(within(dialog).getByRole("button", { name: "Save" }));
  await waitFor(() =>
    expect(put).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/pay-tax-lists/{month}",
      {
        params: { path: { org_id: "o1", month: "2026-10" } },
        body: {
          rates: [
            { name: "Income tax", kind: "withheld", percent: "13.5" },
            { name: "Social fund", kind: "withheld", percent: "1" },
            { name: "Social fund", kind: "on_top", percent: "34" },
          ],
        },
      },
    ),
  );
  await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
});

test("a future month recalculates nothing, and Save waits for at least one line", async () => {
  stub(edit, withLists);
  renderAt("/orgs/o1/settings", { payTaxes: true });

  fireEvent.click(
    await screen.findByRole("button", { name: "Change from a month" }),
  );
  const dialog = screen.getByRole("dialog", { name: "Change taxes on pay" });
  fireEvent.change(within(dialog).getByLabelText("From the first day of"), {
    target: { value: "2027-01" },
  });
  expect(within(dialog).queryByText(/Recalculates/)).toBeNull();
  for (const remove of within(dialog).getAllByRole("button", {
    name: "Remove the tax",
  })) {
    fireEvent.click(remove);
  }
  expect(
    (within(dialog).getByRole("button", { name: "Save" }) as HTMLButtonElement)
      .disabled,
  ).toBe(true);
});

test("a refusal shows the server's code in the chosen language", async () => {
  stub(edit, withLists);
  vi.spyOn(client, "PUT").mockImplementation((async () => ({
    data: undefined,
    error: { code: "pay_tax_withheld_total" },
    response: new Response(null, { status: 400 }),
  })) as never);
  renderAt("/orgs/o1/settings", { payTaxes: true });

  fireEvent.click(
    await screen.findByRole("button", { name: "Change from a month" }),
  );
  const dialog = screen.getByRole("dialog", { name: "Change taxes on pay" });
  fireEvent.click(within(dialog).getByRole("button", { name: "Save" }));
  await within(dialog).findByText(
    "The rates withheld from pay add up to 100% or more: nothing would be left to take home.",
  );
});

test("Delete removes a list after confirming", async () => {
  stub(edit, withLists);
  const del = vi.spyOn(client, "DELETE").mockImplementation((async () => ({
    data: undefined,
    error: undefined,
    response: new Response(null, { status: 204 }),
  })) as never);
  renderAt("/orgs/o1/settings", { payTaxes: true });

  fireEvent.click(
    (
      await screen.findAllByRole("button", { name: "Delete" })
    )[0] as HTMLElement,
  );
  const dialog = screen.getByRole("dialog", {
    name: "Delete the list from January 2026?",
  });
  fireEvent.click(within(dialog).getByRole("button", { name: "Delete" }));
  await waitFor(() =>
    expect(del).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/pay-tax-lists/{month}",
      {
        params: { path: { org_id: "o1", month: "2026-01" } },
      },
    ),
  );
});

test("a refused deletion shows the server's code", async () => {
  stub(edit, withLists);
  vi.spyOn(client, "DELETE").mockImplementation((async () => ({
    data: undefined,
    error: { code: "not_found" },
    response: new Response(null, { status: 404 }),
  })) as never);
  renderAt("/orgs/o1/settings", { payTaxes: true });

  fireEvent.click(
    (
      await screen.findAllByRole("button", { name: "Delete" })
    )[0] as HTMLElement,
  );
  const dialog = screen.getByRole("dialog", {
    name: "Delete the list from January 2026?",
  });
  fireEvent.click(within(dialog).getByRole("button", { name: "Delete" }));
  await within(dialog).findByText(
    "It was not found. It may have been removed.",
  );
});

test("with a later list planned, the list in force still runs until now", async () => {
  const later = {
    id: "l3",
    month: "2027-01",
    rates: [{ name: "Income tax", kind: "withheld", percent: "15.00" }],
  };
  stub(edit, { pay_tax_list: january, pay_tax_lists: [later, january, march] });
  renderAt("/orgs/o1/settings", { payTaxes: true });

  await screen.findByText("from January 2027 · 15% withheld, 0% on top");
  screen.getByText("January 2026 – now · 14% withheld, 34.6% on top");
});
