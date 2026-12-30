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
