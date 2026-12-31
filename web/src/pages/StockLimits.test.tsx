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

// Limits (#1039). See docs/web/stock.md#limits.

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

const point = (id: string, name: string) => ({
  id,
  name,
  status: "working",
  address: "",
});

const limits = [
  {
    product_id: "milk",
    name: "Milk",
    category_name: "Dairy",
    base_unit: "ml",
    available: "8000.0000",
    limits: { minimum: "10000.0000", up_to: "40000.0000" },
  },
  {
    product_id: "cups",
    name: "Paper cup",
    category_name: "Packaging",
    base_unit: "pcs",
    available: "120.0000",
    limits: { minimum: "200.0000", up_to: "1000.0000" },
  },
  {
    product_id: "napkins",
    name: "Paper napkins",
    category_name: "Packaging",
    base_unit: "pcs",
    available: "3.0000",
  },
];

const buyer = {
  rights: [],
  points: [
    { point_id: "g1", rights: ["point.purchasing.edit"] },
    { point_id: "p4", rights: ["point.purchasing.view"] },
  ],
};
const flags = { stock: true, stockLimits: true, restocking: true };

function stub(access: object = buyer) {
  vi.mocked(token).mockResolvedValue("t1");
  return stubGet({
    "/v1/me/organisations": { platform: false, organisations: [coffee] },
    "/v1/orgs/{org_id}/me/access": { employee_id: "e1", ...access },
    "/v1/orgs/{org_id}/stock/points": [],
    "/v1/orgs/{org_id}/points": [
      point("g1", "Gedimino"),
      point("k1", "Kitchen"),
      point("p4", "Pilies"),
    ],
    "/v1/orgs/{org_id}/purchasing/points/{point_id}/limits": limits,
  });
}

const field = (name: string) =>
  screen.getAllByLabelText(name)[0] as HTMLInputElement;

test("the ingredients of one chosen point with what is available and the two fields", async () => {
  const get = stub();
  renderAt("/orgs/o1/purchasing/limits", flags);
  const table = await screen.findByRole("table");
  // Only the points where purchasing is held are offered.
  const chooser = screen.getAllByRole("combobox", {
    name: "Point",
  })[0] as HTMLSelectElement;
  expect([...chooser.options].map((o) => o.text)).toEqual([
    "Gedimino",
    "Pilies",
  ]);
  expect(get).toHaveBeenCalledWith(
    "/v1/orgs/{org_id}/purchasing/points/{point_id}/limits",
    { params: { path: { org_id: "o1", point_id: "g1" } } },
  );
  const milk = within(table).getByText("Milk").closest("tr") as HTMLElement;
  within(milk).getByText("8 l");
  expect(field("Minimum for Milk").value).toBe("10");
  expect(field("Up to for Milk").value).toBe("40");
  expect(field("Minimum for Paper napkins").value).toBe("");
  screen.getByText(
    "Each row is saved by itself. Empty both to remove the limits",
  );
  // Opened from Purchasing, and back to it.
  expect(
    screen.getAllByRole("link", { name: "Purchasing" }).length,
  ).toBeGreaterThan(0);
});

test("search, a category and Not set only narrow the list", async () => {
  stub();
  renderAt("/orgs/o1/purchasing/limits", flags);
  const table = await screen.findByRole("table");
  fireEvent.change(
    screen.getAllByLabelText("Search by name")[0] as HTMLElement,
    {
      target: { value: "paper" },
    },
  );
  expect(within(table).queryByText("Milk")).toBeNull();
  within(table).getByText("Paper cup");
  fireEvent.change(
    screen.getAllByLabelText("Search by name")[0] as HTMLElement,
    {
      target: { value: "" },
    },
  );
  fireEvent.change(
    screen.getAllByRole("combobox", { name: "Category" })[0] as HTMLElement,
    {
      target: { value: "Dairy" },
    },
  );
  within(table).getByText("Milk");
  expect(within(table).queryByText("Paper cup")).toBeNull();
  fireEvent.change(
    screen.getAllByRole("combobox", { name: "Category" })[0] as HTMLElement,
    {
      target: { value: "" },
    },
  );
  fireEvent.click(screen.getByRole("checkbox", { name: "Not set only" }));
  within(table).getByText("Paper napkins");
  expect(within(table).queryByText("Milk")).toBeNull();
});

