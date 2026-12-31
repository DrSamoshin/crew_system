import {
  cleanup,
  fireEvent,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { client } from "../lib/client";
import { token } from "../lib/session";
import { renderAt, stubGet } from "../test/render";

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

const coffee = {
  id: "o1",
  name: "Coffee",
  active: true,
  employee: true,
  roles: ["Owner"],
};

const grinder = {
  id: "i1",
  name: "Grinder",
  point_id: "pA",
  point_name: "Gedimino 12",
  bought_on: "2026-02-01",
  price: "2400.00",
  useful_life_months: 24,
  month_write_off: "100.00",
  left: "1400.00",
};

const card = {
  item: grinder,
  written_off: "1000.00",
  until: "2028-01-31",
  costs: [
    {
      id: "c1",
      name: "New burrs",
      category_id: "k1",
      category_name: "Repairs",
      point_id: "pA",
      point_name: "Gedimino 12",
      equipment_id: "i1",
      equipment_name: "Grinder",
      kind: "one_off",
      amount: "180.00",
      starts_on: "2026-11-18",
    },
    {
      id: "c2",
      name: "Service contract",
      category_id: "k1",
      category_name: "Repairs",
      point_id: "pA",
      point_name: "Gedimino 12",
      equipment_id: "i1",
      equipment_name: "Grinder",
      kind: "recurring",
      period_months: 1,
      amount: "20.00",
      starts_on: "2026-06-01",
    },
  ],
  places: [
    { point_id: "pA", point_name: "Gedimino 12", starts_on: "2026-06-01" },
    {
      point_id: "pB",
      point_name: "Pilies 4",
      starts_on: "2026-02-01",
      ends_on: "2026-05-31",
    },
  ],
};

function stub(
  answers: Record<string, unknown> = {},
  rights = ["org.costs.view", "org.costs.edit"],
) {
  vi.mocked(token).mockResolvedValue("t1");
  return stubGet({
    "/v1/me/organisations": { platform: false, organisations: [coffee] },
    "/v1/orgs/{org_id}/me/access": {
      employee_id: "e1",
      rights: rights.map((right) => ({
        right,
        via_platform_role: false,
      })),
      points: [],
    },
    "/v1/orgs/{org_id}/equipment/{equipment_id}": card,
    "/v1/orgs/{org_id}/equipment": [grinder],
    "/v1/orgs/{org_id}/cost-points": [
      { id: "pA", name: "Gedimino 12" },
      { id: "pB", name: "Pilies 4" },
    ],
    "/v1/orgs/{org_id}/cost-categories": [
      { id: "k1", name: "Repairs", hidden: false, costs: 2 },
    ],
    ...answers,
  });
}

function answerPost(body: unknown) {
  return vi.spyOn(client, "POST").mockImplementation((async () => ({
    data: body,
    error: undefined,
    response: new Response(null, { status: 200 }),
  })) as never);
}

test("the card: the write-off, the maintenance and where it stands and stood", async () => {
  stub();
  renderAt("/orgs/o1/equipment/i1", { costs: true, equipment: true });

  await screen.findByRole("heading", { name: "Grinder" });
  await screen.findByText("In use");
  screen.getByText("Gedimino 12 · bought 1 Feb 2026");
  screen.getByText("Written off, 10 months");
  screen.getAllByText("1000.00");
  screen.getAllByText("1400.00");
  screen.getAllByText("31 Jan 2028");
  screen.getByText("New burrs");
  screen.getByText("Service contract");
  // A recurring cost names the item, so no total of what was spent.
  expect(screen.queryByText("Spent on maintenance so far")).toBeNull();
  screen.getByText("Since 1 Jun 2026");
  screen.getByText("Gedimino 12 since 1 Jun 2026");
  screen.getByText("1 Feb 2026 – 31 May 2026 · Pilies 4");
  // Costs name it: it is taken out of use, not deleted.
  expect(screen.queryByRole("button", { name: "Delete" })).toBeNull();
});

test("Move sends the new place from a date", async () => {
  stub();
  const post = answerPost(grinder);
  renderAt("/orgs/o1/equipment/i1", { costs: true, equipment: true });

  const [move] = await screen.findAllByRole("button", { name: "Move" });
  fireEvent.click(move as HTMLElement);
  const dialog = screen.getByRole("dialog", { name: "Move Grinder" });
  expect(
    within(within(dialog).getByLabelText("To"))
      .getAllByRole("option")
      .map((o) => o.textContent),
  ).toEqual(["Choose a point", "Pilies 4", "Shared"]);
  fireEvent.change(within(dialog).getByLabelText("From"), {
    target: { value: "2026-12-01" },
  });
  fireEvent.click(within(dialog).getByRole("button", { name: "Move" }));
  await waitFor(() => expect(post).toHaveBeenCalled());
  expect(post.mock.calls[0]?.[0]).toBe(
    "/v1/orgs/{org_id}/equipment/{equipment_id}/move",
  );
  expect(post.mock.calls[0]?.[1]).toMatchObject({
    body: { from: "2026-12-01", point_id: "pB" },
  });
});

test("Move offers no point with a closing date and names the date when the server refuses one", async () => {
  stub({
    "/v1/orgs/{org_id}/cost-points": [
      { id: "pA", name: "Gedimino 12" },
      { id: "pB", name: "Pilies 4" },
      { id: "pC", name: "Užupio 3", closes_on: "2026-12-01" },
      { id: "pD", name: "Vokiečių 7", closes_on: "2027-02-01" },
    ],
  });
  vi.spyOn(client, "POST").mockImplementation((async () => ({
    data: undefined,
    error: {
      code: "equipment_point_closing",
      params: { closes_on: "2026-12-01" },
    },
    response: new Response(null, { status: 409 }),
  })) as never);
  renderAt("/orgs/o1/equipment/i1", { costs: true, equipment: true });

  const [move] = await screen.findAllByRole("button", { name: "Move" });
  fireEvent.click(move as HTMLElement);
  const dialog = screen.getByRole("dialog", { name: "Move Grinder" });
  const options = () =>
    within(within(dialog).getByLabelText("To"))
      .getAllByRole("option")
      .map((o) => o.textContent);
  // Closing in the past or still ahead, whatever the date of the move.
  expect(options()).toEqual(["Choose a point", "Pilies 4", "Shared"]);
  for (const day of ["2026-11-01", "2026-12-01", "2027-03-01"]) {
    fireEvent.change(within(dialog).getByLabelText("From"), {
      target: { value: day },
    });
    expect(options()).toEqual(["Choose a point", "Pilies 4", "Shared"]);
  }
  fireEvent.click(within(dialog).getByRole("button", { name: "Move" }));
  await within(dialog).findByText(
    "The point's closing date is 1 Dec 2026: equipment is not left standing there after its last day. Choose another point or shared.",
  );
});

test("Edit names the closing date when the server refuses a stay at a point with one", async () => {
  stub();
  vi.spyOn(client, "POST").mockImplementation((async () => ({
    data: { months: [] },
    error: undefined,
    response: new Response(null, { status: 200 }),
  })) as never);
  vi.spyOn(client, "PUT").mockImplementation((async () => ({
    data: undefined,
    error: {
      code: "equipment_point_closing",
      params: { closes_on: "2027-02-01" },
    },
    response: new Response(null, { status: 409 }),
  })) as never);
  renderAt("/orgs/o1/equipment/i1", { costs: true, equipment: true });

  const [edit] = await screen.findAllByRole("button", { name: "Edit" });
  fireEvent.click(edit as HTMLElement);
  const dialog = screen.getByRole("dialog", { name: "Edit Grinder" });
  fireEvent.change(within(dialog).getByLabelText("Price"), {
    target: { value: "2500" },
  });
  fireEvent.click(within(dialog).getByRole("button", { name: "Save" }));
  await within(dialog).findByText(
    "The point's closing date is 1 Feb 2027: equipment is not left standing there after its last day. Choose another point or shared.",
  );
});

test("Take out of use says what that month writes off and ends the recurring costs ticked", async () => {
  stub();
  const post = vi.spyOn(client, "POST").mockImplementation((async (
    path: string,
  ) => ({
    data: path.endsWith("/out-of-use-preview")
      ? { month: "2026-11", write_off: "900.00" }
      : grinder,
    error: undefined,
    response: new Response(null, { status: 200 }),
  })) as never);
  renderAt("/orgs/o1/equipment/i1", { costs: true, equipment: true });

  fireEvent.click(
    await screen.findByRole("button", { name: "Take out of use…" }),
  );
  const dialog = screen.getByRole("dialog", { name: "Take out of use" });
  fireEvent.click(within(dialog).getByRole("radio", { name: "Sold" }));
  fireEvent.change(within(dialog).getByLabelText("Out of use on"), {
    target: { value: "2026-11-30" },
  });
  fireEvent.change(within(dialog).getByLabelText("Sold for"), {
    target: { value: "500" },
  });
  await within(dialog).findByText("900.00 more in November at Gedimino 12");
  within(dialog).getByText("1400.00 left of the price − 500.00 from the sale");
  within(dialog).getByText("It stays in the list under “Show only out of use”");
  const contract = within(dialog).getByRole("checkbox", {
    name: "Service contract",
  });
  expect((contract as HTMLInputElement).checked).toBe(true);
  fireEvent.click(
    within(dialog).getByRole("button", { name: "Take out of use" }),
  );
  await waitFor(() =>
    expect(post.mock.calls.map((c) => c[0])).toContain(
      "/v1/orgs/{org_id}/equipment/{equipment_id}/out-of-use",
    ),
  );
  const call = post.mock.calls.find(
    (c) => c[0] === "/v1/orgs/{org_id}/equipment/{equipment_id}/out-of-use",
  );
  expect(call?.[1]).toMatchObject({
    body: { on: "2026-11-30", sale_price: "500.00", end_costs: ["c2"] },
  });
});

test("an item no cost names is deleted, and an item out of use says so", async () => {
  stub({
    "/v1/orgs/{org_id}/equipment/{equipment_id}": {
      ...card,
      item: { ...grinder, out_of_use_on: "2026-11-30" },
      costs: [],
    },
  });
  const remove = vi.spyOn(client, "DELETE").mockImplementation((async () => ({
    data: undefined,
    error: undefined,
    response: new Response(null, { status: 204 }),
  })) as never);
  const router = renderAt("/orgs/o1/equipment/i1", {
    costs: true,
    equipment: true,
  });

  await screen.findByText("Out of use");
  expect(screen.queryByRole("button", { name: "Take out of use…" })).toBeNull();
  expect(screen.queryByRole("button", { name: "Move" })).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: "Delete" }));
  const dialog = screen.getByRole("dialog", { name: "Delete Grinder?" });
  fireEvent.click(within(dialog).getByRole("button", { name: "Delete" }));
  await waitFor(() => expect(remove).toHaveBeenCalled());
  await waitFor(() =>
    expect(router.state.location.pathname).toBe("/orgs/o1/equipment"),
  );
});

