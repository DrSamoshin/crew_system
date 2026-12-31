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
import { pinnedOnPhone, scrollsInBlock } from "../test/block";
import { renderAt, stubGet } from "../test/render";
import { choices, chooseWithSearch, shown } from "../test/select";

// Purchasing — to decide (#1036). See docs/web/stock.md#purchasing.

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
  roles: ["Buyer"],
};

const line = (over: object) => ({
  id: "l1",
  point_id: "g1",
  point_name: "Gedimino",
  product_id: "milk",
  product_name: "Milk",
  category_name: "Dairy",
  base_unit: "ml",
  quantity: "32000.0000",
  status: "waiting",
  asked_by_name: "Tomas",
  asked_at: "2026-12-01T09:00:00Z",
  available: "8000.0000",
  limits: { minimum: "10000.0000", up_to: "40000.0000" },
  ...over,
});

const toDecide = [
  {
    product_id: "milk",
    name: "Milk",
    category_name: "Dairy",
    base_unit: "ml",
    sum: "56000.0000",
    lines: [
      line({}),
      line({
        id: "l2",
        point_id: "p4",
        point_name: "Pilies",
        quantity: "24000.0000",
        asked_by_name: "Ieva",
        available: "6000.0000",
        limits: { minimum: "10000.0000", up_to: "30000.0000" },
      }),
    ],
    shipping: [
      { point_id: "k1", point_name: "Kitchen", available: "11400.0000" },
    ],
  },
  {
    product_id: "syrup",
    name: "Vanilla syrup",
    category_name: "Syrups",
    base_unit: "ml",
    sum: "5000.0000",
    lines: [
      line({
        id: "l3",
        product_id: "syrup",
        product_name: "Vanilla syrup",
        quantity: "5000.0000",
        available: "1000.0000",
        limits: undefined,
      }),
    ],
    shipping: [{ point_id: "k1", point_name: "Kitchen", available: "0.0000" }],
  },
];

const coming = [
  line({
    id: "c1",
    status: "ordered",
    quantity: "32000.0000",
    decided_quantity: "32000.0000",
    decided_at: "2026-12-02T10:00:00Z",
    available: undefined,
    limits: undefined,
  }),
  line({
    id: "c2",
    product_id: "syrup",
    product_name: "Vanilla syrup",
    status: "ordered",
    quantity: "2000.0000",
    decided_quantity: "5000.0000",
    decided_at: "2026-12-03T10:00:00Z",
    available: undefined,
    limits: undefined,
  }),
  line({
    id: "c3",
    point_id: "p4",
    point_name: "Pilies",
    status: "requested",
    quantity: "24000.0000",
    decided_quantity: "24000.0000",
    decided_at: "2026-12-04T10:00:00Z",
    request_point_name: "Kitchen",
    request_status: "accepted",
    order_status: "assembled",
    shipment_status: "on_the_way",
    available: undefined,
    limits: undefined,
  }),
];

const done = [
  line({
    id: "d1",
    status: "declined",
    reason: "Out of season",
    quantity: "5000.0000",
    decided_at: "2026-12-05T10:00:00Z",
    available: undefined,
    limits: undefined,
  }),
  line({
    id: "d2",
    point_id: "p4",
    point_name: "Pilies",
    status: "received",
    quantity: "24000.0000",
    decided_quantity: "20000.0000",
    decided_at: "2026-12-01T10:00:00Z",
    available: undefined,
    limits: undefined,
  }),
];

function stub(
  access: object,
  stockPoints: unknown = [
    { id: "g1", name: "Gedimino", stock: true, inventory: false },
  ],
) {
  vi.mocked(token).mockResolvedValue("t1");
  return stubGet({
    "/v1/me/organisations": { platform: false, organisations: [coffee] },
    "/v1/orgs/{org_id}/me/access": { employee_id: "e1", ...access },
    ...(stockPoints !== undefined && {
      "/v1/orgs/{org_id}/stock/points": stockPoints,
    }),
    "/v1/orgs/{org_id}/purchasing/to-decide": toDecide,
    "/v1/orgs/{org_id}/purchasing/coming": coming,
    "/v1/orgs/{org_id}/purchasing/done": done,
  });
}

const buyer = {
  rights: [{ right: "point.purchasing.edit", via_platform_role: false }],
  points: [],
};
const flags = { stock: true, stockLimits: true, restocking: true };