test("a row saves itself when left; one field alone says the other is needed; emptying both removes them", async () => {
  stub();
  const put = vi.spyOn(client, "PUT").mockResolvedValue({
    data: {},
    error: undefined,
    response: new Response(),
  } as never);
  const del = vi.spyOn(client, "DELETE").mockResolvedValue({
    data: undefined,
    error: undefined,
    response: new Response(null, { status: 204 }),
  } as never);
  renderAt("/orgs/o1/purchasing/limits", flags);
  await screen.findByRole("table");

  fireEvent.change(field("Up to for Milk"), { target: { value: "45,5" } });
  fireEvent.blur(field("Up to for Milk"));
  await waitFor(() =>
    expect(put).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/stock/points/{point_id}/products/{product_id}/limits",
      {
        params: {
          path: { org_id: "o1", point_id: "g1", product_id: "milk" },
        },
        body: { minimum: "10000.0000", up_to: "45500.0000" },
      },
    ),
  );

  // Up to not above the minimum is said at the field, and not sent.
  fireEvent.change(field("Up to for Milk"), { target: { value: "5" } });
  fireEvent.blur(field("Up to for Milk"));
  expect(
    screen.getAllByText("Up to is above the minimum.").length,
  ).toBeGreaterThan(0);
  expect(put).toHaveBeenCalledTimes(1);
  fireEvent.change(field("Up to for Milk"), { target: { value: "45,5" } });

  fireEvent.change(field("Minimum for Paper napkins"), {
    target: { value: "50" },
  });
  fireEvent.blur(field("Minimum for Paper napkins"));
  expect(
    screen.getAllByText("Fill in the other figure too, or empty both.").length,
  ).toBeGreaterThan(0);
  expect(put).toHaveBeenCalledTimes(1);

  fireEvent.change(field("Minimum for Paper cup"), { target: { value: "" } });
  fireEvent.blur(field("Minimum for Paper cup"));
  fireEvent.change(field("Up to for Paper cup"), { target: { value: "" } });
  fireEvent.blur(field("Up to for Paper cup"));
  await waitFor(() =>
    expect(del).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/stock/points/{point_id}/products/{product_id}/limits",
      {
        params: {
          path: { org_id: "o1", point_id: "g1", product_id: "cups" },
        },
      },
    ),
  );
  expect(put).toHaveBeenCalledTimes(1);
});

test("without purchasing.edit the fields cannot be changed", async () => {
  stub();
  renderAt("/orgs/o1/purchasing/limits", flags);
  await screen.findByRole("table");
  fireEvent.change(
    screen.getAllByRole("combobox", { name: "Point" })[0] as HTMLElement,
    { target: { value: "p4" } },
  );
  await waitFor(() => expect(field("Minimum for Milk").disabled).toBe(true));
  expect(field("Up to for Milk").disabled).toBe(true);
});

test("Limits opens from Purchasing", async () => {
  vi.mocked(token).mockResolvedValue("t1");
  stubGet({
    "/v1/me/organisations": { platform: false, organisations: [coffee] },
    "/v1/orgs/{org_id}/me/access": { employee_id: "e1", ...buyer },
    "/v1/orgs/{org_id}/stock/points": [],
    "/v1/orgs/{org_id}/purchasing/to-decide": [],
  });
  const router = renderAt("/orgs/o1/purchasing", flags);
  const link = (await screen.findAllByRole("link", { name: "Limits" }))[0];
  fireEvent.click(link as HTMLElement);
  await waitFor(() =>
    expect(router.state.location.pathname).toBe("/orgs/o1/purchasing/limits"),
  );
});

// Limits as a tab of the chosen point, with the limits_tab_and_card feature (#1233).

const tabFlags = { ...flags, shipments: true, limitsTabAndCard: true };
const stockPoints = [
  {
    id: "g1",
    name: "Gedimino",
    stock: true,
    inventory: true,
    purchasing: true,
  },
  { id: "k1", name: "Kitchen", stock: true, inventory: true },
  {
    id: "p4",
    name: "Pilies",
    stock: false,
    inventory: false,
    purchasing: true,
  },
];