test("without costs.edit where the item stands the card has no actions", async () => {
  stub({}, ["org.costs.view"]);
  renderAt("/orgs/o1/equipment/i1", { costs: true, equipment: true });

  await screen.findByText("In use");
  for (const name of ["Move", "Add cost", "Take out of use…", "Delete"]) {
    expect(screen.queryByRole("button", { name })).toBeNull();
  }
});

test("Edit names the months it recalculates, sends the correction, and shows a date out of order with the date it meets", async () => {
  stub();
  vi.spyOn(client, "POST").mockImplementation((async () => ({
    data: { months: [{ from: "2026-02", to: "2028-01" }] },
    error: undefined,
    response: new Response(null, { status: 200 }),
  })) as never);
  const put = vi.spyOn(client, "PUT").mockImplementation((async () => ({
    data: undefined,
    error: { code: "equipment_dates", params: { date: "2026-06-01" } },
    response: new Response(null, { status: 409 }),
  })) as never);
  renderAt("/orgs/o1/equipment/i1", { costs: true, equipment: true });

  const [edit] = await screen.findAllByRole("button", { name: "Edit" });
  fireEvent.click(edit as HTMLElement);
  const dialog = screen.getByRole("dialog", { name: "Edit Grinder" });
  // The places, the earliest first; the first from the date bought.
  expect(
    (within(dialog).getByLabelText("Place 1") as HTMLSelectElement).value,
  ).toBe("pB");
  expect(
    (within(dialog).getByLabelText("Place 2") as HTMLSelectElement).value,
  ).toBe("pA");
  fireEvent.change(within(dialog).getByLabelText("Price"), {
    target: { value: "2500" },
  });
  await within(dialog).findByText(
    "Saving recalculates February 2026 – January 2028",
  );
  fireEvent.click(within(dialog).getByRole("button", { name: "Save" }));
  await waitFor(() => expect(put).toHaveBeenCalled());
  expect(put.mock.calls[0]?.[1]).toMatchObject({
    body: {
      name: "Grinder",
      bought_on: "2026-02-01",
      price: "2500.00",
      useful_life_months: 24,
      places: [
        { starts_on: "2026-02-01", point_id: "pB" },
        { starts_on: "2026-06-01", point_id: "pA" },
      ],
    },
  });
  await within(dialog).findByText(/This date meets 1 Jun 2026/);
  expect(
    (within(dialog).getByRole("button", { name: "Save" }) as HTMLButtonElement)
      .disabled,
  ).toBe(true);
});