test("To decide: by product with the sum and what the points that ship have, a line for each point", async () => {
  stub(buyer);
  renderAt("/orgs/o1/purchasing", flags);
  const table = await screen.findByRole("table");
  await scrollsInBlock(table);
  pinnedOnPhone(screen.getByRole("radio", { name: "To decide 3" }));
  within(table).getByText("56 l asked");
  within(table).getByText("Kitchen has 11.4 l");
  within(table).getByText("No point has it");
  const row = (name: string, n = 0) =>
    within(table).getAllByText(name)[n]?.closest("tr") as HTMLElement;
  within(row("Pilies")).getByText("6 l");
  within(row("Pilies")).getByText("10 l, up to 30 l");
  within(row("Pilies")).getByText("1 Dec, Ieva");
  within(row("Gedimino", 1)).getByText("No limits");
  screen.getByRole("radio", { name: "To decide 3" });
  // Purchasing is a tab of Stock.
  expect(
    screen.getAllByRole("link", { name: "Purchasing" }).length,
  ).toBeGreaterThan(0);
});

test("several ticked are ordered at once, with a quantity corrected in place", async () => {
  stub(buyer);
  const post = vi.spyOn(client, "POST").mockResolvedValue({
    data: [],
    error: undefined,
    response: new Response(),
  } as never);
  renderAt("/orgs/o1/purchasing", flags);
  await screen.findByRole("table");
  fireEvent.click(
    screen.getAllByRole("checkbox", {
      name: "Choose Milk for Gedimino",
    })[0] as HTMLElement,
  );
  fireEvent.click(
    screen.getAllByRole("checkbox", {
      name: "Choose Milk for Pilies",
    })[0] as HTMLElement,
  );
  fireEvent.change(
    screen.getAllByLabelText("How much Milk for Pilies")[0] as HTMLElement,
    { target: { value: "20,5" } },
  );
  screen.getByText("2 chosen");
  const toolbar = screen.getByText("2 chosen").parentElement as HTMLElement;
  fireEvent.click(within(toolbar).getByRole("button", { name: "Ordered" }));
  await waitFor(() =>
    expect(post).toHaveBeenCalledWith("/v1/orgs/{org_id}/purchasing/ordered", {
      params: { path: { org_id: "o1" } },
      body: {
        lines: [
          { line_id: "l1", quantity: "32000.0000" },
          { line_id: "l2", quantity: "20500.0000" },
        ],
      },
    }),
  );
});

test("Decline at a line asks for a reason, which may be left empty", async () => {
  stub(buyer);
  const post = vi.spyOn(client, "POST").mockResolvedValue({
    data: [],
    error: undefined,
    response: new Response(),
  } as never);
  renderAt("/orgs/o1/purchasing", flags);
  const table = await screen.findByRole("table");
  const syrup = within(table)
    .getAllByText("Gedimino")[1]
    ?.closest("tr") as HTMLElement;
  fireEvent.click(within(syrup).getByRole("button", { name: "Decline" }));
  const dialog = await screen.findByRole("dialog", {
    name: "Decline the line?",
  });
  fireEvent.change(within(dialog).getByLabelText("Reason"), {
    target: { value: "Out of season" },
  });
  fireEvent.click(within(dialog).getByRole("button", { name: "Decline" }));
  await waitFor(() =>
    expect(post).toHaveBeenCalledWith("/v1/orgs/{org_id}/purchasing/declined", {
      params: { path: { org_id: "o1" } },
      body: { line_ids: ["l3"], reason: "Out of season" },
    }),
  );
});

test("with view alone there are no steps", async () => {
  stub({
    rights: [{ right: "point.purchasing.view", via_platform_role: false }],
    points: [],
  });
  renderAt("/orgs/o1/purchasing", flags);
  const table = await screen.findByRole("table");
  expect(screen.queryByRole("checkbox")).toBeNull();
  expect(screen.queryByRole("button", { name: "Ordered" })).toBeNull();
  expect(screen.queryByRole("button", { name: "Decline" })).toBeNull();
  within(table).getByText("32 l");
});

test("whoever holds purchasing alone sees Stock and opens Purchasing", async () => {
  stub(buyer, null);
  const router = renderAt("/orgs/o1/stock", flags);
  await waitFor(() =>
    expect(router.state.location.pathname).toBe("/orgs/o1/purchasing"),
  );
  expect(screen.getAllByRole("link", { name: "Stock" }).length).toBeGreaterThan(
    0,
  );
});