function stubTab(points: object[] = stockPoints) {
  vi.mocked(token).mockResolvedValue("t1");
  return stubGet({
    "/v1/me/organisations": { platform: false, organisations: [coffee] },
    "/v1/orgs/{org_id}/me/access": {
      employee_id: "e1",
      rights: [],
      points: [
        {
          point_id: "g1",
          rights: [
            "point.stock.view",
            "point.inventory.view",
            "point.purchasing.edit",
          ],
        },
        { point_id: "k1", rights: ["point.stock.view"] },
        { point_id: "p4", rights: ["point.purchasing.view"] },
      ],
    },
    "/v1/orgs/{org_id}/stock/points": points,
    "/v1/orgs/{org_id}/stock/directory": {
      cards: [],
      categories: [],
      points: [],
    },
    "/v1/orgs/{org_id}/stock/points/{point_id}/balances": { products: [] },
    "/v1/orgs/{org_id}/stock/points/{point_id}/counts": { counts: [] },
    "/v1/orgs/{org_id}/purchasing/to-decide": [],
    "/v1/orgs/{org_id}/purchasing/coming": [],
    "/v1/orgs/{org_id}/purchasing/points/{point_id}/limits": limits,
  });
}

const tabNames = () =>
  within(screen.getByRole("navigation", { name: "Stock" }))
    .getAllByRole("link")
    .map((a) => a.textContent);

const choosePoint = (id: string) =>
  fireEvent.change(
    screen.getAllByRole("combobox", { name: "Point" })[0] as HTMLElement,
    { target: { value: id } },
  );

test.each(["stock", "requests", "orders", "shipments", "counts", "limits"])(
  "the tab Limits stands after Counts and before Purchasing on %s",
  async (page) => {
    stubTab([{ ...stockPoints[0], to_stock: true }]);
    renderAt(`/orgs/o1/points/g1/${page}`, {
      ...tabFlags,
      ordersToStock: true,
    });
    await waitFor(() =>
      expect(tabNames()).toEqual([
        "Balances",
        "Requests",
        "Orders",
        "Shipments",
        "Counts",
        "Limits",
        "Purchasing",
      ]),
    );
    expect(
      screen.getByRole("link", { name: "Limits" }).getAttribute("href"),
    ).toBe("/orgs/o1/points/g1/limits");
  },
);

test("the tab Limits is absent where purchasing is not held, and its address opens what is", async () => {
  stubTab();
  const router = renderAt("/orgs/o1/points/k1/limits", tabFlags);
  await waitFor(() =>
    expect(router.state.location.pathname).toBe("/orgs/o1/points/k1/stock"),
  );
  await waitFor(() => expect(tabNames()).toContain("Purchasing"));
  expect(tabNames()).not.toContain("Limits");
});

test("Limits of the chosen point; another point opens its Limits, read only without purchasing.edit", async () => {
  const get = stubTab();
  const router = renderAt("/orgs/o1/points/g1/limits", tabFlags);
  const table = await screen.findByRole("table");
  within(table).getByText("Milk");
  expect(field("Minimum for Milk").disabled).toBe(false);
  await waitFor(() => expect(tabNames()).toContain("Limits"));
  choosePoint("p4");
  await waitFor(() =>
    expect(router.state.location.pathname).toBe("/orgs/o1/points/p4/limits"),
  );
  await waitFor(() =>
    expect(get).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/purchasing/points/{point_id}/limits",
      { params: { path: { org_id: "o1", point_id: "p4" } } },
    ),
  );
  await screen.findByRole("table");
  expect(field("Minimum for Milk").disabled).toBe(true);
  expect(field("Up to for Milk").disabled).toBe(true);
  // With neither stock nor inventory there, Limits is the point's only tab.
  expect(tabNames()).toEqual(["Limits", "Purchasing"]);
});

