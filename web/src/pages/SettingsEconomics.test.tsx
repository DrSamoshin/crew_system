import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, expect, test, vi } from "vitest";

import { client } from "../lib/client";
import { STORAGE_KEY } from "../lib/language";
import { token } from "../lib/session";
import { renderAt, stubGet } from "../test/render";

vi.mock("../lib/session", () => ({
  token: vi.fn(),
  signOut: vi.fn(),
  userId: vi.fn(),
}));

beforeEach(() => {
  vi.useFakeTimers({ toFake: ["Date"] });
  vi.setSystemTime(new Date("2026-12-15T12:00:00Z"));
});

afterEach(() => {
  vi.useRealTimers();
  window.localStorage.clear();
  vi.restoreAllMocks();
});

const january = { id: "t2", month: "2026-01", base: "revenue", rate: "5.00" };
const march = { id: "t1", month: "2025-03", base: "profit", rate: "20.00" };
const november = { id: "f1", month: "2026-11", rate: "1.50" };
const both = {
  tax: january,
  taxes: [january, march],
  card_fee: november,
  card_fees: [november],
};
const edit = ["org.settings.view", "org.settings.edit"];

function show(rights: string[], economics: object, monthEconomics = true) {
  vi.mocked(token).mockResolvedValue("t1");
  stubGet({
    "/v1/me/organisations": {
      platform: false,
      organisations: [
        {
          id: "o1",
          name: "Northside Coffee",
          active: true,
          employee: true,
          roles: ["Owner"],
        },
      ],
    },
    "/v1/orgs/{org_id}/me/access": {
      employee_id: "e1",
      rights: rights.map((right) => ({ right, via_platform_role: false })),
      points: [],
    },
    "/v1/orgs/{org_id}/settings": {
      name: "Northside Coffee",
      vacation_norms: [],
      ...economics,
    },
  });
  renderAt("/orgs/o1/settings", { monthEconomics });
}

/** The section under a title. */
async function section(title: string): Promise<HTMLElement> {
  const heading = await screen.findByRole("heading", { name: title });
  return heading.closest("section") as HTMLElement;
}

async function open(title: string, dialog: string): Promise<HTMLElement> {
  fireEvent.click(
    within(await section(title)).getByRole("button", {
      name: "Change from a month",
    }),
  );
  return screen.getByRole("dialog", { name: dialog });
}

function answer(method: "PUT" | "DELETE", status: number, body: object) {
  return vi.spyOn(client, method).mockImplementation((async () => ({
    ...body,
    response: new Response(null, { status }),
  })) as never);
}

test("with month_economics off Settings has neither", async () => {
  show(edit, both, false);
  await screen.findByRole("heading", { name: "Vacation norm" });
  expect(screen.queryByRole("heading", { name: "Tax" })).toBeNull();
  expect(screen.queryByRole("heading", { name: "Card fee" })).toBeNull();
});

test("what is in force, since when, and the history", async () => {
  show(edit, both);
  const tax = within(await section("Tax"));
  tax.getByText("5% of the revenue");
  tax.getByText("In force since January 2026");
  tax.getByText("January 2026 – now · 5% of the revenue");
  tax.getByText("March 2025 – December 2025 · 20% of the profit");
  expect(tax.getAllByRole("button", { name: "Delete" })).toHaveLength(2);
  const fee = within(await section("Card fee"));
  fee.getByText("1.5% of what guests pay by card");
  fee.getByText("In force since November 2026");
  fee.getByText("November 2026 – now · 1.5%");
});

test("with no tax, or 0%, profit is counted without a tax", async () => {
  show(edit, { taxes: [], card_fees: [] });
  within(await section("Tax")).getByText("Profit is counted without a tax.");
  within(await section("Card fee")).getByText(
    "Profit is counted without a card fee.",
  );
  expect(screen.queryByText("History")).toBeNull();
});

test("0% stops the tax from its month, and one to come is only in the history", async () => {
  const stopped = { ...january, rate: "0.00" };
  const later = { id: "t3", month: "2027-02", base: "profit", rate: "7.25" };
  show(edit, { tax: stopped, taxes: [later, stopped, march], card_fees: [] });
  const tax = within(await section("Tax"));
  tax.getByText("Profit is counted without a tax.");
  tax.getByText("In force since January 2026");
  tax.getByText("January 2026 – now · 0% of the revenue");
  tax.getByText("from February 2027 · 7.25% of the profit");
});