test("a filter narrows to one point; what was asked stays seen once corrected", async () => {
  const get = stub(buyer);
  renderAt("/orgs/o1/purchasing", flags);
  await screen.findByRole("table");
  const filter = screen.getAllByRole("combobox", {
    name: "Points",
  })[0] as HTMLElement;
  expect(choices(filter)).toEqual(["All points", "Gedimino", "Pilies"]);
  await chooseWithSearch(filter, "Pilies");
  await waitFor(() =>
    expect(get).toHaveBeenCalledWith("/v1/orgs/{org_id}/purchasing/to-decide", {
      params: { path: { org_id: "o1" }, query: { point_id: "p4" } },
    }),
  );
  cleanup();

  stub(buyer);
  renderAt("/orgs/o1/purchasing", flags);
  await screen.findByRole("table");
  fireEvent.change(
    screen.getAllByLabelText("How much Milk for Pilies")[0] as HTMLElement,
    { target: { value: "20" } },
  );
  expect(screen.getAllByText("asked 24 l").length).toBeGreaterThan(0);
});

test("Ordered at one line, and Decline for several ticked", async () => {
  stub(buyer);
  const post = vi.spyOn(client, "POST").mockResolvedValue({
    data: [],
    error: undefined,
    response: new Response(),
  } as never);
  renderAt("/orgs/o1/purchasing", flags);
  const table = await screen.findByRole("table");
  const pilies = within(table)
    .getAllByText("Pilies")[0]
    ?.closest("tr") as HTMLElement;
  fireEvent.click(within(pilies).getByRole("button", { name: "Ordered" }));
  await waitFor(() =>
    expect(post).toHaveBeenCalledWith("/v1/orgs/{org_id}/purchasing/ordered", {
      params: { path: { org_id: "o1" } },
      body: { lines: [{ line_id: "l2", quantity: "24000.0000" }] },
    }),
  );
  fireEvent.click(
    screen.getAllByRole("checkbox", {
      name: "Choose Milk for Gedimino",
    })[0] as HTMLElement,
  );
  fireEvent.click(
    screen.getAllByRole("checkbox", {
      name: "Choose Vanilla syrup for Gedimino",
    })[0] as HTMLElement,
  );
  const toolbar = screen.getByText("2 chosen").parentElement as HTMLElement;
  fireEvent.click(within(toolbar).getByRole("button", { name: "Decline" }));
  const dialog = await screen.findByRole("dialog", {
    name: "Decline the 2 lines?",
  });
  fireEvent.click(within(dialog).getByRole("button", { name: "Decline" }));
  await waitFor(() =>
    expect(post).toHaveBeenCalledWith("/v1/orgs/{org_id}/purchasing/declined", {
      params: { path: { org_id: "o1" } },
      body: { line_ids: ["l1", "l3"] },
    }),
  );
});

// From a point (#1037). See docs/web/stock.md#purchasing.
test("From a point at a line asks which point, with what it has, and the day; one request", async () => {
  stub(buyer);
  const post = vi.spyOn(client, "POST").mockResolvedValue({
    data: { requests: 1, lines: [] },
    error: undefined,
    response: new Response(),
  } as never);
  renderAt("/orgs/o1/purchasing", flags);
  const table = await screen.findByRole("table");
  const pilies = within(table)
    .getAllByText("Pilies")[0]
    ?.closest("tr") as HTMLElement;
  fireEvent.click(within(pilies).getByRole("button", { name: "From a point" }));
  const dialog = await screen.findByRole("dialog", {
    name: "Take from a point",
  });
  within(dialog).getByText("For Pilies");
  within(dialog).getByText("24 l");
  expect(shown(within(dialog).getByLabelText("From which point"))).toBe(
    "Kitchen",
  );
  within(dialog).getByText("11.4 l available, the rest is to make");
  within(dialog).getByText("One request to Kitchen");
  fireEvent.change(within(dialog).getByLabelText("Needed on"), {
    target: { value: "2027-01-05" },
  });
  fireEvent.click(
    within(dialog).getByRole("button", { name: "Make the request" }),
  );
  await waitFor(() =>
    expect(post).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/purchasing/from-point",
      {
        params: { path: { org_id: "o1" } },
        body: {
          point_id: "k1",
          needed_on: "2027-01-05",
          lines: [{ line_id: "l2", quantity: "24000.0000" }],
        },
      },
    ),
  );
  await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
});

