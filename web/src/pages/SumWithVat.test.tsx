import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, expect, test, vi } from "vitest";

import { client } from "../lib/client";
import { STORAGE_KEY } from "../lib/language";
import { token } from "../lib/session";
import { renderAt, stubGet } from "../test/render";
import { chooseWithSearch } from "../test/select";

// The field VAT beside a sum on Costs and Equipment (the vat feature, #1319).

vi.mock("../lib/session", () => ({
  token: vi.fn(),
  signOut: vi.fn(),
  userId: vi.fn(),
}));

beforeEach(() => {
  vi.useFakeTimers({ toFake: ["Date"] });
  vi.setSystemTime(new Date("2027-02-15T12:00:00Z"));
});

afterEach(() => {
  vi.useRealTimers();
  window.localStorage.clear();
  vi.restoreAllMocks();
});

const paid = [{ id: "v1", month: "2027-01", pays: true, rate: "21.00" }];

const lease = {
  id: "c1",
  name: "Lease",
  category_id: "k1",
  category_name: "Rent",
  kind: "recurring",
  period_months: 1,
  amount: "1210.00",
  starts_on: "2027-01-01",
};
const grinder = {
  id: "i1",
  name: "Grinder",
  bought_on: "2026-02-01",
  price: "2400.00",
  useful_life_months: 24,
  month_write_off: "100.00",
  left: "1400.00",
};

function show(
  path: string,
  {
    vat = paid as object[],
    on = true,
    cost = lease as object,
    item = grinder as object,
  } = {},
) {
  vi.mocked(token).mockResolvedValue("t1");
  const get = stubGet({
    "/v1/me/organisations": {
      platform: false,
      organisations: [
        { id: "o1", name: "Coffee", active: true, employee: true, roles: [] },
      ],
    },
    "/v1/orgs/{org_id}/me/access": {
      employee_id: "e1",
      rights: ["org.costs.view", "org.costs.edit"].map((right) => ({
        right,
        via_platform_role: false,
      })),
      points: [],
    },
    "/v1/orgs/{org_id}/cost-categories": [
      { id: "k1", name: "Rent", hidden: false, costs: 1 },
    ],
    "/v1/orgs/{org_id}/points": [],
    "/v1/orgs/{org_id}/cost-points": [],
    "/v1/orgs/{org_id}/costs": {
      month: "2027-02",
      costs: [{ cost, in_month: "1210.00" }],
      total: "1210.00",
    },
    "/v1/orgs/{org_id}/equipment": [grinder],
    "/v1/orgs/{org_id}/equipment/{equipment_id}": {
      item,
      written_off: "1000.00",
      until: "2028-01-31",
      costs: [],
      places: [{ starts_on: "2026-02-01" }],
    },
    "/v1/orgs/{org_id}/vat": vat,
  });
  renderAt(path, { costs: true, equipment: true, vat: on });
  return get;
}

function answer(method: "POST" | "PUT", data: (path: string) => object) {
  return vi.spyOn(client, method).mockImplementation((async (path: string) => ({
    data: data(path),
    error: undefined,
    response: new Response(null, { status: 200 }),
  })) as never);
}

const type = (dialog: HTMLElement, label: string, value: string) =>
  fireEvent.change(within(dialog).getByLabelText(label), {
    target: { value },
  });
const value = (dialog: HTMLElement, label: string) =>
  (within(dialog).getByLabelText(label) as HTMLInputElement).value;

async function addCost(): Promise<HTMLElement> {
  // The organisation's VAT is read before the dialog is opened.
  await screen.findAllByText("Total, with VAT");
  fireEvent.click(
    screen.getAllByRole("button", { name: "Add cost" })[0] as HTMLElement,
  );
  return screen.findByRole("dialog", { name: "Add a cost" });
}

