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
import { pinnedToBottom, scrollsInBlock } from "../test/block";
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

const beans = { id: "k1", name: "Beans", hidden: false, products: 3 };
const drip = { id: "k2", name: "Drip" };

const country = {
  id: "f1",
  name: "Country",
  kind: "many",
  options: ["Brazil", "Kenya", "Rwanda"],
  filled: 2,
  also_in: [drip],
};
const height = {
  id: "f2",
  name: "Grown at",
  kind: "number",
  unit: "m",
  options: [],
  least: "1100.0000",
  greatest: "12100.0000",
  filled: 1,
  also_in: [],
};

const card = {
  category: beans,
  fields: [country, height],
  products: [
    {
      id: "p1",
      name: "Blend",
      base_unit: "pcs",
      content_quantity: "250.0000",
      content_unit: "g",
      on_hand: "21.0000",
      fields: [
        {
          field_id: "f1",
          values: [
            { id: "v1", name: "Brazil" },
            { id: "v2", name: "Kenya" },
          ],
        },
        { field_id: "f2", values: [], number: "1900.0000", unit: "m" },
      ],
    },
    {
      id: "p2",
      name: "Espresso",
      base_unit: "pcs",
      content_quantity: "20.0000",
      content_unit: "pcs",
      fields: [],
    },
  ],
};

const countryDetail = {
  field: {
    id: "f1",
    name: "Country",
    kind: "many",
    categories: [{ id: "k1", name: "Beans" }, drip],
    products: 3,
  },
  options: [
    { id: "v1", name: "Brazil", products: 2 },
    { id: "v2", name: "Kenya", products: 1 },
    { id: "v3", name: "Rwanda", products: 0 },
  ],
};

const listed = [
  countryDetail.field,
  {
    id: "f3",
    name: "Region",
    kind: "one",
    categories: [drip],
    products: 0,
  },
  {
    id: "f4",
    name: "Harvest",
    kind: "number",
    unit: "year",
    categories: [],
    products: 0,
  },
  { id: "f5", name: "Taste", kind: "many", categories: [], products: 1 },
];

function stub(
  answers: Record<string, unknown> = {},
  rights = ["org.catalog.edit", "org.catalog.view"],
) {
  vi.mocked(token).mockResolvedValue("t1");
  return stubGet({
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
    "/v1/orgs/{org_id}/product-categories/{product_category_id}": card,
    "/v1/orgs/{org_id}/product-fields": listed,
    "/v1/orgs/{org_id}/product-fields/{product_field_id}": countryDetail,
    ...answers,
  });
}

/** Stubs a write: each call is answered with the next of `answers`, the last one again and again. */
function writes(
  method: "PUT" | "POST" | "DELETE",
  answers: { status: number; error?: unknown }[] = [{ status: 204 }],
) {
  let call = 0;
  return vi.spyOn(client, method).mockImplementation((async () => {
    const answer = answers[Math.min(call++, answers.length - 1)] as {
      status: number;
      error?: unknown;
    };
    return {
      data: answer.error === undefined ? {} : undefined,
      error: answer.error,
      response: new Response(null, { status: answer.status }),
    };
  }) as never);
}

const bodyOf = (spy: ReturnType<typeof writes>, call = 0) =>
  (spy.mock.calls[call]?.[1] as unknown as { body: unknown }).body;
const pathOf = (spy: ReturnType<typeof writes>, call = 0) =>
  (
    spy.mock.calls[call]?.[1] as unknown as {
      params: { path: Record<string, string> };
    }
  ).params.path;

const at = "/orgs/o1/catalogue/categories/k1";
const flags = { catalogue: true, packContents: true, categoryFields: true };

async function open(answers?: Record<string, unknown>, rights?: string[]) {
  stub(answers, rights);
  const router = renderAt(at, flags);
  await screen.findByRole("heading", { name: /Beans|Tea/ });
  return router;
}

const tables = () => screen.getAllByRole("table") as [HTMLElement, HTMLElement];

async function openField(answers?: Record<string, unknown>, rights?: string[]) {
  await open(answers, rights);
  fireEvent.click(within(tables()[0]).getByText("Country"));
  const dialog = await screen.findByRole("dialog");
  await within(dialog).findByText("Several values · Beans, Drip");
  return dialog;
}

