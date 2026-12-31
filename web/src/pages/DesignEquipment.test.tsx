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
import {
  keepsPlace,
  pinnedOnPhone,
  pinsTotal,
  scrollsInBlock,
} from "../test/block";
import { renderAt } from "../test/render";
import {
  choices,
  chooseWithSearch,
  offered,
  offers,
  shown,
} from "../test/select";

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

const items = [
  {
    id: "i1",
    name: "Grinder",
    point_id: "pA",
    point_name: "Gedimino 12",
    bought_on: "2026-02-01",
    price: "2400.00",
    useful_life_months: 24,
    month_write_off: "100.00",
    left: "1400.00",
  },
  {
    id: "i2",
    name: "Delivery scooter",
    bought_on: "2026-07-01",
    price: "3000.00",
    useful_life_months: 30,
    month_write_off: "100.00",
    left: "2500.00",
  },
];

const gone = {
  id: "i3",
  name: "Old kettle",
  point_id: "pA",
  point_name: "Gedimino 12",
  bought_on: "2025-01-01",
  price: "60.00",
  useful_life_months: 12,
  month_write_off: "5.00",
  left: "0.00",
};

function stub(rights: string[], out: unknown[] = [gone]) {
  vi.mocked(token).mockResolvedValue("t1");
  return vi.spyOn(client, "GET").mockImplementation((async (
    path: string,
    init?: { params?: { query?: { out_of_use?: boolean } } },
  ) => {
    const answers: Record<string, unknown> = {
      "/v1/me/organisations": { platform: false, organisations: [coffee] },
      "/v1/orgs/{org_id}/me/access": {
        employee_id: "e1",
        rights: rights.map((right) => ({ right, via_platform_role: false })),
        points: [],
      },
      "/v1/orgs/{org_id}/equipment":
        init?.params?.query?.out_of_use === true ? out : items,
      "/v1/orgs/{org_id}/cost-points": [
        { id: "pA", name: "Gedimino 12" },
        { id: "pB", name: "Pilies 4", closes_on: "2026-12-01" },
        { id: "pC", name: "Užupio 3", closes_on: "2027-02-01" },
      ],
    };
    if (path in answers) {
      return {
        data: answers[path],
        error: undefined,
        response: new Response(),
      };
    }
    return {
      data: undefined,
      error: { code: "not_found" },
      response: new Response(null, { status: 404 }),
    };
  }) as never);
}

test("the list: name with the date bought, where, price, useful life, a month, left, and the totals", async () => {
  stub(["org.costs.view"]);
  renderAt("/orgs/o1/equipment", { costs: true, equipment: true });

  const table = await screen.findByRole("table");
  await scrollsInBlock(table);
  pinnedOnPhone(screen.getByRole("switch", { name: "Show only out of use" }));
  const row = within(table).getByText("Grinder").closest("tr") as HTMLElement;
  for (const text of [
    "Bought 1 Feb 2026",
    "Gedimino 12",
    "2400.00",
    "24 months",
    "100.00",
    "1400.00",
  ]) {
    within(row).getByText(text);
  }
  const scooter = within(table)
    .getByText("Delivery scooter")
    .closest("tr") as HTMLElement;
  within(scooter).getByText("Shared");
  const total = within(table)
    .getByRole("rowheader", { name: "Total" })
    .closest("tr") as HTMLElement;
  pinsTotal(total);
  for (const text of ["5400.00", "200.00", "3900.00"]) {
    within(total).getByText(text);
  }
  // Without costs.edit there is no Add equipment.
  expect(screen.queryByRole("button", { name: "Add equipment" })).toBeNull();
});

test("Show only out of use lists that alone with its sums; the filter keeps to a point or Shared", async () => {
  stub(["org.costs.view"]);
  renderAt("/orgs/o1/equipment", { costs: true, equipment: true });

  const table = await screen.findByRole("table");
  expect(within(table).queryByText("Old kettle")).toBeNull();
  const toggle = () =>
    screen.getByRole("switch", { name: "Show only out of use" });
  fireEvent.click(toggle());
  await waitFor(() =>
    within(screen.getByRole("table")).getByText("Old kettle"),
  );
  const out = screen.getByRole("table");
  expect(within(out).queryByText("Grinder")).toBeNull();
  const total = within(out)
    .getByRole("rowheader", { name: "Total" })
    .closest("tr") as HTMLElement;
  for (const text of ["60.00", "5.00", "0.00"]) {
    within(total).getByText(text);
  }
  // The cards of a phone and their sum are of the same items.
  screen.getByRole("listitem", { name: "Old kettle" });
  expect(screen.queryByRole("listitem", { name: "Grinder" })).toBeNull();
  const month = screen.getByText("Written off a month").parentElement;
  within(month as HTMLElement).getByText("5.00");

  fireEvent.click(toggle());
  await waitFor(() => within(screen.getByRole("table")).getByText("Grinder"));
  expect(screen.queryByRole("listitem", { name: "Old kettle" })).toBeNull();

  await chooseWithSearch(screen.getByLabelText("Point"), "Shared");
  const shared = screen.getByRole("table");
  within(shared).getByText("Delivery scooter");
  expect(within(shared).queryByText("Grinder")).toBeNull();
});