test("From a point for several ticked says how many requests; a refusal is shown as it names it", async () => {
  stub(buyer);
  const post = vi.spyOn(client, "POST").mockResolvedValue({
    data: undefined,
    error: { code: "request_point" },
    response: new Response(null, { status: 409 }),
  } as never);
  renderAt("/orgs/o1/purchasing", flags);
  await screen.findByRole("table");
  fireEvent.click(
    screen.getAllByRole("checkbox", {
      name: "Choose Milk for Gedimino",
    })[0] as HTMLElement,
  );
  fireEvent.click(
    screen.getAllByRole("checkbox", {
      name: "Choose Milk for Pilies",
    })[0] as HTMLElement,
  );
  const toolbar = screen.getByText("2 chosen").parentElement as HTMLElement;
  fireEvent.click(
    within(toolbar).getByRole("button", { name: "From a point" }),
  );
  const dialog = await screen.findByRole("dialog", {
    name: "Take from a point",
  });
  within(dialog).getByText("2 requests to Kitchen, one for each asking point");
  fireEvent.click(
    within(dialog).getByRole("button", { name: "Make 2 requests" }),
  );
  await waitFor(() =>
    expect(post).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/purchasing/from-point",
      {
        params: { path: { org_id: "o1" } },
        body: {
          point_id: "k1",
          needed_on: expect.any(String),
          lines: [
            { line_id: "l1", quantity: "32000.0000" },
            { line_id: "l2", quantity: "24000.0000" },
          ],
        },
      },
    ),
  );
  await within(dialog).findByText(/another point of the organisation/i);
});

// Coming and Done (#1038). See docs/web/stock.md#purchasing.
test("Coming: by point with since when; Take back only at an ordered line by which nothing came", async () => {
  stub(buyer);
  const post = vi.spyOn(client, "POST").mockResolvedValue({
    data: {},
    error: undefined,
    response: new Response(),
  } as never);
  renderAt("/orgs/o1/purchasing", flags);
  fireEvent.click(await screen.findByRole("radio", { name: "Coming 3" }));
  const table = await screen.findByRole("table");
  await scrollsInBlock(table);
  const row = (name: string) =>
    within(table).getAllByText(name)[0]?.closest("tr") as HTMLElement;
  within(table).getByText("Gedimino");
  within(table).getByText("Pilies");
  within(row("Milk")).getByText("2 Dec");
  within(row("Milk")).getByText("Ordered");
  // Something came by the syrup: what is left of what was ordered, and no Take back.
  within(row("Vanilla syrup")).getByText("of 5 l");
  expect(
    within(row("Vanilla syrup")).queryByRole("button", { name: "Take back" }),
  ).toBeNull();
  const pilies = within(table)
    .getAllByText("Milk")[1]
    ?.closest("tr") as HTMLElement;
  within(pilies).getByText("Kitchen: On the way");
  expect(
    within(pilies).queryByRole("button", { name: "Take back" }),
  ).toBeNull();
  fireEvent.click(
    within(row("Milk")).getByRole("button", { name: "Take back" }),
  );
  await waitFor(() =>
    expect(post).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/purchasing/lines/{line_id}/take-back",
      { params: { path: { org_id: "o1", line_id: "c1" } } },
    ),
  );
});

test("Coming with view alone has no Take back", async () => {
  stub({
    rights: [{ right: "point.purchasing.view", via_platform_role: false }],
    points: [],
  });
  renderAt("/orgs/o1/purchasing", flags);
  fireEvent.click(await screen.findByRole("radio", { name: "Coming 3" }));
  await screen.findByRole("table");
  expect(screen.queryByRole("button", { name: "Take back" })).toBeNull();
});

test("Done: received and declined lines in the order the server gives (the latest closed first), with the reason", async () => {
  stub(buyer);
  renderAt("/orgs/o1/purchasing", flags);
  fireEvent.click(await screen.findByRole("radio", { name: "Done" }));
  const table = await screen.findByRole("table");
  await scrollsInBlock(table);
  const rows = within(table).getAllByRole("row").slice(1);
  expect(
    rows.map((r) => within(r).getAllByRole("cell")[1]?.textContent),
  ).toEqual(["Gedimino", "Pilies"]);
  within(rows[0] as HTMLElement).getByText("Out of season");
  within(rows[0] as HTMLElement).getByText("Declined");
  within(rows[1] as HTMLElement).getByText("Received");
  within(rows[1] as HTMLElement).getByText("20 l");
  // No steps of To decide here.
  expect(screen.queryByRole("button", { name: "Ordered" })).toBeNull();
});