test("the card: the fields in their order and the products with the first of them", async () => {
  const router = await open();
  const [fields, products] = tables();
  const cells = (table: HTMLElement) =>
    within(table)
      .getAllByRole("row")
      .slice(1)
      .map((row) =>
        within(row)
          .getAllByRole("cell")
          .map((c) => c.textContent),
      );
  expect(cells(fields)).toEqual([
    [
      "",
      "Country",
      "Several values",
      "Brazil, Kenya, Rwanda",
      "2 of 2",
      "Drip",
      "",
    ],
    ["", "Grown at", "Number, m", "1100 – 12,100", "1 of 2", "—", ""],
  ]);
  expect(cells(products)).toEqual([
    ["BlendBrazil, Kenya · 1900 m", "250 g", "21 pcs", ""],
    ["EspressoBeans", "20 pcs", "—", ""],
  ]);
  await scrollsInBlock(fields);
  await scrollsInBlock(products);
  const phone = screen
    .getAllByRole("button", { name: "Edit" })
    .find((b) => b.closest('[class*="fixed"]') !== null);
  pinnedToBottom(phone as HTMLElement);

  fireEvent.click(within(products).getByText("Blend"));
  expect(router.state.location.pathname).toBe("/orgs/o1/catalogue/p1");
});

test("with catalog.view alone it is read and not changed", async () => {
  const dialog = await openField({}, ["org.catalog.view"]);
  for (const name of [/^Move/, "Edit", "Hide", "Add a field", /Rename/]) {
    expect(screen.queryByRole("button", { name })).toBeNull();
  }
  for (const name of [/Take off/, /Delete/, "Add a value"]) {
    expect(within(dialog).queryByRole("button", { name })).toBeNull();
  }
  fireEvent.click(within(dialog).getByRole("button", { name: "Done" }));
  expect(screen.queryByRole("dialog")).toBeNull();
});

test("Edit renames the category, and Hide hides it", async () => {
  await open();
  const put = writes("PUT", [{ status: 200 }]);
  fireEvent.click(
    screen.getAllByRole("button", { name: "Edit" })[0] as HTMLElement,
  );
  const dialog = screen.getByRole("dialog", { name: "Change the category" });
  fireEvent.change(within(dialog).getByLabelText("Name"), {
    target: { value: "Coffee" },
  });
  fireEvent.click(within(dialog).getByRole("button", { name: "Save" }));
  await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  expect(bodyOf(put)).toEqual({ name: "Coffee", hidden: false });
  fireEvent.click(
    screen.getAllByRole("button", { name: "Hide" })[0] as HTMLElement,
  );
  await waitFor(() => expect(put).toHaveBeenCalledTimes(2));
  expect(bodyOf(put, 1)).toEqual({ name: "Beans", hidden: true });
});

const openCounts =
  "/v1/orgs/{org_id}/product-categories/{product_category_id}/open-counts";

test("a category being counted is not offered to be deleted: the dialog says where and on which day", async () => {
  await open({
    "/v1/orgs/{org_id}/product-categories/{product_category_id}": {
      category: { ...beans, products: 0 },
      fields: [],
      products: [],
    },
    [openCounts]: [
      {
        id: "c1",
        point_id: "m1",
        point_name: "Gedimino 12",
        day: "2027-01-02",
      },
    ],
  });
  fireEvent.click(
    screen.getAllByRole("button", { name: "Delete" })[0] as HTMLElement,
  );
  const dialog = await screen.findByRole("dialog", {
    name: "Beans is being counted",
  });
  within(dialog).getByText("The count of Gedimino 12");
  within(dialog).getByText("2 Jan 2027");
  expect(within(dialog).queryByRole("button", { name: "Delete" })).toBeNull();
});

