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
import { chooseWithSearch, shown } from "../test/select";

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

const kitchen = { id: "m1", name: "Kitchen", stock: true, inventory: true };

const pack = {
  product_id: "p5",
  name: "Kenya pack",
  category_name: "Coffee",
  base_unit: "pcs",
  hidden: false,
  on_hand: "3.0000",
  reserved: "0.0000",
  available: "3.0000",
};
const grinder = {
  product_id: "p6",
  name: "Coffee main",
  category_name: "Coffee",
  base_unit: "g",
  hidden: false,
  on_hand: "420.0000",
  reserved: "0.0000",
  available: "420.0000",
};

const directory = {
  cards: [
    { id: "p5", name: "Kenya pack", category_name: "Coffee", base_unit: "pcs" },
    { id: "p6", name: "Coffee main", category_name: "Coffee", base_unit: "g" },
  ],
  points: [{ id: "m1", name: "Kitchen" }],
};

type Query = Record<string, string | undefined>;

/** What the API would say of a conversion of packs of 1000 g at 28.00 into coffee. */
function previewOf(q: Query, prices: boolean) {
  const out: Record<string, string> = {
    from_base_unit: q.from === "p5" ? "pcs" : "g",
    available: q.from === "p5" ? "3.0000" : "420.0000",
  };
  if (q.to !== undefined) {
    out.to_base_unit = q.to === "p6" ? "g" : "pcs";
  }
  const taken = q.quantity === undefined ? undefined : Number(q.quantity);
  if (q.from === "p5" && q.to === "p6" && taken !== undefined) {
    const comes = taken * 1000;
    out.comes_out = comes.toFixed(4);
    if (prices) {
      const amount = taken * 28;
      out.amount = amount.toFixed(4);
      const typed =
        q.to_quantity === undefined
          ? comes
          : Number(q.to_quantity) * (q.to_unit === "kg" ? 1000 : 1);
      out.price = ((amount * 1000) / typed).toFixed(4);
    }
  }
  return out;
}

function stub(
  rights = ["point.stock.edit", "point.prices.view"],
  prices = true,
) {
  vi.mocked(token).mockResolvedValue("t1");
  const get = stubGet({
    "/v1/me/organisations": { platform: false, organisations: [coffee] },
    "/v1/orgs/{org_id}/me/access": {
      employee_id: "e1",
      rights: [],
      points: [{ point_id: "m1", point_name: "Kitchen", rights }],
    },
    "/v1/orgs/{org_id}/stock/points": [kitchen],
    "/v1/orgs/{org_id}/stock/points/{point_id}/balances": {
      products: [pack, grinder],
    },
    "/v1/orgs/{org_id}/stock/points/{point_id}/products/{product_id}": {
      balance: pack,
      batches: [],
      movements: [],
    },
    "/v1/orgs/{org_id}/stock/directory": directory,
  });
  const base = get.getMockImplementation();
  get.mockImplementation((async (
    path: string,
    init: { params: { query: Query } },
  ) =>
    path === "/v1/orgs/{org_id}/stock/points/{point_id}/conversions/preview"
      ? {
          data: previewOf(init.params.query, prices),
          error: undefined,
          response: new Response(),
        }
      : (base as unknown as (p: string, i: unknown) => unknown)(
          path,
          init,
        )) as never);
  return get;
}

test("Convert on the balances: a pack into coffee, filled in from what is inside, and Convert and enter another", async () => {
  stub();
  const post = vi.spyOn(client, "POST").mockResolvedValue({
    data: { id: "c1" },
    error: undefined,
    response: new Response(),
  } as never);
  renderAt("/orgs/o1/points/m1/stock", { stock: true, conversion: true });
  await screen.findByRole("table");
  fireEvent.click(
    screen.getAllByRole("button", { name: "Convert" })[0] as HTMLElement,
  );
  const dialog = await screen.findByRole("dialog", { name: "Convert" });
  await chooseWithSearch(
    await within(dialog).findByLabelText("What is taken"),
    "Kenya pack",
  );
  await within(dialog).findByText("3 pcs available at Kitchen");
  fireEvent.change(within(dialog).getByLabelText("Quantity"), {
    target: { value: "1" },
  });
  await chooseWithSearch(
    within(dialog).getByLabelText("What it becomes"),
    "Coffee main",
  );
  within(dialog).getByText("Now 420 g at Kitchen");
  await waitFor(() =>
    expect(
      (within(dialog).getByLabelText("How much comes out") as HTMLInputElement)
        .value,
    ).toBe("1000"),
  );
  within(dialog).getByText("1000 g are inside one pack");
  await within(dialog).findByText(/28\.00 moves with it/);
  within(dialog).getByText(/28\.00 per kg\. Nothing is used or sold/);
  fireEvent.click(
    within(dialog).getByRole("button", { name: "Convert and enter another" }),
  );
  await waitFor(() =>
    expect(post).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/stock/points/{point_id}/conversions",
      {
        params: { path: { org_id: "o1", point_id: "m1" } },
        body: {
          from_product_id: "p5",
          from_quantity: "1",
          from_unit: "pcs",
          to_product_id: "p6",
          to_quantity: "1000",
          to_unit: "g",
        },
      },
    ),
  );
  // It stays open, emptied.
  await within(dialog).findByText("Kenya pack converted");
  expect(
    (within(dialog).getByLabelText("Quantity") as HTMLInputElement).value,
  ).toBe("");
});

