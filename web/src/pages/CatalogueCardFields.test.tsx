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
import { renderAt } from "../test/render";
import { chooseWithSearch, offered } from "../test/select";

// The fields of a card, its form and a similar card (#1333). See docs/web/catalogue.md#a-similar-card.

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

const flags = { catalogue: true, packContents: true, categoryFields: true };

const huila = {
  id: "p1",
  name: "Huila 250 g",
  category_id: "k1",
  category_name: "Beans",
  base_unit: "pcs",
  ingredient: true,
  product: true,
  hidden: false,
  points_sold: 1,
  content_quantity: "250.0000",
  content_unit: "g",
};
const country = { id: "f1", name: "Country", kind: "many" };
const roast = { id: "f2", name: "Roast", kind: "one" };
const height = { id: "f3", name: "Grown at", kind: "number", unit: "m" };
const brazil = { id: "v1", name: "Brazil" };
const kenya = { id: "v2", name: "Kenya" };
const filter = { id: "v3", name: "Filter" };

const filledIn = [
  { ...country, in_category: true, values: [brazil, kenya] },
  { ...roast, in_category: true, values: [filter] },
  { ...height, in_category: true, values: [], number: "1900.0000" },
];
const empty = filledIn.map((f) => ({ ...f, values: [], number: undefined }));

const asked: Record<string, unknown[]> = {
  k1: [
    { ...country, options: [brazil, kenya] },
    { ...roast, options: [filter] },
    { ...height, options: [] },
  ],
  k2: [{ ...country, options: [brazil, kenya] }],
  k3: [],
};

function stub(
  fields: unknown = filledIn,
  rights = ["org.catalog.edit", "org.catalog.view"],
  says: Partial<typeof huila> = {},
) {
  vi.mocked(token).mockResolvedValue("t1");
  const answers: Record<string, unknown> = {
    "/v1/me/organisations": {
      platform: false,
      organisations: [
        { id: "o1", name: "Org", active: true, employee: true, roles: [] },
      ],
    },
    "/v1/orgs/{org_id}/me/access": {
      employee_id: "e1",
      rights: rights.map((right) => ({ right, via_platform_role: false })),
      points: [],
    },
    "/v1/orgs/{org_id}/product-categories": [
      { id: "k1", name: "Beans", hidden: false, products: 1 },
      { id: "k2", name: "Drip", hidden: false, products: 0 },
      { id: "k3", name: "Milk", hidden: false, products: 0 },
    ],
  };
  vi.spyOn(client, "GET").mockImplementation((async (
    path: string,
    options: { params: { path: Record<string, string> } },
  ) => {
    const ids = options?.params?.path ?? {};
    const data =
      path === "/v1/orgs/{org_id}/products/{product_id}"
        ? {
            product: { ...huila, ...says, id: ids.product_id },
            on_hand: "4.0000",
            on_hand_points: 1,
            goes_into: [],
            sale: "itself",
            points: [],
            fields,
          }
        : path.endsWith("/{product_category_id}/fields")
          ? asked[ids.product_category_id ?? ""]
          : answers[path];
    return data === undefined
      ? {
          error: { code: "not_found" },
          response: new Response(null, { status: 404 }),
        }
      : { data, response: new Response() };
  }) as never);
}

function writes(method: "PUT" | "POST") {
  return vi.spyOn(client, method).mockImplementation((async () => ({
    data: { ...huila, id: "p9" },
    response: new Response(),
  })) as never);
}

const bodyOf = (spy: ReturnType<typeof writes>) =>
  (spy.mock.calls[0]?.[1] as unknown as { body: Record<string, unknown> }).body;

const press = (name: string) =>
  fireEvent.click(screen.getAllByRole("button", { name })[0] as HTMLElement);
const save = (dialog: HTMLElement, name: string) =>
  within(dialog).getByRole<HTMLButtonElement>("button", { name });
const field = (name: string) =>
  screen.findByRole("combobox", { name }) as Promise<HTMLInputElement>;
const type = (into: HTMLElement, value: string) =>
  fireEvent.change(into, { target: { value } });

test("the fields stand under the details in the order of the category, only those filled in", async () => {
  stub([
    filledIn[0],
    { ...roast, in_category: true, values: [] },
    filledIn[2],
    { id: "f9", name: "Fat", kind: "one", in_category: false, values: [kenya] },
  ]);
  renderAt("/orgs/o1/catalogue/p1", flags);
  const block = await screen.findByRole("region", { name: "Beans" });
  // The desktop and the phone say the same.
  expect(
    within(block)
      .getAllByRole("term")
      .map((x) => x.textContent),
  ).toEqual(["Country", "Grown at", "Country", "Grown at"]);
  expect(
    within(block)
      .getAllByRole("definition")
      .map((x) => x.textContent),
  ).toEqual(["Brazil, Kenya", "1900 m", "Brazil, Kenya", "1900 m"]);
  expect(within(block).queryByRole("button", { name: "Add" })).toBeNull();
  for (const link of screen.getAllByRole("link", { name: "Beans" })) {
    expect(link.getAttribute("href")).toBe("/orgs/o1/catalogue/categories/k1");
  }
});