test("Add cost has VAT only for a date when it is paid, with the rate offered and the VAT within the sum", async () => {
  show("/orgs/o1/costs?month=2027-02");
  const post = answer("POST", () => lease);
  const dialog = await addCost();
  type(dialog, "Name", "Contract");
  await chooseWithSearch(within(dialog).getByLabelText("Category"), "Rent");
  type(dialog, "Amount", "960");
  expect(within(dialog).queryByLabelText("VAT")).toBeNull();
  type(dialog, "Starts", "2026-12-31");
  expect(within(dialog).queryByLabelText("VAT")).toBeNull();
  type(dialog, "Starts", "2027-01-01");
  expect(value(dialog, "VAT")).toBe("21%");
  within(dialog).getByText(
    "As it is billed, for the whole period. VAT in it 166.61. 0% when the seller charged none",
  );
  const add = within(dialog).getByRole("button", { name: "Add cost" });
  type(dialog, "VAT", "120");
  within(dialog).getByText("0 to 100, up to 2 decimals");
  expect((add as HTMLButtonElement).disabled).toBe(true);
  type(dialog, "VAT", "9,5");
  fireEvent.click(add);
  await waitFor(() => expect(post).toHaveBeenCalled());
  expect(post.mock.calls[0]?.[1]).toMatchObject({
    body: { amount: "960.00", vat_rate: "9.5", starts_on: "2027-01-01" },
  });
});

test("the rate offered is sent while it is not typed over", async () => {
  show("/orgs/o1/costs?month=2027-02");
  const post = answer("POST", () => lease);
  const dialog = await addCost();
  fireEvent.click(within(dialog).getByRole("radio", { name: "One-off" }));
  type(dialog, "Name", "Paint");
  await chooseWithSearch(within(dialog).getByLabelText("Category"), "Rent");
  type(dialog, "Amount", "121");
  type(dialog, "Date", "2027-02-01");
  const add = within(dialog).getByRole("button", { name: "Add cost" });
  fireEvent.click(add);
  await waitFor(() => expect(post).toHaveBeenCalledTimes(1));
  expect(post.mock.calls[0]?.[1]).toMatchObject({
    body: { vat_rate: "21.00" },
  });
});

test("the field goes when the date is changed to one without VAT, and no rate is sent", async () => {
  show("/orgs/o1/costs?month=2027-02");
  const post = answer("POST", () => lease);
  const dialog = await addCost();
  type(dialog, "Name", "Contract");
  await chooseWithSearch(within(dialog).getByLabelText("Category"), "Rent");
  type(dialog, "Amount", "960");
  type(dialog, "Starts", "2027-01-01");
  type(dialog, "VAT", "9");
  type(dialog, "Starts", "2026-12-01");
  expect(within(dialog).queryByLabelText("VAT")).toBeNull();
  fireEvent.click(within(dialog).getByRole("button", { name: "Add cost" }));
  await waitFor(() => expect(post).toHaveBeenCalled());
  const sent = post.mock.calls[0]?.[1] as unknown as { body: object };
  expect(sent.body).not.toHaveProperty("vat_rate");
});

test("nothing of VAT is seen with the flag off", async () => {
  const get = show("/orgs/o1/costs?month=2027-02", { on: false });
  await screen.findByText("Total");
  expect(screen.queryByText(/VAT/)).toBeNull();
  expect(get.mock.calls.map((c) => c[0])).not.toContain(
    "/v1/orgs/{org_id}/vat",
  );
});

test("an organisation that does not pay VAT sees nothing of it", async () => {
  const get = show("/orgs/o1/costs?month=2027-02", { vat: [] });
  await waitFor(() =>
    expect(get.mock.calls.map((c) => c[0])).toContain("/v1/orgs/{org_id}/vat"),
  );
  await screen.findByText("Total");
  fireEvent.click(
    screen.getAllByRole("button", { name: "Add cost" })[0] as HTMLElement,
  );
  const dialog = await screen.findByRole("dialog", { name: "Add a cost" });
  type(dialog, "Starts", "2027-02-01");
  expect(screen.queryByText(/VAT/)).toBeNull();
});

