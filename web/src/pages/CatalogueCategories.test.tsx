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
import { keepsPlace, pinnedOnPhone, pinnedToBottom } from "../test/block";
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

const field = (name: string) => ({ id: name, name, kind: "one", options: [] });
const beans = {
  id: "k2",
  name: "Coffee beans",
  hidden: false,
  products: 5,
  fields: ["Roaster", "Country", "Processing", "Roast"].map(field),
};
const list = [
  { id: "k1", name: "Bakery", hidden: false, products: 1, fields: [] },
  beans,
  {
    id: "k3",
    name: "Tea",
    hidden: false,
    products: 0,
    fields: [field("Harvest")],
  },
  { id: "k4", name: "Old", hidden: true, products: 2, fields: [] },
];

const at = "/orgs/o1/catalogue/categories";
const TAKEN = "The catalogue already has a category with this name.";

function open(
  address = at,
  {
    categories = list as unknown[],
    rights = ["org.catalog.edit", "org.catalog.view"],
  } = {},
) {
  vi.mocked(token).mockResolvedValue("t1");
  stubGet({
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
    "/v1/orgs/{org_id}/product-categories": categories,
    "/v1/orgs/{org_id}/product-categories/{product_category_id}": {
      category: { ...beans, products: 0 },
      fields: [],
      products: [],
    },
    "/v1/orgs/{org_id}/product-categories/{product_category_id}/open-counts":
      [],
  });
  return renderAt(address, { catalogue: true, categoryFields: true });
}

const rows = async () =>
  within(await screen.findByRole("table"))
    .getAllByRole("row")
    .slice(1)
    .map((row) =>
      within(row)
        .getAllByRole("cell")
        .map((cell) => cell.textContent),
    );
const searchBox = () => screen.getByRole("textbox", { name: "Search by name" });

test("the list: the name, the fields in their order and how many cards, and a row opens the card", async () => {
  const router = open();
  expect(await rows()).toEqual([
    ["Bakery", "—", "1", ""],
    ["Coffee beans", "Roaster, Country, Processing, Roast", "5", ""],
    ["Tea", "Harvest", "0", ""],
  ]);
  screen.getByText("3 categories");
  const tabs = screen.getByRole("navigation", { name: "Catalogue" });
  const tab = (name: string) => within(tabs).getByRole("link", { name });
  expect(tab("Categories").getAttribute("aria-current")).toBe("page");
  expect(tab("Cards").getAttribute("aria-current")).toBeNull();
  // On a phone the first three fields and how many more.
  const phone = screen.getByRole("list", { name: "Categories" });
  within(phone).getByText("Roaster, Country, Processing +1");
  within(phone).getByText("No fields");
  within(phone).getByText("5 cards");
  within(phone).getByText("1 card");
  within(phone).getByText("0 cards");
  pinnedOnPhone(searchBox());
  // Nothing is changed in the list.
  for (const name of ["Rename", "Hide", "Show again", "Delete"]) {
    expect(screen.queryByRole("button", { name })).toBeNull();
  }

  fireEvent.click(
    within(phone).getByRole("button", { name: "Open Coffee beans" }),
  );
  await waitFor(() => expect(router.state.location.pathname).toBe(`${at}/k2`));
});

test("the search and Show only hidden stand in the address, and the link over the card keeps them", async () => {
  const router = open();
  await screen.findByRole("table");
  fireEvent.change(searchBox(), { target: { value: " COFFEE" } });
  expect(await rows()).toHaveLength(1);
  screen.getByText("1 of 3 categories");
  await waitFor(() =>
    expect(router.state.location.search).toBe("?search=+COFFEE"),
  );
  fireEvent.click(within(screen.getByRole("table")).getByText("Coffee beans"));
  await screen.findByRole("heading", { name: "Coffee beans" });
  fireEvent.click(
    within(screen.getByRole("main")).getByRole("link", { name: "Categories" }),
  );
  await waitFor(() => expect(router.state.location.pathname).toBe(at));
  expect(router.state.location.search).toBe("?search=+COFFEE");
  expect(await rows()).toHaveLength(1);

  fireEvent.change(searchBox(), { target: { value: "milk" } });
  await screen.findByText("No categories match");
  fireEvent.change(searchBox(), { target: { value: "" } });
  const toggles = screen.getAllByRole("switch", { name: "Show only hidden" });
  expect(toggles).toHaveLength(2);
  fireEvent.click(toggles[0] as HTMLElement);
  await waitFor(async () =>
    expect(await rows()).toEqual([["Old", "—", "2", ""]]),
  );
  await waitFor(() =>
    expect(router.state.location.search).toBe("?hidden=true"),
  );
});