test("Add equipment says what a month will cost and sends the item; no point with a closing date is offered", async () => {
  stub(["org.costs.view", "org.costs.edit"]);
  const post = vi.spyOn(client, "POST").mockImplementation((async () => ({
    data: items[0],
    error: undefined,
    response: new Response(null, { status: 201 }),
  })) as never);
  renderAt("/orgs/o1/equipment", { costs: true, equipment: true });

  const [add] = await screen.findAllByRole("button", { name: "Add equipment" });
  fireEvent.click(add as HTMLElement);
  const dialog = await screen.findByRole("dialog", { name: "Add equipment" });
  const options = () => choices(within(dialog).getByLabelText("Where"));
  await offers(within(dialog).getByLabelText("Where"), [
    "Gedimino 12",
    "Shared",
  ]);
  // Closing in the past or still ahead, whatever the date bought.
  for (const day of ["2026-11-01", "2026-12-01", "2027-03-01"]) {
    fireEvent.change(within(dialog).getByLabelText("Date bought"), {
      target: { value: day },
    });
    expect(options()).toEqual(["Gedimino 12", "Shared"]);
  }
  fireEvent.change(within(dialog).getByLabelText("Name"), {
    target: { value: "Grinder" },
  });
  await chooseWithSearch(within(dialog).getByLabelText("Where"), "Gedimino 12");
  fireEvent.change(within(dialog).getByLabelText("Date bought"), {
    target: { value: "2026-02-01" },
  });
  fireEvent.change(within(dialog).getByLabelText("Price"), {
    target: { value: "2400" },
  });
  fireEvent.change(within(dialog).getByLabelText("Useful life, months"), {
    target: { value: "24" },
  });
  within(dialog).getByText("100.00 a month at Gedimino 12 from February 2026");
  fireEvent.click(
    within(dialog).getByRole("button", { name: "Add equipment" }),
  );
  await waitFor(() => expect(post).toHaveBeenCalled());
  expect(post.mock.calls[0]?.[1]).toMatchObject({
    body: {
      name: "Grinder",
      point_id: "pA",
      bought_on: "2026-02-01",
      price: "2400.00",
      useful_life_months: 24,
    },
  });
});

test("without the equipment flag there is no Equipment tab page", async () => {
  const get = stub(["org.costs.view"]);
  renderAt("/orgs/o1/equipment", { costs: true });
  await screen.findAllByText("Economics");
  expect(get.mock.calls.map((call) => String(call[0]))).not.toContain(
    "/v1/orgs/{org_id}/equipment",
  );
});

test("a point editor adds equipment at the points of the costs read, without Shared", async () => {
  stub(["point.costs.view", "point.costs.edit"]);
  renderAt("/orgs/o1/equipment", { costs: true, equipment: true });

  await screen.findByRole("table");
  expect(choices(screen.getByLabelText("Point"))).toEqual([
    "All points",
    "Gedimino 12",
  ]);
  const [add] = await screen.findAllByRole("button", { name: "Add equipment" });
  fireEvent.click(add as HTMLElement);
  const dialog = await screen.findByRole("dialog", { name: "Add equipment" });
  await offers(within(dialog).getByLabelText("Where"), ["Gedimino 12"]);
});

test("Add equipment names the closing date when the server refuses a point with one", async () => {
  stub(["org.costs.view", "org.costs.edit"]);
  vi.spyOn(client, "POST").mockImplementation((async () => ({
    data: undefined,
    error: {
      code: "equipment_point_closing",
      params: { closes_on: "2027-02-01" },
    },
    response: new Response(null, { status: 409 }),
  })) as never);
  renderAt("/orgs/o1/equipment", { costs: true, equipment: true });

  const [add] = await screen.findAllByRole("button", { name: "Add equipment" });
  fireEvent.click(add as HTMLElement);
  const dialog = await screen.findByRole("dialog", { name: "Add equipment" });
  await offers(within(dialog).getByLabelText("Where"), [
    "Gedimino 12",
    "Shared",
  ]);
  fireEvent.change(within(dialog).getByLabelText("Name"), {
    target: { value: "Grinder" },
  });
  await chooseWithSearch(within(dialog).getByLabelText("Where"), "Gedimino 12");
  fireEvent.change(within(dialog).getByLabelText("Date bought"), {
    target: { value: "2026-12-10" },
  });
  fireEvent.change(within(dialog).getByLabelText("Price"), {
    target: { value: "2400" },
  });
  fireEvent.change(within(dialog).getByLabelText("Useful life, months"), {
    target: { value: "24" },
  });
  fireEvent.click(
    within(dialog).getByRole("button", { name: "Add equipment" }),
  );
  await within(dialog).findByText(
    "The point's closing date is 1 Feb 2027: equipment is not left standing there after its last day. Choose another point or shared.",
  );
});

test("with nothing out of use the list says so, a title alone", async () => {
  stub(["org.costs.view"], []);
  renderAt("/orgs/o1/equipment?out_of_use=true&point=pA", {
    costs: true,
    equipment: true,
  });

  const title = await screen.findByText("Nothing out of use");
  expect(title.parentElement?.textContent).toBe("Nothing out of use");
});

test("a point where nothing out of use stood has the words for no match and stays chosen", async () => {
  stub(
    ["org.costs.view"],
    [{ ...gone, point_id: "pB", point_name: "Pilies 4" }],
  );
  renderAt("/orgs/o1/equipment?out_of_use=true&point=pA", {
    costs: true,
    equipment: true,
  });

  await screen.findByText("No equipment matches");
  const point = screen.getByLabelText("Point");
  await waitFor(() => expect(shown(point)).toBe("Gedimino 12"));
  // The choices are where the items out of use stood.
  await offered(point, "Pilies 4");
});

test("coming back from a card brings the same place in the list", async () => {
  stub(["org.costs.view"]);
  const router = renderAt("/orgs/o1/equipment", {
    costs: true,
    equipment: true,
  });
  await keepsPlace(
    router,
    () => screen.findByRole("table"),
    async (table) => {
      fireEvent.click(within(table).getByText("Grinder"));
      await waitFor(() =>
        expect(router.state.location.pathname).toBe("/orgs/o1/equipment/i1"),
      );
    },
  );
});