async function openCost(action: string, title: string) {
  await screen.findAllByText("Total, with VAT");
  fireEvent.click(screen.getAllByText("Lease")[0] as HTMLElement);
  fireEvent.click(await screen.findByRole("button", { name: action }));
  return screen.findByRole("dialog", { name: title });
}

test("a change of a cost with a rate takes one", async () => {
  show("/orgs/o1/costs?month=2027-02", {
    cost: { ...lease, vat_rate: "9.00" },
  });
  const post = answer("POST", () => lease);
  const dialog = await openCost(
    "Change from a date",
    "Change Lease from a date",
  );
  expect(within(dialog).queryByLabelText("VAT")).toBeNull();
  type(dialog, "From", "2027-03-01");
  expect(value(dialog, "VAT")).toBe("9%");
  fireEvent.click(within(dialog).getByRole("button", { name: "Change" }));
  await waitFor(() => expect(post).toHaveBeenCalled());
  expect(post.mock.calls[0]?.[1]).toMatchObject({
    body: { from: "2027-03-01", amount: "1210.00", vat_rate: "9" },
  });
});

test("a recurring cost without a rate gets none when it is changed", async () => {
  show("/orgs/o1/costs?month=2027-02");
  const dialog = await openCost(
    "Change from a date",
    "Change Lease from a date",
  );
  type(dialog, "From", "2027-03-01");
  expect(within(dialog).queryByLabelText("VAT")).toBeNull();
});

test("Correct keeps the rate of a cost until it is typed over", async () => {
  show("/orgs/o1/costs?month=2027-02", {
    cost: { ...lease, vat_rate: "9.00" },
  });
  answer("POST", () => ({ months: [] }));
  const put = answer("PUT", () => lease);
  const dialog = await openCost("Correct", "Correct Lease");
  expect(value(dialog, "VAT")).toBe("9%");
  type(dialog, "VAT", "0");
  fireEvent.click(within(dialog).getByRole("button", { name: "Correct" }));
  await waitFor(() => expect(put).toHaveBeenCalled());
  expect(put.mock.calls[0]?.[1]).toMatchObject({ body: { vat_rate: "0" } });
});

test("Correct of a cost without a rate has no field VAT", async () => {
  show("/orgs/o1/costs?month=2027-02", {
    cost: { ...lease, starts_on: "2026-06-01" },
  });
  answer("POST", () => ({ months: [] }));
  const dialog = await openCost("Correct", "Correct Lease");
  expect(within(dialog).queryByLabelText("VAT")).toBeNull();
  // Nor when a recurring one is moved into VAT.
  type(dialog, "Starts", "2027-01-01");
  expect(within(dialog).queryByLabelText("VAT")).toBeNull();
});

test("Edit of an item sold corrects the rate of its sale price", async () => {
  show("/orgs/o1/equipment/i1", {
    item: {
      ...grinder,
      out_of_use_on: "2027-02-10",
      sale_price: "500.00",
      sale_vat_rate: "21.00",
    },
  });
  answer("POST", () => ({ months: [] }));
  const put = answer("PUT", () => grinder);
  await screen.findAllByText("Write-off, with VAT");
  fireEvent.click(
    screen.getAllByRole("button", { name: "Edit" })[0] as HTMLElement,
  );
  const dialog = screen.getByRole("dialog", { name: "Edit Grinder" });
  expect(value(dialog, "VAT")).toBe("21%");
  type(dialog, "VAT", "9");
  fireEvent.click(within(dialog).getByRole("button", { name: "Save" }));
  await waitFor(() => expect(put).toHaveBeenCalled());
  expect(put.mock.calls[0]?.[1]).toMatchObject({
    body: { sale_price: "500.00", sale_vat_rate: "9" },
  });
});

test("with the flag off the dialogs of Equipment have no VAT", async () => {
  show("/orgs/o1/equipment", { on: false });
  await screen.findAllByText("Total");
  fireEvent.click(
    screen.getAllByRole("button", { name: "Add equipment" })[0] as HTMLElement,
  );
  const dialog = await screen.findByRole("dialog", { name: "Add equipment" });
  type(dialog, "Date bought", "2027-01-15");
  expect(screen.queryByText(/VAT/)).toBeNull();
});