test("deleting a category leads back to the list as it was left", async () => {
  const router = open(`${at}?search=coffee`);
  fireEvent.click(
    within(await screen.findByRole("table")).getByText("Coffee beans"),
  );
  await screen.findByRole("heading", { name: "Coffee beans" });
  vi.spyOn(client, "DELETE").mockImplementation((async () => ({
    response: new Response(null, { status: 204 }),
  })) as never);
  fireEvent.click(
    screen.getAllByRole("button", { name: "Delete" })[0] as HTMLElement,
  );
  fireEvent.click(
    await within(screen.getByRole("dialog")).findByRole("button", {
      name: "Delete",
    }),
  );
  await waitFor(() => expect(router.state.location.pathname).toBe(at));
  expect(router.state.location.search).toBe("?search=coffee");
});

test("the list scrolls inside its block and keeps the place in it", async () => {
  const router = open();
  await keepsPlace(
    router,
    () => screen.findByRole("table"),
    async (table) => {
      fireEvent.click(within(table).getByText("Coffee beans"));
      await screen.findByRole("heading", { name: "Coffee beans" });
    },
  );
});

test("with nothing hidden the list says so, a title alone", async () => {
  open(`${at}?hidden=true`, { categories: [beans] });
  const title = await screen.findByText("Nothing hidden");
  expect(title.parentElement?.textContent).toBe("Nothing hidden");
});

test("while there is no category the list offers to add one to whoever may", async () => {
  open(at, { categories: [] });
  const title = await screen.findByText("There are no categories yet");
  within(title.parentElement as HTMLElement).getByRole("button", {
    name: "Add a category",
  });
  cleanup();
  open(at, { categories: [], rights: ["org.catalog.view"] });
  await screen.findByText("There are no categories yet");
  expect(screen.queryByRole("button", { name: "Add a category" })).toBeNull();
});

test("without org.catalog.edit there is no Add a category", async () => {
  open(at, { rights: ["org.catalog.view"] });
  await screen.findByRole("table");
  expect(screen.queryByRole("button", { name: "Add a category" })).toBeNull();
});

test("Add a category: a refused name is said in the window, and the card of the new one opens", async () => {
  const router = open();
  await screen.findByRole("table");
  const answers = [
    { error: { code: "product_category_name_taken" }, status: 409 },
    { data: { ...beans, id: "k9" }, status: 201 },
  ];
  const post = vi.spyOn(client, "POST").mockImplementation((async () => {
    const { status, ...answer } = answers.shift() as { status: number };
    return { ...answer, response: new Response(null, { status }) };
  }) as never);
  const buttons = screen.getAllByRole("button", { name: "Add a category" });
  expect(buttons).toHaveLength(2);
  pinnedToBottom(buttons[1] as HTMLElement);
  fireEvent.click(buttons[0] as HTMLElement);

  const dialog = screen.getByRole("dialog", { name: "Add a category" });
  const add = within(dialog).getByRole("button", { name: "Add" });
  expect(add).toHaveProperty("disabled", true);
  const name = within(dialog).getByLabelText("Name");
  expect(document.activeElement).toBe(name);
  fireEvent.change(name, { target: { value: "Tea" } });
  fireEvent.click(add);
  await within(dialog).findByText(TAKEN);
  expect(router.state.location.pathname).toBe(at);

  fireEvent.change(name, { target: { value: "Seasonal " } });
  expect(within(dialog).queryByText(TAKEN)).toBeNull();
  fireEvent.click(add);
  await waitFor(() => expect(router.state.location.pathname).toBe(`${at}/k9`));
  expect(post).toHaveBeenLastCalledWith(
    "/v1/orgs/{org_id}/product-categories",
    { params: { path: { org_id: "o1" } }, body: { name: "Seasonal" } },
  );
  expect(screen.queryByRole("dialog")).toBeNull();
});

test("in Russian", async () => {
  window.localStorage.setItem("crew.language", "ru");
  open(`${at}?hidden=true`, { categories: [beans] });
  await screen.findByText("Скрытых нет");
  const tabs = screen.getByRole("navigation", { name: "Каталог" });
  within(tabs).getByRole("link", { name: "Карточки" });
  within(tabs).getByRole("link", { name: "Категории" });
});