test("a hidden category with no products offers Delete beside Show again, and a count opened meanwhile is listed", async () => {
  await open({
    "/v1/orgs/{org_id}/product-categories/{product_category_id}": {
      category: { ...beans, hidden: true, products: 0 },
      fields: [],
      products: [],
    },
    [openCounts]: [],
  });
  expect(screen.getAllByRole("button", { name: "Show again" })).toHaveLength(2);
  writes("DELETE", [
    {
      status: 409,
      error: {
        code: "product_category_counted",
        params: {
          counts: [
            {
              id: "c1",
              point_id: "m1",
              point_name: "Gedimino 12",
              day: "2027-01-02",
            },
          ],
        },
      },
    },
  ]);
  fireEvent.click(
    screen.getAllByRole("button", { name: "Delete" })[0] as HTMLElement,
  );
  fireEvent.click(
    await within(screen.getByRole("dialog")).findByRole("button", {
      name: "Delete",
    }),
  );
  const dialog = await screen.findByRole("dialog", {
    name: "Beans is being counted",
  });
  within(dialog).getByText("The count of Gedimino 12");
  expect(within(dialog).queryByRole("button", { name: "Delete" })).toBeNull();
});

test("a category with no products is deleted, once it is confirmed", async () => {
  const router = await open({
    "/v1/orgs/{org_id}/product-categories/{product_category_id}": {
      category: { ...beans, products: 0 },
      fields: [],
      products: [],
    },
    [openCounts]: [],
  });
  screen.getByText("No fields yet");
  screen.getByText("No products in this category");
  expect(screen.queryByRole("button", { name: "Hide" })).toBeNull();
  const del = writes("DELETE");
  fireEvent.click(
    screen.getAllByRole("button", { name: "Delete" })[0] as HTMLElement,
  );
  expect(del).not.toHaveBeenCalled();
  fireEvent.click(
    await within(screen.getByRole("dialog")).findByRole("button", {
      name: "Delete",
    }),
  );
  await waitFor(() =>
    expect(router.state.location.pathname).toBe(
      "/orgs/o1/catalogue/categories",
    ),
  );
});

test("a field is dragged by its handle, and moved with the arrow keys", async () => {
  await open();
  const put = writes("PUT");
  const [fields] = tables();
  const rows = within(fields).getAllByRole("row").slice(1);
  rows.forEach((row, i) => {
    row.getBoundingClientRect = () =>
      ({ top: i * 50, bottom: i * 50 + 50 }) as DOMRect;
  });
  const grip = within(fields).getByRole("button", { name: /^Move Country/ });
  fireEvent.pointerDown(grip, { button: 0, clientY: 20 });
  fireEvent.pointerMove(window, { clientY: 90 });
  const names = () =>
    within(fields)
      .getAllByRole("button", { name: /^Move/ })
      .map((b) => b.getAttribute("aria-label")?.split(":")[0]);
  await waitFor(() =>
    expect(names()).toEqual(["Move Grown at", "Move Country"]),
  );
  expect(put).not.toHaveBeenCalled();
  fireEvent.pointerUp(window, { clientY: 90 });
  await waitFor(() => expect(put).toHaveBeenCalledTimes(1));
  expect(bodyOf(put)).toEqual({ field_ids: ["f2", "f1"] });
  // The answer of the stub is as before, so the rows are back.
  await waitFor(() =>
    expect(names()).toEqual(["Move Country", "Move Grown at"]),
  );

  fireEvent.keyDown(
    within(fields).getByRole("button", { name: /^Move Grown/ }),
    {
      key: "ArrowUp",
    },
  );
  await waitFor(() => expect(put).toHaveBeenCalledTimes(2));
  expect(bodyOf(put, 1)).toEqual({ field_ids: ["f2", "f1"] });
  expect(screen.queryByRole("dialog")).toBeNull();
});

test("Add a field: those the category has not, and Delete for one of no category and no value", async () => {
  await open();
  const put = writes("PUT");
  const del = writes("DELETE");
  fireEvent.click(
    screen.getAllByRole("button", { name: "Add a field" })[0] as HTMLElement,
  );
  const dialog = screen.getByRole("dialog", { name: "Add a field" });
  const list = await within(dialog).findByRole("list");
  expect(
    within(list)
      .getAllByRole("listitem")
      .map((li) => li.textContent),
  ).toEqual([
    "RegionOne value · DripAdd",
    "HarvestNumber, year · in no categoryDeleteAdd",
    "TasteSeveral values · in no categoryAdd",
  ]);
  fireEvent.click(within(list).getByRole("button", { name: "Add Region" }));
  await waitFor(() => expect(put).toHaveBeenCalledTimes(1));
  expect(pathOf(put)).toEqual({
    org_id: "o1",
    product_category_id: "k1",
    product_field_id: "f3",
  });
  const gone = within(list).getByRole("button", { name: "Delete Harvest" });
  await waitFor(() => expect(gone).toHaveProperty("disabled", false));
  fireEvent.click(gone);
  expect(del).not.toHaveBeenCalled();
  fireEvent.click(
    within(screen.getByRole("dialog", { name: "Delete Harvest?" })).getByRole(
      "button",
      { name: "Delete" },
    ),
  );
  await waitFor(() => expect(del).toHaveBeenCalledTimes(1));
  expect(pathOf(del).product_field_id).toBe("f4");
});

