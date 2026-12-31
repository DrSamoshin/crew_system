import {
  cleanup,
  fireEvent,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { afterEach, beforeEach, expect, test, vi } from "vitest";

import { client } from "../lib/client";
import { STORAGE_KEY } from "../lib/language";
import { token } from "../lib/session";
import { renderAt, stubGet } from "../test/render";

// VAT of the sales of a product in the form of its card (the vat feature, #1321). See
// docs/operations/economics/point-economics.md#vat.

vi.mock("../lib/session", () => ({
  token: vi.fn(),
  signOut: vi.fn(),
  userId: vi.fn(),
}));

beforeEach(() => {
  vi.useFakeTimers({ toFake: ["Date"] });
  vi.setSystemTime(new Date("2026-12-15T12:00:00Z"));
});

afterEach(() => {
  vi.useRealTimers();
  cleanup();
  window.localStorage.clear();
  vi.restoreAllMocks();
});

// Paid from a month to come only.
const toCome = [{ id: "v1", month: "2027-01", pays: true, rate: "21.00" }];
const LABEL = "VAT of its sales";

async function open(
  button: string,
  { rate, vat = toCome as object[], on = true, product = true } = {} as {
    rate?: string;
    vat?: object[];
    on?: boolean;
    product?: boolean;
  },
) {
  vi.mocked(token).mockResolvedValue("t1");
  const get = stubGet({
    "/v1/me/organisations": {
      platform: false,
      organisations: [
        { id: "o1", name: "Org", active: true, employee: true, roles: [] },
      ],
    },
    "/v1/orgs/{org_id}/me/access": {
      employee_id: "e1",
      rights: ["org.catalog.edit", "org.catalog.view"].map((right) => ({
        right,
        via_platform_role: false,
      })),
      points: [],
    },
    "/v1/orgs/{org_id}/product-categories": [
      { id: "k1", name: "Drinks", hidden: false, products: 1 },
    ],
    "/v1/orgs/{org_id}/product-categories/{product_category_id}/fields": [],
    "/v1/orgs/{org_id}/products/{product_id}": {
      product: {
        id: "p1",
        name: "Cola",
        category_id: "k1",
        category_name: "Drinks",
        base_unit: "pcs",
        ingredient: true,
        product,
        hidden: false,
        points_sold: 1,
        ...(rate !== undefined && { vat_rate: rate }),
      },
      on_hand: "4.0000",
      on_hand_points: 1,
      goes_into: [],
      sale: "itself",
      points: [],
      fields: [],
    },
    "/v1/orgs/{org_id}/vat": vat,
  });
  renderAt("/orgs/o1/catalogue/p1", {
    catalogue: true,
    categoryFields: true,
    vat: on,
  });
  await screen.findByRole("heading", { name: "Cola" });
  fireEvent.click(
    screen.getAllByRole("button", { name: button })[0] as HTMLElement,
  );
  if (button === "Hide") {
    return { get, dialog: document.body };
  }
  return { get, dialog: await screen.findByRole("dialog") };
}

function writes(method: "PUT" | "POST") {
  return vi.spyOn(client, method).mockImplementation((async () => ({
    data: { id: "p9" },
    response: new Response(),
  })) as never);
}

const rateField = (dialog: HTMLElement) =>
  within(dialog).findByLabelText<HTMLInputElement>(LABEL);

/** Saves the form and answers the rate it sent. */
async function sent(
  dialog: HTMLElement,
  spy: ReturnType<typeof writes>,
  button = "Save",
) {
  const save = within(dialog).getByRole<HTMLButtonElement>("button", {
    name: button,
  });
  await waitFor(() => expect(save.disabled).toBe(false));
  fireEvent.click(save);
  await waitFor(() => expect(spy).toHaveBeenCalled());
  return (
    spy.mock.calls[0]?.[1] as unknown as { body: Record<string, unknown> }
  ).body.vat_rate;
}

test("the field holds the organisation's rate, even of a month to come, and unchanged it follows it", async () => {
  const { dialog } = await open("Edit");
  const put = writes("PUT");
  const field = await rateField(dialog);
  expect(field.value).toBe("21%");
  within(dialog).getByText("The rate of the organisation until it is changed");
  within(dialog).getByText(/^0% means no VAT/);
  expect(await sent(dialog, put)).toBeUndefined();
});

test("a rate typed over it is the product's own; typed back or emptied it follows again", async () => {
  for (const [typed, want] of [
    ["9,5", "9.5"],
    ["0", "0"],
    ["21", undefined],
    ["", undefined],
  ] as const) {
    const { dialog } = await open("Edit", { rate: "9.00" });
    const put = writes("PUT");
    const field = await rateField(dialog);
    expect(field.value).toBe("9%");
    fireEvent.change(field, { target: { value: "101" } });
    within(dialog).getByText("0 to 100, up to 2 decimals");
    expect(
      within(dialog).getByRole<HTMLButtonElement>("button", { name: "Save" })
        .disabled,
    ).toBe(true);
    fireEvent.change(field, { target: { value: typed } });
    expect(await sent(dialog, put), typed).toBe(want);
    cleanup();
    vi.restoreAllMocks();
  }
});

test("only a product has the field", async () => {
  const { dialog } = await open("Edit", { product: false });
  await within(dialog).findByLabelText("Name");
  expect(within(dialog).queryByLabelText(LABEL)).toBeNull();
  fireEvent.click(within(dialog).getByRole("checkbox", { name: /^Product/ }));
  expect((await rateField(dialog)).value).toBe("21%");
});

test("a similar card copies the rate, one that follows the organisation's staying so", async () => {
  for (const [rate, value, want] of [
    ["9.00", "9%", "9"],
    [undefined, "21%", undefined],
  ] as const) {
    const { dialog } = await open("Create a similar one", {
      ...(rate !== undefined && { rate }),
    });
    const post = writes("POST");
    expect((await rateField(dialog)).value).toBe(value);
    fireEvent.change(within(dialog).getByLabelText("Name"), {
      target: { value: "Cola, 1 l" },
    });
    expect(await sent(dialog, post, "Add")).toBe(want);
    cleanup();
    vi.restoreAllMocks();
  }
});

test("without VAT set there is no field, and what the card has is kept", async () => {
  const { dialog } = await open("Edit", { rate: "9.00", vat: [] });
  const put = writes("PUT");
  await within(dialog).findByLabelText("Name");
  expect(within(dialog).queryByLabelText(LABEL)).toBeNull();
  expect(await sent(dialog, put)).toBe("9");
  cleanup();
  vi.restoreAllMocks();

  const off = await open("Edit", { on: false });
  await within(off.dialog).findByLabelText("Name");
  expect(within(off.dialog).queryByLabelText(LABEL)).toBeNull();
  expect(off.get).not.toHaveBeenCalledWith(
    "/v1/orgs/{org_id}/vat",
    expect.anything(),
  );
});

test("hiding a card keeps its rate", async () => {
  const put = writes("PUT");
  await open("Hide", { rate: "9.00" });
  await waitFor(() => expect(put).toHaveBeenCalled());
  expect(
    (put.mock.calls[0]?.[1] as unknown as { body: Record<string, unknown> })
      .body,
  ).toMatchObject({ hidden: true, vat_rate: "9.00" });
});

test("the field is in Russian too", async () => {
  window.localStorage.setItem(STORAGE_KEY, "ru");
  const { dialog } = await open("Изменить");
  await within(dialog).findByLabelText("НДС с продаж");
  within(dialog).getByText("Ставка организации, пока её не изменили");
});
