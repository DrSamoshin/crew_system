import {
  act,
  cleanup,
  fireEvent,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { token } from "../lib/session";
import { onPhone, pinnedOnPhone } from "../test/block";
import { renderAt, stubGet } from "../test/render";
import { offers, shown } from "../test/select";

// The search and the filters by the fields in the catalogue and in Balances (#1334). See
// docs/web/catalogue.md#filters-by-fields and docs/operations/catalog/product-fields.md#finding-by-a-field.

vi.mock("../lib/session", () => ({
  token: vi.fn(),
  signOut: vi.fn(),
  userId: vi.fn(),
}));

afterEach(() => {
  cleanup();
  window.localStorage.clear();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

const named = (...names: string[]) =>
  names.map((name) => ({ id: name.toLowerCase(), name }));
const country = {
  id: "country",
  name: "Country",
  kind: "many",
  options: named(
    "Brazil",
    "Colombia",
    "Ethiopia",
    "Honduras",
    "Kenya",
    "Peru",
    "Rwanda",
  ),
};
const process = {
  id: "process",
  name: "Processing",
  kind: "one",
  options: named("Natural", "Washed"),
};
const height = {
  id: "height",
  name: "Grown at",
  kind: "number",
  unit: "m",
  options: [],
};
const beans = { id: "k1", name: "Beans", fields: [country, process, height] };
const drip = { id: "k2", name: "Drip bags", fields: [country] };
const milk = { id: "k3", name: "Milk", fields: [] };

interface Row {
  name: string;
  category: { id: string; name: string };
  countries?: string[];
  processing?: string;
  grown?: string;
  ingredient?: boolean;
}

const rows: Row[] = [
  {
    name: "Yirgacheffe",
    category: beans,
    countries: ["Ethiopia"],
    processing: "Washed",
    grown: "1900",
  },
  {
    name: "Nyeri",
    category: beans,
    countries: ["Kenya"],
    processing: "Washed",
    grown: "2100",
  },
  {
    name: "Santos",
    category: beans,
    countries: ["Brazil"],
    processing: "Natural",
    ingredient: false,
  },
  {
    name: "Blend",
    category: beans,
    countries: ["Brazil", "Colombia", "Ethiopia", "Honduras", "Peru"],
  },
  { name: "Bags", category: drip, countries: ["Ethiopia"] },
  { name: "Oat milk", category: milk },
];

const fieldsOf = (r: Row) => [
  ...(r.countries === undefined
    ? []
    : [{ field_id: "country", values: named(...r.countries) }]),
  ...(r.processing === undefined
    ? []
    : [{ field_id: "process", values: named(r.processing) }]),
  ...(r.grown === undefined
    ? []
    : [
        {
          field_id: "height",
          values: [],
          number: `${r.grown}.0000`,
          unit: "m",
        },
      ]),
];

const cards = rows.map((r) => ({
  id: r.name,
  name: r.name,
  category_id: r.category.id,
  category_name: r.category.name,
  base_unit: "pcs",
  ingredient: r.ingredient ?? true,
  product: true,
  hidden: false,
  points_sold: 0,
  fields: fieldsOf(r),
}));

const balances = {
  low: 1,
  categories: [beans, drip, milk],
  products: rows.map((r) => ({
    product_id: r.name,
    name: r.name,
    category_id: r.category.id,
    category_name: r.category.name,
    base_unit: "pcs",
    hidden: false,
    on_hand: "20.0000",
    reserved: r.name === "Nyeri" ? "1.0000" : "0.0000",
    available: "20.0000",
    low: r.name === "Nyeri",
    fields: fieldsOf(r),
  })),
};

function stub() {
  vi.mocked(token).mockResolvedValue("t1");
  return stubGet({
    "/v1/me/organisations": {
      platform: false,
      organisations: [
        {
          id: "o1",
          name: "Coffee",
          active: true,
          employee: true,
          roles: ["Owner"],
        },
      ],
    },
    "/v1/orgs/{org_id}/me/access": {
      employee_id: "e1",
      rights: ["org.catalog.view", "point.stock.view"].map((right) => ({
        right,
        via_platform_role: false,
      })),
      points: [],
    },
    "/v1/orgs/{org_id}/products": cards,
    "/v1/orgs/{org_id}/product-categories": [beans, drip, milk].map((c) => ({
      ...c,
      hidden: false,
      products: 1,
    })),
    "/v1/orgs/{org_id}/stock/points": [
      { id: "m1", name: "Mira", stock: true, inventory: false },
    ],
    "/v1/orgs/{org_id}/stock/points/{point_id}/balances": balances,
  });
}

const flags = {
  catalogue: true,
  stock: true,
  stockLimits: true,
};
const catalogue = "/orgs/o1/catalogue";
const stock = "/orgs/o1/points/m1/stock";

/** The names of the rows of the table, in their order. */
const listed = () =>
  within(screen.getByRole("table"))
    .getAllByRole("row")
    .slice(1)
    // The first text of the name: the badge Low may stand beside it.
    .map((row) => {
      const name = row.querySelector(".text-body-strong");
      return (name?.querySelector("span") ?? name)?.firstChild?.textContent;
    });
const categories = () => screen.findByRole("combobox", { name: "Category" });

/** Presses a category in the list, which stays open. */
async function press(name: string) {
  const field = await categories();
  if (field.getAttribute("aria-expanded") !== "true") {
    fireEvent.click(field);
  }
  fireEvent.click(await screen.findByRole("option", { name }));
}

const openFilters = () => {
  fireEvent.click(screen.getByRole("button", { name: /^Filters/ }));
  return within(screen.getByRole("dialog", { name: "Filters" }));
};
type Drawer = ReturnType<typeof openFilters>;
/** The values of a field in the drawer with their numbers: "Brazil 2", the grey ones in brackets. */
const valuesOf = (drawer: Drawer, field: string) =>
  within(drawer.getByRole("group", { name: field }))
    .getAllByRole<HTMLInputElement>("checkbox")
    .map((box) => {
      const text = [...(box.parentElement?.querySelectorAll("span") ?? [])]
        .map((s) => s.textContent)
        .join(" ");
      return box.disabled ? `(${text})` : text;
    });
const tick = (drawer: Drawer, name: RegExp) =>
  fireEvent.click(drawer.getByRole("checkbox", { name }));

for (const [what, path] of [
  ["the catalogue", catalogue],
  ["the balances", stock],
] as const) {
  test(`${what}: the search looks into the values, and the first three stand under a name`, async () => {
    stub();
    renderAt(path, flags);
    const table = await screen.findByRole("table");
    within(table).getByText("Ethiopia · Washed · 1900 m");
    within(table).getByText("Milk");
    fireEvent.change(screen.getByLabelText("Search by name or value"), {
      target: { value: "ETHIOPIA" },
    });
    expect(listed()).toEqual(["Yirgacheffe", "Blend", "Bags"]);
    screen.getByText(/^3 of 6 (cards|products)$/);
  });

  test(`${what}: several categories, and Filters only while one of them has fields`, async () => {
    stub();
    const router = renderAt(path, flags);
    const field = await categories();
    expect(shown(field)).toBe("All categories");
    await offers(field, ["All categories", "Beans", "Drip bags", "Milk"]);
    expect(screen.queryByRole("button", { name: /^Filters/ })).toBeNull();
    await press("Milk");
    expect(listed()).toEqual(["Oat milk"]);
    expect(screen.queryByRole("button", { name: /^Filters/ })).toBeNull();
    await press("Drip bags");
    expect(shown(field)).toBe("Drip bags, Milk");
    expect(listed()).toEqual(["Bags", "Oat milk"]);
    screen.getByRole("button", { name: "Filters" });
    await waitFor(() =>
      expect(router.state.location.search).toBe("?category=k3%2Ck2"),
    );
    await press("All categories");
    expect(listed()).toHaveLength(6);
  });

  test(`${what}: values add up, fields narrow, and each value is counted with the rest`, async () => {
    stub();
    renderAt(`${path}?category=k1`, flags);
    await screen.findByRole("table");
    const drawer = openFilters();
    // The most common first, then by name. Rwanda, which nobody has, is absent; the first five of six.
    expect(valuesOf(drawer, "Country")).toEqual([
      "Brazil 2",
      "Ethiopia 2",
      "Colombia 1",
      "Honduras 1",
      "Kenya 1",
    ]);
    fireEvent.click(drawer.getByRole("button", { name: "Show all" }));
    expect(valuesOf(drawer, "Country")).toHaveLength(6);
    tick(drawer, /^Ethiopia/);
    drawer.getByRole("button", { name: "Show 2 products" });
    tick(drawer, /^Kenya/);
    drawer.getByRole("button", { name: "Show 3 products" });
    expect(valuesOf(drawer, "Processing")).toEqual(["Washed 2", "(Natural 0)"]);
    tick(drawer, /^Washed/);
    // The numbers change, the order does not.
    expect(valuesOf(drawer, "Country")).toEqual([
      "(Brazil 0)",
      "Ethiopia 1",
      "(Colombia 0)",
      "(Honduras 0)",
      "Kenya 1",
      "(Peru 0)",
    ]);
    fireEvent.click(drawer.getByRole("button", { name: "Show 2 products" }));
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(listed()).toEqual(["Yirgacheffe", "Nyeri"]);
    screen.getByRole("button", { name: "Filters 3" });

    // Over the list, each with a cross, and all at once.
    fireEvent.click(screen.getByRole("button", { name: "Remove Kenya" }));
    expect(listed()).toEqual(["Yirgacheffe"]);
    fireEvent.click(screen.getByRole("button", { name: "Clear all" }));
    expect(listed()).toHaveLength(4);
    screen.getByRole("button", { name: "Filters" });
  });

  test(`${what}: the order is counted over all the chosen categories`, async () => {
    stub();
    renderAt(`${path}?category=k1,k2`, flags);
    await screen.findByRole("table");
    expect(valuesOf(openFilters(), "Country").slice(0, 2)).toEqual([
      "Ethiopia 3",
      "Brazil 2",
    ]);
  });

  test(`${what}: a number typed and a search do not move the values`, async () => {
    stub();
    renderAt(`${path}?category=k1&fields=height:2000..`, flags);
    await screen.findByRole("table");
    fireEvent.change(screen.getByLabelText("Search by name or value"), {
      target: { value: "nyeri" },
    });
    expect(valuesOf(openFilters(), "Country")).toEqual([
      "(Brazil 0)",
      "(Ethiopia 0)",
      "(Colombia 0)",
      "(Honduras 0)",
      "Kenya 1",
    ]);
  });

  test(`${what}: a number is asked from and to`, async () => {
    stub();
    renderAt(`${path}?category=k1`, flags);
    await screen.findByRole("table");
    const drawer = openFilters();
    drawer.getByRole("group", { name: "Grown at, m" });
    const from = drawer.getByPlaceholderText<HTMLInputElement>("From 1900");
    drawer.getByPlaceholderText("To 2100");
    fireEvent.change(from, { target: { value: "2000" } });
    drawer.getByRole("button", { name: "Show 1 product" });
    screen.getByText("Grown at from 2000 m");
    // What is no number says so and narrows nothing.
    fireEvent.change(from, { target: { value: "-1" } });
    drawer.getByText("From 0, up to 4 decimals");
    drawer.getByRole("button", { name: "Show 4 products" });
    fireEvent.click(drawer.getByRole("button", { name: "Clear" }));
    expect(
      drawer.getByPlaceholderText<HTMLInputElement>("From 1900").value,
    ).toBe("");
  });

  test(`${what}: a category taken off takes off the filters only it had`, async () => {
    stub();
    const router = renderAt(
      `${path}?category=k1,k2&fields=country:ethiopia;process:washed`,
      flags,
    );
    await screen.findByRole("table");
    expect(listed()).toEqual(["Yirgacheffe"]);
    await press("Beans");
    expect(listed()).toEqual(["Bags"]);
    expect(screen.queryByRole("button", { name: "Remove Washed" })).toBeNull();
    // It does not come back with the category.
    await press("Beans");
    expect(listed()).toEqual(["Yirgacheffe", "Blend", "Bags"]);
    await waitFor(() =>
      expect(
        new URLSearchParams(router.state.location.search).get("fields"),
      ).toBe("country:ethiopia"),
    );
  });

  test(`${what}: all of it is kept when a card is opened and one comes back`, async () => {
    stub();
    const router = renderAt(path, flags);
    await press("Beans");
    await press("Drip bags");
    tick(openFilters(), /^Ethiopia/);
    fireEvent.click(screen.getByRole("button", { name: "Show 3 products" }));
    fireEvent.change(screen.getByLabelText("Search by name or value"), {
      target: { value: "washed" },
    });
    expect(listed()).toEqual(["Yirgacheffe"]);
    fireEvent.click(within(screen.getByRole("table")).getByText("Yirgacheffe"));
    await waitFor(() =>
      expect(router.state.location.pathname).toBe(`${path}/Yirgacheffe`),
    );
    await act(() => router.navigate(-1));
    await screen.findByRole("table");
    expect(listed()).toEqual(["Yirgacheffe"]);
    expect(shown(await categories())).toBe("Beans, Drip bags");
    screen.getByRole("button", { name: "Remove Ethiopia" });
    expect(
      screen.getByLabelText<HTMLInputElement>("Search by name or value").value,
    ).toBe("washed");
  });

  test(`${what}: categories that do not fit are counted`, async () => {
    vi.spyOn(HTMLElement.prototype, "scrollWidth", "get").mockReturnValue(400);
    stub();
    renderAt(`${path}?category=k1,k2,k3`, flags);
    await screen.findByRole("table");
    expect(shown(await categories())).toBe("3 categories");
  });
}

test("the catalogue without its categories says so, and does not drop the filters", async () => {
  const get = stub();
  const answer = get.getMockImplementation() as (path: string) => unknown;
  get.mockImplementation(((path: string) =>
    answer(path.endsWith("/product-categories") ? "none" : path)) as never);
  renderAt(`${catalogue}?category=k1`, flags);
  await screen.findByText("The catalogue could not be loaded");
  expect(screen.queryByRole("table")).toBeNull();
  get.mockImplementation(answer as never);
  fireEvent.click(screen.getByRole("button", { name: "Try again" }));
  await screen.findByRole("table");
  expect(listed()).toHaveLength(4);
});

test("the catalogue counts the values with the marks chosen", async () => {
  stub();
  renderAt(`${catalogue}?category=k1&kind=ingredients`, flags);
  await screen.findByRole("table");
  expect(valuesOf(openFilters(), "Processing")).toEqual([
    "Washed 2",
    "(Natural 0)",
  ]);
});

test("the balances count the values with Low", async () => {
  stub();
  renderAt(`${stock}?category=k1&low=true`, flags);
  await screen.findByRole("table");
  expect(listed()).toEqual(["Nyeri"]);
  expect(valuesOf(openFilters(), "Processing")).toEqual([
    "Washed 1",
    "(Natural 0)",
  ]);
});

test("on a phone the balances have the search, the categories and Filters at the top", async () => {
  onPhone();
  stub();
  renderAt(`${stock}?category=k1&fields=country:kenya`, flags);
  const button = await screen.findByRole("button", { name: "Filters 1" });
  const pinned = pinnedOnPhone(button);
  within(pinned).getByLabelText("Search by name or value");
  expect(
    within(pinned).getByRole("combobox", { name: "Category" }).textContent,
  ).toBe("Beans");
  const chosen = within(pinned).getByRole("group", { name: "Chosen filters" });
  expect(chosen.className.split(" ")).toContain("max-md:overflow-x-auto");
  screen.getByText("20 pcs on hand · 1 pc reserved");
  // The drawer is no part of what is pinned, which is a layer under the main action.
  fireEvent.click(button);
  expect(pinned.contains(screen.getByRole("dialog"))).toBe(false);
});