test("Add a field: a new number with its unit", async () => {
  await open();
  const post = writes("POST", [{ status: 201 }]);
  fireEvent.click(
    screen.getAllByRole("button", { name: "Add a field" })[0] as HTMLElement,
  );
  const dialog = screen.getByRole("dialog", { name: "Add a field" });
  within(dialog).getByText("The kind does not change afterwards");
  expect(within(dialog).queryByLabelText("Unit")).toBeNull();
  fireEvent.change(within(dialog).getByLabelText("Name"), {
    target: { value: "Score" },
  });
  fireEvent.click(within(dialog).getByRole("radio", { name: "Number" }));
  fireEvent.change(within(dialog).getByLabelText("Unit"), {
    target: { value: "points" },
  });
  fireEvent.click(within(dialog).getByRole("button", { name: "Add" }));
  await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  expect(bodyOf(post)).toEqual({
    name: "Score",
    kind: "number",
    unit: "points",
    category_id: "k1",
  });
});

test("a field: its values with how many products have each, one entered and one deleted", async () => {
  const dialog = await openField();
  expect(
    within(within(dialog).getByRole("list"))
      .getAllByRole("listitem")
      .map((li) => li.textContent),
  ).toEqual([
    "Brazil2 productsDeleteRename",
    "Kenya1 productDeleteRename",
    "RwandaNobody has itDeleteRename",
  ]);
  // Three products have a value, so the field itself is only taken off.
  expect(within(dialog).queryByRole("button", { name: "Delete" })).toBeNull();

  const post = writes("POST", [{ status: 201 }]);
  fireEvent.click(within(dialog).getByRole("button", { name: "Add a value" }));
  fireEvent.change(within(dialog).getByLabelText("New value"), {
    target: { value: "Peru" },
  });
  fireEvent.click(within(dialog).getByRole("button", { name: "Add" }));
  await waitFor(() =>
    expect(within(dialog).queryByLabelText("New value")).toBeNull(),
  );
  expect(bodyOf(post)).toEqual({ name: "Peru" });

  const del = writes("DELETE", [{ status: 200 }]);
  const gone = within(dialog).getByRole("button", { name: "Delete Rwanda" });
  await waitFor(() => expect(gone).toHaveProperty("disabled", false));
  // Nobody has it: no question.
  fireEvent.click(gone);
  await waitFor(() => expect(del).toHaveBeenCalledTimes(1));
  expect(pathOf(del).product_field_option_id).toBe("v3");
  expect(screen.queryByRole("dialog", { name: "Delete Rwanda?" })).toBeNull();
});

/** Presses Delete of a value and answers the question it opens. */
async function askDelete(dialog: HTMLElement, name: string, word = "Delete") {
  const press = within(dialog).getByRole("button", { name: `${word} ${name}` });
  await waitFor(() => expect(press).toHaveProperty("disabled", false));
  fireEvent.click(press);
  return screen.findByRole("dialog", { name: `${word} ${name}?` });
}