test("corrected by hand, the price follows; above what is available Convert waits", async () => {
  stub();
  const post = vi.spyOn(client, "POST").mockResolvedValue({
    data: { id: "c1" },
    error: undefined,
    response: new Response(),
  } as never);
  renderAt("/orgs/o1/points/m1/stock", { stock: true, conversion: true });
  await screen.findByRole("table");
  fireEvent.click(
    screen.getAllByRole("button", { name: "Convert" })[0] as HTMLElement,
  );
  const dialog = await screen.findByRole("dialog", { name: "Convert" });
  await chooseWithSearch(
    await within(dialog).findByLabelText("What is taken"),
    "Kenya pack",
  );
  await chooseWithSearch(
    within(dialog).getByLabelText("What it becomes"),
    "Coffee main",
  );
  fireEvent.change(within(dialog).getByLabelText("Quantity"), {
    target: { value: "4" },
  });
  await within(dialog).findByText("Only 3 pcs is available");
  const submit = within(dialog).getByRole("button", { name: "Convert" });
  expect((submit as HTMLButtonElement).disabled).toBe(true);
  fireEvent.change(within(dialog).getByLabelText("Quantity"), {
    target: { value: "1" },
  });
  fireEvent.change(within(dialog).getByLabelText("How much comes out"), {
    target: { value: "900" },
  });
  await within(dialog).findByText(/31\.11 per kg/);
  fireEvent.change(within(dialog).getByLabelText("Date"), {
    target: { value: "2026-12-26" },
  });
  fireEvent.click(submit);
  await waitFor(() =>
    expect(post).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/stock/points/{point_id}/conversions",
      {
        params: { path: { org_id: "o1", point_id: "m1" } },
        body: {
          from_product_id: "p5",
          from_quantity: "1",
          from_unit: "pcs",
          to_product_id: "p6",
          to_quantity: "900",
          to_unit: "g",
          date: "2026-12-26",
        },
      },
    ),
  );
  await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
});

test("without prices.view no sum; a refusal is shown by its code", async () => {
  stub(["point.stock.edit"], false);
  vi.spyOn(client, "POST").mockResolvedValue({
    data: undefined,
    error: {
      code: "conversion_available",
      params: { products: [{ id: "p5", name: "Kenya pack", available: "2" }] },
    },
    response: new Response(null, { status: 409 }),
  } as never);
  renderAt("/orgs/o1/points/m1/stock", { stock: true, conversion: true });
  await screen.findByRole("table");
  fireEvent.click(
    screen.getAllByRole("button", { name: "Convert" })[0] as HTMLElement,
  );
  const dialog = await screen.findByRole("dialog", { name: "Convert" });
  await chooseWithSearch(
    await within(dialog).findByLabelText("What is taken"),
    "Kenya pack",
  );
  fireEvent.change(within(dialog).getByLabelText("Quantity"), {
    target: { value: "1" },
  });
  await chooseWithSearch(
    within(dialog).getByLabelText("What it becomes"),
    "Coffee main",
  );
  await waitFor(() =>
    expect(
      (within(dialog).getByLabelText("How much comes out") as HTMLInputElement)
        .value,
    ).toBe("1000"),
  );
  expect(within(dialog).queryByText(/moves with it/)).toBeNull();
  fireEvent.click(within(dialog).getByRole("button", { name: "Convert" }));
  await within(dialog).findByText(
    /Not that much is available: Kenya pack \(2\)/,
  );
});

test("opened from a product, that product is what is taken; without the feature or stock.edit there is no Convert", async () => {
  stub();
  renderAt("/orgs/o1/points/m1/stock/p5", { stock: true, conversion: true });
  await screen.findByRole("heading", { name: "Kenya pack" });
  fireEvent.click(
    screen.getAllByRole("button", { name: "Convert" })[0] as HTMLElement,
  );
  const dialog = await screen.findByRole("dialog", { name: "Convert" });
  await waitFor(() =>
    expect(shown(within(dialog).getByLabelText("What is taken"))).toBe(
      "Kenya pack",
    ),
  );
  cleanup();

  stub();
  renderAt("/orgs/o1/points/m1/stock", { stock: true });
  await screen.findByRole("table");
  expect(screen.queryByRole("button", { name: "Convert" })).toBeNull();
  cleanup();

  stub(["point.stock.view"]);
  renderAt("/orgs/o1/points/m1/stock", { stock: true, conversion: true });
  await screen.findByRole("table");
  expect(screen.queryByRole("button", { name: "Convert" })).toBeNull();
});