test("Edit of an item out of use corrects its date and sale price, or puts it back in use", async () => {
  stub({
    "/v1/orgs/{org_id}/equipment/{equipment_id}": {
      ...card,
      item: { ...grinder, out_of_use_on: "2026-11-30", sale_price: "500.00" },
    },
  });
  vi.spyOn(client, "POST").mockImplementation((async () => ({
    data: { months: [] },
    error: undefined,
    response: new Response(null, { status: 200 }),
  })) as never);
  const put = vi.spyOn(client, "PUT").mockImplementation((async () => ({
    data: grinder,
    error: undefined,
    response: new Response(null, { status: 200 }),
  })) as never);
  renderAt("/orgs/o1/equipment/i1", { costs: true, equipment: true });

  const [edit] = await screen.findAllByRole("button", { name: "Edit" });
  fireEvent.click(edit as HTMLElement);
  const dialog = screen.getByRole("dialog", { name: "Edit Grinder" });
  expect(
    (within(dialog).getByLabelText("Out of use on") as HTMLInputElement).value,
  ).toBe("2026-11-30");
  expect(
    (within(dialog).getByLabelText("Sold for") as HTMLInputElement).value,
  ).toBe("500.00");
  fireEvent.change(within(dialog).getByLabelText("Out of use on"), {
    target: { value: "2026-11-20" },
  });
  fireEvent.change(within(dialog).getByLabelText("Sold for"), {
    target: { value: "450" },
  });
  fireEvent.click(within(dialog).getByRole("button", { name: "Save" }));
  await waitFor(() => expect(put).toHaveBeenCalledTimes(1));
  expect(put.mock.calls[0]?.[1]).toMatchObject({
    body: { out_of_use_on: "2026-11-20", sale_price: "450.00" },
  });
  fireEvent.click(
    screen.getAllByRole("button", { name: "Edit" })[0] as HTMLElement,
  );
  const again = screen.getByRole("dialog", { name: "Edit Grinder" });
  fireEvent.click(within(again).getByRole("radio", { name: "Back in use" }));
  expect(within(again).queryByLabelText("Out of use on")).toBeNull();
  fireEvent.click(within(again).getByRole("button", { name: "Save" }));
  await waitFor(() => expect(put).toHaveBeenCalledTimes(2));
  const body = (put.mock.calls[1]?.[1] as { body: Record<string, unknown> })
    .body;
  expect(body.out_of_use_on).toBeUndefined();
  expect(body.sale_price).toBeUndefined();
});