test("a value that products have is deleted after saying from how many it is taken off", async () => {
  const dialog = await openField();
  const del = writes("DELETE", [{ status: 200 }]);
  within(await askDelete(dialog, "Kenya")).getByText(
    "Kenya is taken off 1 product. The other values stay.",
  );
  fireEvent.click(screen.getByRole("button", { name: "Cancel" }));
  const ask = await askDelete(dialog, "Brazil");
  within(ask).getByText(
    "Brazil is taken off 2 products. The other values stay.",
  );
  const yes = within(ask).getByRole("button", { name: "Delete" });
  await waitFor(() => expect(yes).toHaveProperty("disabled", false));
  expect(del).not.toHaveBeenCalled();
  const get = vi.mocked(client.GET);
  const reads = get.mock.calls.length;
  fireEvent.click(yes);
  await waitFor(() => expect(del).toHaveBeenCalledTimes(1));
  expect(pathOf(del).product_field_option_id).toBe("v1");
  await waitFor(() =>
    expect(screen.queryByRole("dialog", { name: "Delete Brazil?" })).toBeNull(),
  );
  // The window and the card of the category are read again.
  await waitFor(() => {
    const again = (get.mock.calls as unknown[][])
      .slice(reads)
      .map(([path]) => String(path));
    expect(again).toContain(
      "/v1/orgs/{org_id}/product-fields/{product_field_id}",
    );
    expect(again).toContain(
      "/v1/orgs/{org_id}/product-categories/{product_category_id}",
    );
  });
});

test("a value given to a product while the window is open is asked about", async () => {
  const dialog = await openField();
  const del = writes("DELETE", [{ status: 200 }]);
  stub({
    "/v1/orgs/{org_id}/product-fields/{product_field_id}": {
      ...countryDetail,
      options: [{ id: "v3", name: "Rwanda", products: 1 }],
    },
  });
  within(await askDelete(dialog, "Rwanda")).getByText(
    "Rwanda is taken off 1 product. The other values stay.",
  );
  expect(del).not.toHaveBeenCalled();
});

test("a value of a field of one value leaves the field of its products empty", async () => {
  await open({
    "/v1/orgs/{org_id}/product-fields/{product_field_id}": {
      ...countryDetail,
      field: { ...countryDetail.field, kind: "one" },
    },
  });
  fireEvent.click(within(tables()[0]).getByText("Country"));
  const dialog = await screen.findByRole("dialog");
  await within(dialog).findByText("One value · Beans, Drip");
  within(await askDelete(dialog, "Brazil")).getByText(
    "Brazil is taken off 2 products. Their Country is left empty.",
  );
});

test.each([
  [
    1,
    "one",
    "«Brazil» убирается у 1 продукта. Поле «Country» останется пустым.",
  ],
  [
    2,
    "many",
    "«Brazil» убирается у 2 продуктов. Остальные значения сохранятся.",
  ],
  [
    5,
    "one",
    "«Brazil» убирается у 5 продуктов. Поле «Country» останется пустым.",
  ],
  [
    21,
    "many",
    "«Brazil» убирается у 21 продукта. Остальные значения сохранятся.",
  ],
])(
  "deleting a value of %i products in Russian, %s",
  async (products, kind, text) => {
    window.localStorage.setItem("crew.language", "ru");
    await open({
      "/v1/orgs/{org_id}/product-fields/{product_field_id}": {
        field: { ...countryDetail.field, kind },
        options: [{ id: "v1", name: "Brazil", products }],
      },
    });
    fireEvent.click(within(tables()[0]).getByText("Country"));
    const dialog = await screen.findByRole("dialog");
    await within(dialog).findByText("Brazil");
    within(await askDelete(dialog, "Brazil", "Удалить")).getByText(text);
  },
);

test("a value renamed to one that exists says how many products change before it becomes it", async () => {
  const dialog = await openField();
  const put = writes("PUT", [
    {
      status: 409,
      error: {
        code: "product_field_option_exists",
        params: { name: "Kenya", products: 2 },
      },
    },
    { status: 200 },
  ]);
  fireEvent.click(
    within(dialog).getByRole("button", { name: "Rename Brazil" }),
  );
  fireEvent.change(within(dialog).getByLabelText("New name for Brazil"), {
    target: { value: "KENYA" },
  });
  fireEvent.click(within(dialog).getByRole("button", { name: "Save" }));
  const ask = await screen.findByRole("dialog", {
    name: "“Brazil” becomes “Kenya”?",
  });
  within(ask).getByText(
    "The value exists. 2 products change: they get “Kenya”.",
  );
  expect(bodyOf(put)).toEqual({ name: "KENYA", merge: false });
  const yes = within(ask).getByRole("button", { name: "Make it one value" });
  await waitFor(() => expect(yes).toHaveProperty("disabled", false));
  fireEvent.click(yes);
  await waitFor(() => expect(put).toHaveBeenCalledTimes(2));
  expect(bodyOf(put, 1)).toEqual({ name: "KENYA", merge: true });
  await waitFor(() =>
    expect(within(dialog).queryByLabelText("New name for Brazil")).toBeNull(),
  );
});

