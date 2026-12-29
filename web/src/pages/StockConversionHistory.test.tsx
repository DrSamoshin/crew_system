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

const kitchen = { id: "m1", name: "Kitchen", stock: true, inventory: true };

const balance = {
  product_id: "p5",
  name: "Kenya Nyeri, 1 kg",
  category_name: "Coffee",
  base_unit: "pcs",
  hidden: false,
  on_hand: "2.0000",
  reserved: "0.0000",
  available: "2.0000",
};

const into = {
  id: "c2",
  type: "converted_out",
  quantity: "-1.0000",
  occurred_on: "2026-12-27",
  entered_at: "2026-12-27T10:00:00Z",
  user_id: "u1",
  user_name: "Rasa",
  on_hand_after: "2.0000",
  conversion: {
    id: "c2",
    product_id: "p6",
    product_name: "Coffee for drinks, main",
    base_unit: "g",
    quantity: "1000.0000",
    cancellable: true,
  },
};
const cancelledOne = {
  id: "c1",
  type: "converted_out",
  quantity: "-1.0000",
  occurred_on: "2026-12-26",
  entered_at: "2026-12-26T10:00:00Z",
  user_id: "u1",
  user_name: "Rasa",
  on_hand_after: "3.0000",
  cancelled_at: "2026-12-26T11:00:00Z",
  cancelled_by: "u1",
  cancelled_by_name: "Rasa",
  conversion: {
    id: "c1",
    product_id: "p6",
    product_name: "Coffee for drinks, main",
    base_unit: "g",
    quantity: "1000.0000",
    cancellable: false,
    not_cancellable: "cancelled",
  },
};
const itsCancellation = {
  id: "c1b",
  type: "converted_out",
  quantity: "1.0000",
  occurred_on: "2026-12-26",
  entered_at: "2026-12-26T11:00:00Z",
  user_id: "u1",
  user_name: "Rasa",
  cancels_id: "c1",
  on_hand_after: "4.0000",
};

function stub(rights = ["point.stock.edit"]) {
  vi.mocked(token).mockResolvedValue("t1");
  return stubGet({
    "/v1/me/organisations": { platform: false, organisations: [coffee] },
    "/v1/orgs/{org_id}/me/access": {
      employee_id: "e1",
      rights: [],
      points: [{ point_id: "m1", point_name: "Kitchen", rights }],
    },
    "/v1/orgs/{org_id}/stock/points": [kitchen],
    "/v1/orgs/{org_id}/stock/points/{point_id}/products/{product_id}": {
      balance,
      batches: [],
      movements: [into, itsCancellation, cancelledOne],
    },
  });
}

test("a conversion stands in what came and went, with Cancel while it can be; a cancelled one as a cancelled supply", async () => {
  stub();
  const post = vi.spyOn(client, "POST").mockResolvedValue({
    data: undefined,
    error: {
      code: "conversion_gone",
      params: {
        products: [
          { id: "p6", name: "Coffee for drinks, main", available: "600" },
        ],
      },
    },
    response: new Response(null, { status: 409 }),
  } as never);
  renderAt("/orgs/o1/points/m1/stock/p5", { stock: true, conversion: true });
  const table = (await screen.findAllByRole("table")).at(-1) as HTMLElement;
  const row = within(table)
    .getByText("Converted into Coffee for drinks, main")
    .closest("tr") as HTMLElement;
  const cancelledRow = within(table)
    .getByText("Converted into Coffee for drinks, main, cancelled later")
    .closest("tr") as HTMLElement;
  within(cancelledRow).getByText(/Cancelled by Rasa/);
  within(table).getByText("Conversion cancelled");
  // Only the one that can be cancelled has Cancel.
  expect(within(table).getAllByRole("button", { name: "Cancel" })).toHaveLength(
    1,
  );
  fireEvent.click(within(row).getByRole("button", { name: "Cancel" }));
  const dialog = await screen.findByRole("dialog", {
    name: "Cancel the conversion?",
  });
  fireEvent.click(
    within(dialog).getByRole("button", { name: "Cancel the conversion" }),
  );
  await waitFor(() =>
    expect(post).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/stock/points/{point_id}/conversions/{conversion_id}/cancel",
      {
        params: {
          path: { org_id: "o1", point_id: "m1", conversion_id: "c2" },
        },
      },
    ),
  );
  // The refusal names what is in the way.
  await within(dialog).findByText(
    /What came in is not all there any more: Coffee for drinks, main \(600\)/,
  );
});

test("at what it became it reads converted from; without stock.edit there is no Cancel", async () => {
  vi.mocked(token).mockResolvedValue("t1");
  stubGet({
    "/v1/me/organisations": { platform: false, organisations: [coffee] },
    "/v1/orgs/{org_id}/me/access": {
      employee_id: "e1",
      rights: [],
      points: [
        { point_id: "m1", point_name: "Kitchen", rights: ["point.stock.view"] },
      ],
    },
    "/v1/orgs/{org_id}/stock/points": [kitchen],
    "/v1/orgs/{org_id}/stock/points/{point_id}/products/{product_id}": {
      balance: {
        ...balance,
        product_id: "p6",
        name: "Coffee for drinks, main",
        base_unit: "g",
      },
      batches: [],
      movements: [
        {
          ...into,
          id: "i2",
          type: "converted_in",
          quantity: "1000.0000",
          conversion: {
            ...into.conversion,
            product_id: "p5",
            product_name: "Kenya Nyeri, 1 kg",
            base_unit: "pcs",
            quantity: "1.0000",
          },
        },
      ],
    },
  });
  renderAt("/orgs/o1/points/m1/stock/p6", { stock: true, conversion: true });
  const table = (await screen.findAllByRole("table")).at(-1) as HTMLElement;
  within(table).getByText("Converted from Kenya Nyeri, 1 kg");
  expect(within(table).queryByRole("button", { name: "Cancel" })).toBeNull();
});

test("without the feature the screen is as today", async () => {
  stub();
  renderAt("/orgs/o1/points/m1/stock/p5", { stock: true });
  const table = (await screen.findAllByRole("table")).at(-1) as HTMLElement;
  expect(within(table).queryByText(/Converted into/)).toBeNull();
  expect(within(table).queryByRole("button", { name: "Cancel" })).toBeNull();
});