test("another point is looked at in the same way", async () => {
  stubTab();
  const router = renderAt(
    "/orgs/o1/points/g1/limits?search=mi&not_set=true",
    tabFlags,
  );
  await waitFor(() => expect(tabNames()).toContain("Limits"));
  choosePoint("p4");
  await waitFor(() =>
    expect(router.state.location.pathname).toBe("/orgs/o1/points/p4/limits"),
  );
  expect(router.state.location.search).toBe("?search=mi&not_set=true");
});

test("in the tab the list is narrowed, and a row saves itself or says that the other figure is needed", async () => {
  stubTab();
  const put = vi.spyOn(client, "PUT").mockResolvedValue({
    data: {},
    error: undefined,
    response: new Response(),
  } as never);
  renderAt("/orgs/o1/points/g1/limits", tabFlags);
  const table = await screen.findByRole("table");
  within(table).getByText("8 l");
  const search = screen.getByLabelText("Search by name");
  fireEvent.change(search, { target: { value: "cup" } });
  within(table).getByText("Paper cup");
  expect(within(table).queryByText("Milk")).toBeNull();
  fireEvent.change(search, { target: { value: "" } });
  const category = screen.getByRole("combobox", { name: "Category" });
  fireEvent.change(category, { target: { value: "Dairy" } });
  within(table).getByText("Milk");
  expect(within(table).queryByText("Paper cup")).toBeNull();
  fireEvent.change(category, { target: { value: "" } });
  fireEvent.click(screen.getByRole("checkbox", { name: "Not set only" }));
  expect(within(table).queryByText("Milk")).toBeNull();
  const napkins = field("Minimum for Paper napkins");
  fireEvent.change(napkins, { target: { value: "50" } });
  fireEvent.blur(napkins);
  expect(
    screen.getAllByText("Fill in the other figure too, or empty both.").length,
  ).toBeGreaterThan(0);
  expect(put).not.toHaveBeenCalled();
  fireEvent.change(field("Up to for Paper napkins"), {
    target: { value: "200" },
  });
  fireEvent.blur(field("Up to for Paper napkins"));
  await waitFor(() =>
    expect(put).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/stock/points/{point_id}/products/{product_id}/limits",
      {
        params: {
          path: { org_id: "o1", point_id: "g1", product_id: "napkins" },
        },
        body: { minimum: "50.0000", up_to: "200.0000" },
      },
    ),
  );
});

test("Purchasing has the tab Limits and no button Limits, also when the first point holds no purchasing", async () => {
  const [gedimino, kitchen] = stockPoints;
  stubTab([kitchen as object, gedimino as object]);
  renderAt("/orgs/o1/purchasing", tabFlags);
  await waitFor(() =>
    expect(tabNames()).toEqual([
      "Balances",
      "Requests",
      "Shipments",
      "Counts",
      "Limits",
      "Purchasing",
    ]),
  );
  expect(
    screen
      .getAllByRole("link", { name: "Limits" })
      .map((a) => a.getAttribute("href")),
  ).toEqual(["/orgs/o1/points/g1/limits"]);
});

test("Stock opens Limits of the only point where just purchasing is held", async () => {
  stubTab(stockPoints.slice(2));
  const router = renderAt("/orgs/o1/stock", tabFlags);
  await waitFor(() =>
    expect(router.state.location.pathname).toBe("/orgs/o1/points/p4/limits"),
  );
});

test("Stock opens Purchasing when just purchasing is held at several points", async () => {
  const only = stockPoints[2] as object;
  stubTab([only, { ...only, id: "z1", name: "Zarasai" }]);
  const router = renderAt("/orgs/o1/stock", tabFlags);
  await waitFor(() =>
    expect(router.state.location.pathname).toBe("/orgs/o1/purchasing"),
  );
});

test("while the feature is off there is no tab, and such a point is not offered", async () => {
  stubTab();
  const off = { ...tabFlags, limitsTabAndCard: false };
  renderAt("/orgs/o1/points/g1/stock", off);
  await waitFor(() => expect(tabNames()).toContain("Counts"));
  expect(tabNames()).not.toContain("Limits");
  const chooser = screen.getAllByRole("combobox", {
    name: "Point",
  })[0] as HTMLSelectElement;
  expect([...chooser.options].map((o) => o.text)).toEqual([
    "Gedimino",
    "Kitchen",
  ]);
});