test("without settings.edit both are read-only", async () => {
  show(["org.settings.view"], both);
  const tax = within(await section("Tax"));
  tax.getByText("5% of the revenue");
  expect(tax.queryByRole("button")).toBeNull();
  expect(within(await section("Card fee")).queryByRole("button")).toBeNull();
});

test("Change the tax names the months it recalculates and what the months before keep", async () => {
  show(edit, both);
  const put = answer("PUT", 200, { data: january });
  const dialog = await open("Tax", "Change the tax");
  const month = within(dialog).getByLabelText("From");
  const from = (value: string) =>
    fireEvent.change(month, { target: { value } });
  within(dialog).getByText("Recalculates December 2026");
  from("2026-11");
  within(dialog).getByText("Recalculates November and December 2026");
  within(dialog).getByText("The months before keep 5% of the revenue");
  from("2025-06");
  within(dialog).getByText("Recalculates June – December 2025");
  within(dialog).getByText("The months before keep 20% of the profit");
  from("2025-01");
  within(dialog).getByText("The months before are counted without a tax");
  // A month to come recalculates nothing, and an empty one says nothing.
  from("2027-01");
  expect(within(dialog).queryByText(/Recalculates/)).toBeNull();
  from("");
  expect(within(dialog).queryByText(/The months before/)).toBeNull();

  from("2026-11");
  fireEvent.click(within(dialog).getByRole("radio", { name: "Of the profit" }));
  fireEvent.change(within(dialog).getByLabelText("Rate, %"), {
    target: { value: "7,25" },
  });
  fireEvent.click(within(dialog).getByRole("button", { name: "Save" }));
  await waitFor(() =>
    expect(put).toHaveBeenCalledWith("/v1/orgs/{org_id}/taxes/{month}", {
      params: { path: { org_id: "o1", month: "2026-11" } },
      body: { base: "profit", rate: "7.25" },
    }),
  );
  await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
});

test("Change the card fee says that it is no longer entered by hand", async () => {
  show(edit, both);
  const put = answer("PUT", 200, { data: november });
  const dialog = await open("Card fee", "Change the card fee");
  within(dialog).getByText(
    "From this month the fee is counted by itself: do not enter it among the costs by hand.",
  );
  within(dialog).getByText("The months before keep 1.5%");
  expect(within(dialog).queryByRole("radio")).toBeNull();
  // 0 stops the fee, so it may be entered by hand again.
  fireEvent.change(within(dialog).getByLabelText("Rate, %"), {
    target: { value: "0" },
  });
  expect(within(dialog).queryByText(/by hand/)).toBeNull();
  fireEvent.change(within(dialog).getByLabelText("Rate, %"), {
    target: { value: "2" },
  });
  fireEvent.click(within(dialog).getByRole("button", { name: "Save" }));
  await waitFor(() =>
    expect(put).toHaveBeenCalledWith("/v1/orgs/{org_id}/card-fees/{month}", {
      params: { path: { org_id: "o1", month: "2026-12" } },
      body: { rate: "2" },
    }),
  );
});

test("a refusal shows the server's code", async () => {
  show(edit, both);
  answer("PUT", 400, { error: { code: "tax_rate" } });
  const dialog = await open("Tax", "Change the tax");
  fireEvent.click(within(dialog).getByRole("button", { name: "Save" }));
  await within(dialog).findByText(
    "A rate is from 0% to 100%, with up to 2 decimals.",
  );
});

test("Delete names the months it recalculates and removes the one from its month", async () => {
  show(edit, both);
  const del = answer("DELETE", 204, {});
  fireEvent.click(
    within(await section("Tax")).getAllByRole("button", {
      name: "Delete",
    })[1] as HTMLElement,
  );
  const dialog = screen.getByRole("dialog", {
    name: "Delete the tax from March 2025?",
  });
  within(dialog).getByText("Recalculates March – December 2025");
  fireEvent.click(within(dialog).getByRole("button", { name: "Delete" }));
  await waitFor(() =>
    expect(del).toHaveBeenCalledWith("/v1/orgs/{org_id}/taxes/{month}", {
      params: { path: { org_id: "o1", month: "2025-03" } },
    }),
  );
  await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
});

test("both sections are in Russian too", async () => {
  window.localStorage.setItem(STORAGE_KEY, "ru");
  show(edit, both);
  within(await section("Налог")).getByText("5% с выручки");
  within(await section("Комиссия за карты")).getByText(
    "1,5% с оплаты гостей картой",
  );
});