test("Take off says that the values are kept", async () => {
  const dialog = await openField();
  const del = writes("DELETE");
  fireEvent.click(
    within(dialog).getByRole("button", { name: "Take off Beans" }),
  );
  const ask = screen.getByRole("dialog", { name: "Take Country off Beans?" });
  within(ask).getByText(/values of its products are kept/);
  fireEvent.click(within(ask).getByRole("button", { name: "Take off" }));
  await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  expect(del.mock.calls[0]?.[0]).toBe(
    "/v1/orgs/{org_id}/product-categories/{product_category_id}/fields/{product_field_id}",
  );
});

test("a field no product has a value of is deleted, naming every category", async () => {
  const dialog = await openField({
    "/v1/orgs/{org_id}/product-fields/{product_field_id}": {
      field: { ...countryDetail.field, products: 0 },
      options: [],
    },
  });
  within(dialog).getByText("No values yet");
  const del = writes("DELETE");
  fireEvent.click(within(dialog).getByRole("button", { name: "Delete" }));
  const ask = screen.getByRole("dialog", { name: "Delete Country?" });
  within(ask).getByText(/every category that has it: Beans, Drip\./);
  fireEvent.click(within(ask).getByRole("button", { name: "Delete" }));
  await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  expect(del.mock.calls[0]?.[0]).toBe(
    "/v1/orgs/{org_id}/product-fields/{product_field_id}",
  );
});

test("a number shows its least and its greatest, and the field is renamed", async () => {
  await open({
    "/v1/orgs/{org_id}/product-fields/{product_field_id}": {
      field: {
        id: "f2",
        name: "Grown at",
        kind: "number",
        unit: "m",
        categories: [{ id: "k1", name: "Beans" }],
        products: 2,
      },
      options: [],
      least: "1100.0000",
      greatest: "12100.5000",
    },
  });
  fireEvent.click(within(tables()[0]).getByText("Grown at"));
  const dialog = await screen.findByRole("dialog");
  await within(dialog).findByText("1100 m");
  within(dialog).getByText("12,100.5 m");
  expect(
    within(dialog).queryByRole("button", { name: "Add a value" }),
  ).toBeNull();
  const put = writes("PUT", [{ status: 200 }]);
  fireEvent.click(within(dialog).getByRole("button", { name: "Rename" }));
  fireEvent.change(within(dialog).getByLabelText("New name"), {
    target: { value: "Altitude" },
  });
  fireEvent.click(within(dialog).getByRole("button", { name: "Save" }));
  await waitFor(() => expect(put).toHaveBeenCalledTimes(1));
  expect(bodyOf(put)).toEqual({ name: "Altitude" });
});

test("in Russian", async () => {
  window.localStorage.setItem("crew.language", "ru");
  await open();
  screen.getByText("Все необязательны. Перетащите, чтобы изменить порядок");
  screen.getByText("2 из 2", { selector: "td" });
});

test("with the flag off the address shows nothing", async () => {
  const get = stub();
  renderAt(at, { catalogue: true });
  await waitFor(() => expect(get).toHaveBeenCalled());
  expect(screen.queryByRole("heading", { name: "Beans" })).toBeNull();
});

test("a refusal goes once the next change is made", async () => {
  const dialog = await openField();
  writes("DELETE", [{ status: 404, error: { code: "not_found" } }]);
  writes("POST", [{ status: 201 }]);
  fireEvent.click(
    within(dialog).getByRole("button", { name: "Take off Beans" }),
  );
  fireEvent.click(screen.getByRole("button", { name: "Take off" }));
  await within(dialog).findByText(
    "It was not found. It may have been removed.",
  );
  const add = within(dialog).getByRole("button", { name: "Add a value" });
  await waitFor(() => expect(add).toHaveProperty("disabled", false));
  fireEvent.click(add);
  fireEvent.change(within(dialog).getByLabelText("New value"), {
    target: { value: "Peru" },
  });
  fireEvent.click(within(dialog).getByRole("button", { name: "Add" }));
  await waitFor(() =>
    expect(within(dialog).queryByText(/It was not found/)).toBeNull(),
  );
});