test("with none filled in Add opens the form; a reader and a category without fields have no block", async () => {
  stub(empty);
  renderAt("/orgs/o1/catalogue/p1", flags);
  const block = await screen.findByRole("region", { name: "Beans" });
  fireEvent.click(within(block).getByRole("button", { name: "Add" }));
  screen.getByRole("dialog", { name: "Change the card" });
  cleanup();

  stub(empty, ["org.catalog.view"]);
  renderAt("/orgs/o1/catalogue/p1", flags);
  await screen.findByRole("heading", { name: "Huila 250 g" });
  expect(screen.queryByRole("region", { name: "Beans" })).toBeNull();
  expect(
    screen.queryByRole("button", { name: "Create a similar one" }),
  ).toBeNull();
  cleanup();

  stub([]);
  renderAt("/orgs/o1/catalogue/p1", flags);
  await screen.findByRole("heading", { name: "Huila 250 g" });
  expect(screen.queryByRole("region", { name: "Beans" })).toBeNull();
});

test("without the feature the card and its form have no fields and no similar card", async () => {
  stub();
  renderAt("/orgs/o1/catalogue/p1", { ...flags, categoryFields: false });
  await screen.findByRole("heading", { name: "Huila 250 g" });
  expect(screen.queryByRole("link", { name: "Beans" })).toBeNull();
  expect(screen.queryByRole("region", { name: "Beans" })).toBeNull();
  expect(
    screen.queryByRole("button", { name: "Create a similar one" }),
  ).toBeNull();
  press("Edit");
  const dialog = await screen.findByRole("dialog");
  await offered(within(dialog).getByLabelText("Category"), "Beans");
  expect(within(dialog).queryByLabelText("Country")).toBeNull();
});

test("the form sends the changed fields only: a chip taken off, a new value, a number", async () => {
  stub();
  const put = writes("PUT");
  renderAt("/orgs/o1/catalogue/p1", flags);
  await screen.findByRole("heading", { name: "Huila 250 g" });
  press("Edit");
  const dialog = await screen.findByRole("dialog", { name: "Change the card" });
  const countries = await field("Country");
  within(dialog).getByRole("region", { name: "Beans" });
  fireEvent.click(within(dialog).getByRole("button", { name: "Remove Kenya" }));
  type(countries, "rwanda");
  fireEvent.click(screen.getByRole("option", { name: "Add “rwanda”" }));
  within(dialog).getByRole("button", { name: "Remove rwanda" });

  const number = within(dialog).getByLabelText<HTMLInputElement>("Grown at, m");
  expect(number.value).toBe("1900");
  for (const wrong of ["-1", "1.00001", "high"]) {
    type(number, wrong);
    expect(save(dialog, "Save").disabled, wrong).toBe(true);
    within(dialog).getByText("From 0, up to 4 decimals");
  }
  type(number, "2100,5");
  fireEvent.click(save(dialog, "Save"));
  await waitFor(() => expect(put).toHaveBeenCalled());
  expect(bodyOf(put).fields).toEqual([
    { field_id: "f1", option_ids: ["v1"], new_values: ["rwanda"] },
    { field_id: "f3", number: "2100.5" },
  ]);
});

test("a field is emptied, and a card with no field changed sends none", async () => {
  stub();
  const put = writes("PUT");
  renderAt("/orgs/o1/catalogue/p1", flags);
  await screen.findByRole("heading", { name: "Huila 250 g" });
  press("Edit");
  let dialog = await screen.findByRole("dialog", { name: "Change the card" });
  await chooseWithSearch(await field("Roast"), "Not chosen");
  fireEvent.click(save(dialog, "Save"));
  await waitFor(() => expect(put).toHaveBeenCalledTimes(1));
  expect(bodyOf(put).fields).toEqual([{ field_id: "f2" }]);
  await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());

  put.mockClear();
  press("Edit");
  dialog = await screen.findByRole("dialog", { name: "Change the card" });
  await field("Roast");
  fireEvent.click(save(dialog, "Save"));
  await waitFor(() => expect(put).toHaveBeenCalledTimes(1));
  expect(bodyOf(put)).not.toHaveProperty("fields");
});

test("another category brings its fields; what both have stays and the rest is back with its category", async () => {
  stub();
  renderAt("/orgs/o1/catalogue/p1", flags);
  await screen.findByRole("heading", { name: "Huila 250 g" });
  press("Edit");
  const dialog = await screen.findByRole("dialog", { name: "Change the card" });
  type(await within(dialog).findByLabelText("Grown at, m"), "2000");
  const category = within(dialog).getByLabelText("Category");
  await chooseWithSearch(category, "Drip");
  await within(dialog).findByRole("region", { name: "Drip" });
  within(dialog).getByRole("button", { name: "Remove Brazil" });
  expect(within(dialog).queryByLabelText("Roast")).toBeNull();
  await chooseWithSearch(category, "Milk");
  await waitFor(() =>
    expect(within(dialog).queryByLabelText("Country")).toBeNull(),
  );
  await chooseWithSearch(category, "Beans");
  await within(dialog).findByRole("region", { name: "Beans" });
  expect((await field("Roast")).value).toBe("Filter");
  expect(
    within(dialog).getByLabelText<HTMLInputElement>("Grown at, m").value,
  ).toBe("2000");
});