test("Add equipment has VAT by the date bought", async () => {
  show("/orgs/o1/equipment");
  const post = answer("POST", () => grinder);
  await screen.findAllByText("Total, with VAT");
  fireEvent.click(
    screen.getAllByRole("button", { name: "Add equipment" })[0] as HTMLElement,
  );
  const dialog = await screen.findByRole("dialog", { name: "Add equipment" });
  type(dialog, "Name", "Mixer");
  type(dialog, "Price", "1210");
  type(dialog, "Useful life, months", "60");
  type(dialog, "Date bought", "2026-12-15");
  expect(within(dialog).queryByLabelText("VAT")).toBeNull();
  type(dialog, "Date bought", "2027-01-15");
  within(dialog).getByText("VAT in it 210.00. 0% when the seller charged none");
  fireEvent.click(
    within(dialog).getByRole("button", { name: "Add equipment" }),
  );
  await waitFor(() => expect(post).toHaveBeenCalled());
  expect(post.mock.calls[0]?.[1]).toMatchObject({
    body: { price: "1210.00", vat_rate: "21.00", bought_on: "2027-01-15" },
  });
});

test("Take out of use has VAT beside the sale price and names what goes into the VAT of the month", async () => {
  show("/orgs/o1/equipment/i1");
  const post = answer("POST", (path) =>
    path.endsWith("/out-of-use-preview")
      ? { month: "2027-02", write_off: "900.00" }
      : grinder,
  );
  await screen.findAllByText("Write-off, with VAT");
  fireEvent.click(
    await screen.findByRole("button", { name: "Take out of use…" }),
  );
  const dialog = screen.getByRole("dialog", { name: "Take out of use" });
  type(dialog, "Out of use on", "2027-02-10");
  expect(within(dialog).queryByLabelText("VAT")).toBeNull();
  fireEvent.click(within(dialog).getByRole("radio", { name: "Sold" }));
  type(dialog, "Sold for", "500");
  await within(dialog).findByText(
    "86.78 of VAT in the price goes into the VAT of February",
  );
  // The whole price is taken off the rest.
  within(dialog).getByText("1400.00 left of the price − 500.00 from the sale");
  fireEvent.click(
    within(dialog).getByRole("button", { name: "Take out of use" }),
  );
  const path = "/v1/orgs/{org_id}/equipment/{equipment_id}/out-of-use";
  await waitFor(() =>
    expect(post.mock.calls.map((c) => c[0] as string)).toContain(path),
  );
  expect(
    post.mock.calls.find((c) => (c[0] as string) === path)?.[1],
  ).toMatchObject({ body: { sale_price: "500.00", sale_vat_rate: "21.00" } });
});

test("Edit gives an item bought before VAT a rate only when its date is moved into VAT", async () => {
  show("/orgs/o1/equipment/i1");
  answer("POST", () => ({ months: [] }));
  const put = answer("PUT", () => grinder);
  await screen.findAllByText("Write-off, with VAT");
  fireEvent.click(
    screen.getAllByRole("button", { name: "Edit" })[0] as HTMLElement,
  );
  const dialog = screen.getByRole("dialog", { name: "Edit Grinder" });
  expect(within(dialog).queryByLabelText("VAT")).toBeNull();
  type(dialog, "Date bought", "2027-01-10");
  expect(value(dialog, "VAT")).toBe("21%");
  fireEvent.click(within(dialog).getByRole("button", { name: "Save" }));
  await waitFor(() => expect(put).toHaveBeenCalled());
  expect(put.mock.calls[0]?.[1]).toMatchObject({
    body: { bought_on: "2027-01-10", vat_rate: "21.00" },
  });
});

test("the total with VAT is in Russian too", async () => {
  window.localStorage.setItem(STORAGE_KEY, "ru");
  show("/orgs/o1/costs?month=2027-02");
  await screen.findByText("Итого, с НДС");
});