test("a similar card is filled in, waits for another name and opens when added", async () => {
  stub();
  const post = writes("POST");
  const router = renderAt("/orgs/o1/catalogue/p1", flags);
  await screen.findByRole("heading", { name: "Huila 250 g" });
  press("Create a similar one");
  const dialog = await screen.findByRole("dialog", { name: "New card" });
  within(dialog).getByText(
    "Prices, stock, the recipe and what goes with it are not copied",
  );
  const name = within(dialog).getByLabelText<HTMLInputElement>("Name");
  expect(document.activeElement).toBe(name);
  expect([name.selectionStart, name.selectionEnd]).toEqual([
    0,
    "Huila 250 g".length,
  ]);
  await field("Country");
  expect(save(dialog, "Add").disabled).toBe(true);
  type(name, " huila 250 G ");
  expect(save(dialog, "Add").disabled).toBe(true);
  type(name, "Huila 1 kg");
  expect(save(dialog, "Add").disabled).toBe(false);
  fireEvent.click(save(dialog, "Add"));
  await waitFor(() =>
    expect(router.state.location.pathname).toBe("/orgs/o1/catalogue/p9"),
  );
  expect(bodyOf(post)).toEqual({
    name: "Huila 1 kg",
    category_id: "k1",
    base_unit: "pcs",
    ingredient: true,
    product: true,
    content_quantity: "250",
    content_unit: "g",
    fields: [
      { field_id: "f1", option_ids: ["v1", "v2"] },
      { field_id: "f2", option_ids: ["v3"] },
      { field_id: "f3", number: "1900" },
    ],
  });
});

test("a similar card of a box of pieces is filled in with pieces", async () => {
  stub(filledIn, undefined, {
    content_quantity: "20.0000",
    content_unit: "pcs",
  });
  const post = writes("POST");
  renderAt("/orgs/o1/catalogue/p1", flags);
  await screen.findByRole("heading", { name: "Huila 250 g" });
  press("Create a similar one");
  const dialog = await screen.findByRole("dialog", { name: "New card" });
  type(within(dialog).getByLabelText("Name"), "Tea, box of 20 bags");
  await waitFor(() => expect(save(dialog, "Add").disabled).toBe(false));
  fireEvent.click(save(dialog, "Add"));
  await waitFor(() => expect(post).toHaveBeenCalled());
  expect(bodyOf(post)).toMatchObject({
    content_quantity: "20",
    content_unit: "pcs",
  });
});

test("a card without fields has a similar one too, under the prices and over the pinned Edit on a phone", async () => {
  stub([]);
  const post = writes("POST");
  renderAt("/orgs/o1/catalogue/p1", flags);
  await screen.findByRole("heading", { name: "Huila 250 g" });
  const [desktop, phone] = screen.getAllByRole("button", {
    name: "Create a similar one",
  }) as [HTMLElement, HTMLElement];
  expect(desktop.className).toContain("max-md:hidden");
  expect(phone.className).toContain("md:hidden");
  const recipe = screen.getByRole("region", { name: "Recipe" });
  expect(
    recipe.compareDocumentPosition(phone) & Node.DOCUMENT_POSITION_FOLLOWING,
  ).toBeTruthy();
  fireEvent.click(phone);
  const dialog = await screen.findByRole("dialog", { name: "New card" });
  type(within(dialog).getByLabelText("Name"), "Huila 1 kg");
  await waitFor(() => expect(save(dialog, "Add").disabled).toBe(false));
  fireEvent.click(save(dialog, "Add"));
  await waitFor(() => expect(post).toHaveBeenCalled());
  expect(bodyOf(post)).not.toHaveProperty("fields");
});

test("a value gone meanwhile is refused, and the card is read anew", async () => {
  stub();
  vi.spyOn(client, "POST").mockImplementation((async () => ({
    error: { code: "product_fields_changed" },
    response: new Response(null, { status: 409 }),
  })) as never);
  renderAt("/orgs/o1/catalogue/p1", flags);
  await screen.findByRole("heading", { name: "Huila 250 g" });
  press("Create a similar one");
  const dialog = await screen.findByRole("dialog", { name: "New card" });
  type(within(dialog).getByLabelText("Name"), "Huila 1 kg");
  await waitFor(() => expect(save(dialog, "Add").disabled).toBe(false));
  const reads = () =>
    vi
      .mocked(client.GET)
      .mock.calls.filter(
        (call) =>
          (call as unknown[])[0] === "/v1/orgs/{org_id}/products/{product_id}",
      ).length;
  const before = reads();
  fireEvent.click(save(dialog, "Add"));
  await within(dialog).findByText(/Close the form and open it again/);
  await waitFor(() => expect(reads()).toBeGreaterThan(before));
});
