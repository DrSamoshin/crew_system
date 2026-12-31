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
  onPhone,
  pinnedOnPhone,
  pinnedToBottom,
  scrollsInBlock,
} from "../test/block";
import { renderAt, stubGet } from "../test/render";
import { shown } from "../test/select";

vi.mock("../lib/session", () => ({
  token: vi.fn(),
  signOut: vi.fn(),
  userId: vi.fn(),
}));

afterEach(() => {
  vi.restoreAllMocks();
  window.localStorage.clear();
});

const coffee = {
  id: "o1",
  name: "Coffee",
  active: true,
  employee: true,
  roles: ["Owner"],
};
const day = { open: "07:30", close: "19:00" };
const gedimino = {
  id: "p1",
  name: "Gedimino 12",
  address: "Gedimino pr. 12, Vilnius",
  timezone: "Europe/Vilnius",
  opens_on: "2025-03-03",
  status: "working",
  hours: {
    monday: day,
    tuesday: day,
    wednesday: day,
    thursday: day,
    friday: day,
    saturday: { open: "09:00", close: "17:00" },
  },
};
const uzupio = {
  id: "p2",
  name: "Užupio 3",
  address: "Užupio g. 3, Vilnius",
  timezone: "Europe/Vilnius",
  opens_on: "2099-01-05",
  status: "opens",
  hours: { saturday: day },
};
const old = {
  id: "p3",
  name: "Old town",
  timezone: "Europe/Vilnius",
  opens_on: "2025-01-01",
  closes_on: "2026-06-01",
  status: "closed",
  hours: {},
};

function stub(rights: string[], points: unknown[] = [gedimino, uzupio, old]) {
  vi.mocked(token).mockResolvedValue("t1");
  return stubGet({
    "/v1/me/organisations": { platform: false, organisations: [coffee] },
    "/v1/orgs/{org_id}/me/access": {
      employee_id: "e1",
      rights: rights.map((right) => ({ right, via_platform_role: false })),
      points: [],
    },
    "/v1/orgs/{org_id}/points": points,
    "/v1/orgs/{org_id}/points/{point_id}/hours": [
      { id: "h3", starts_on: "2099-01-01", hours: { sunday: day } },
      { id: "h2", starts_on: "2025-11-01", hours: gedimino.hours },
      { id: "h1", starts_on: "2025-03-03", hours: { monday: day } },
    ],
  });
}

function stubPost(status: number, body: unknown) {
  return vi.spyOn(client, "POST").mockImplementation((async () =>
    status < 300
      ? {
          data: body,
          error: undefined,
          response: new Response(null, { status }),
        }
      : {
          data: undefined,
          error: body,
          response: new Response(null, { status }),
        }) as never);
}

const view = ["org.points.view"];
const edit = ["org.points.view", "org.points.edit"];

test("the list shows name, address and status only, closed points alone behind a toggle", async () => {
  stub(view);
  renderAt("/orgs/o1/points");

  const table = await screen.findByRole("table");
  await scrollsInBlock(table);
  pinnedOnPhone(screen.getByRole("switch", { name: "Show only closed" }));
  const rows = within(table).getAllByRole("row");
  // The header and the two points that are not closed.
  expect(rows).toHaveLength(3);
  within(table).getByText("Gedimino pr. 12, Vilnius");
  within(table).getByText("Working");
  within(table).getByText("Opens 5 Jan 2099");
  expect(within(table).queryByText("Old town")).toBeNull();
  // Hours and timezone are on the card, not in the list.
  expect(within(table).queryByText(/07:30/)).toBeNull();
  expect(within(table).queryByText(/Europe\/Vilnius/)).toBeNull();
  // Creating a point needs points.edit.
  expect(screen.queryByRole("button", { name: "New point" })).toBeNull();

  fireEvent.click(screen.getByRole("switch", { name: "Show only closed" }));
  within(table).getByText("Old town");
  within(table).getByText("Closed since 1 Jun 2026");
  // The header and the closed point alone.
  expect(within(table).getAllByRole("row")).toHaveLength(2);
});

test("with no closed points Show only closed says so, a title alone", async () => {
  stub(edit, [gedimino, uzupio]);
  renderAt("/orgs/o1/points?closed=true");

  const title = await screen.findByText("No closed points");
  expect(title.parentElement?.textContent).toBe("No closed points");
  expect(screen.queryByRole("table")).toBeNull();
  fireEvent.click(screen.getByRole("switch", { name: "Show only closed" }));
  within(screen.getByRole("table")).getByText("Gedimino 12");
});

test("a row opens the point's card", async () => {
  stub(view);
  const router = renderAt("/orgs/o1/points");

  const table = await screen.findByRole("table");
  fireEvent.click(within(table).getByText("Gedimino 12"));
  await waitFor(() =>
    expect(router.state.location.pathname).toBe("/orgs/o1/points/p1"),
  );
});

test("with no points the empty state offers creating the first one", async () => {
  stub(edit, []);
  renderAt("/orgs/o1/points");

  await screen.findByText("Create your first point");
  fireEvent.click(screen.getByRole("button", { name: "New point" }));
  screen.getByRole("dialog", { name: "New point" });
});

test("a new point asks for name, address, timezone, opening date and hours per weekday", async () => {
  stub(edit);
  const post = stubPost(201, { ...uzupio, id: "p9" });
  const router = renderAt("/orgs/o1/points");

  fireEvent.click(await screen.findByRole("button", { name: "New point" }));
  const dialog = screen.getByRole("dialog", { name: "New point" });
  // The browser's timezone by default.
  expect(shown(within(dialog).getByLabelText("Timezone"))).toBe(
    Intl.DateTimeFormat().resolvedOptions().timeZone,
  );
  // Typing narrows the long list.
  const timezone = within(dialog).getByLabelText("Timezone");
  fireEvent.change(timezone, { target: { value: "tokyo" } });
  fireEvent.click(within(dialog).getByText("Asia/Tokyo"));
  expect(shown(timezone)).toBe("Asia/Tokyo");
  fireEvent.change(within(dialog).getByLabelText("Name"), {
    target: { value: "Konstitucijos 7" },
  });
  fireEvent.change(within(dialog).getByLabelText("Address"), {
    target: { value: "Konstitucijos pr. 7, Vilnius" },
  });
  fireEvent.change(within(dialog).getByLabelText("Opens on"), {
    target: { value: "2099-01-05" },
  });
  // Sunday opens; Monday closes.
  fireEvent.click(within(dialog).getByRole("switch", { name: "Sunday open" }));
  fireEvent.click(within(dialog).getByRole("switch", { name: "Monday open" }));
  fireEvent.click(screen.getByRole("button", { name: "Create point" }));

  await waitFor(() =>
    expect(router.state.location.pathname).toBe("/orgs/o1/points/p9"),
  );
  const [, init] = post.mock.calls[0] as unknown as [
    string,
    { body: { name: string; opens_on: string; hours: object } },
  ];
  expect(init.body.name).toBe("Konstitucijos 7");
  expect(init.body.opens_on).toBe("2099-01-05");
  expect(Object.keys(init.body.hours).sort()).toEqual(
    ["friday", "sunday", "thursday", "tuesday", "wednesday"].sort(),
  );
});

test("the card shows details, opening hours, the planned hours and the history", async () => {
  stub(edit);
  renderAt("/orgs/o1/points/p1");

  await screen.findByRole("heading", { name: "Gedimino 12" });
  screen.getByText("Since 3 Mar 2025 · Europe/Vilnius");
  await screen.findByText("In force since 1 Nov 2025");
  expect((screen.getByLabelText("Name") as HTMLInputElement).value).toBe(
    "Gedimino 12",
  );
  // The point has opened: the timezone and the opening date are fixed.
  screen.getByText("Fixed: the point has opened");
  screen.getByText("Fixed: the date has passed");
  screen.getByText(/From 1 Jan 2099 · /);
  screen.getByText(/1 Nov 2025 – now · Mon–Fri 07:30–19:00, Sat 09:00–17:00/);
  screen.getByText(/3 Mar 2025 – 31 Oct 2025 · /);
});

test("changing hours asks for the date they change from", async () => {
  stub(edit);
  const post = stubPost(201, { id: "h4", starts_on: "2099-02-01", hours: {} });
  renderAt("/orgs/o1/points/p1");

  fireEvent.click(
    await screen.findByRole("button", { name: "Change from a date" }),
  );
  const dialog = screen.getByRole("dialog", {
    name: "Change hours from a date",
  });
  fireEvent.change(within(dialog).getByLabelText("From"), {
    target: { value: "2099-02-01" },
  });
  fireEvent.click(within(dialog).getByRole("button", { name: "Save" }));
  await waitFor(() =>
    expect(post).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/points/{point_id}/hours",
      expect.objectContaining({
        body: expect.objectContaining({ starts_on: "2099-02-01" }),
      }),
    ),
  );
});

test("a refused closing names the shifts in the way, without their employees while point_close_names_employee is off, and keeps Close point disabled", async () => {
  stub(edit);
  stubPost(409, {
    code: "shifts_after_closing",
    params: {
      shifts: [
        {
          point: "Gedimino 12",
          date: "2099-12-31",
          // Without point_close_names_employee the name is not shown.
          employee: "Anna Petraitė",
          from: "07:30",
          to: "15:00",
        },
        {
          point: "Gedimino 12",
          date: "2100-01-02",
          from: "07:30",
          to: "15:00",
        },
      ],
      more: 1,
    },
  });
  renderAt("/orgs/o1/points/p1", {
    pointCloseNamesEmployee: false,
  });

  fireEvent.click(await screen.findByRole("button", { name: "Close point…" }));
  const dialog = screen.getByRole("dialog", { name: "Close Gedimino 12?" });
  fireEvent.change(within(dialog).getByLabelText("Closes on"), {
    target: { value: "2099-12-31" },
  });
  const close = within(dialog).getByRole("button", { name: "Close point" });
  fireEvent.click(close);

  const block = await within(dialog).findByRole("alert");
  within(block).getByText("3 shifts are on or after 31 Dec 2099");
  within(block).getByText("31 Dec · 07:30–15:00");
  within(block).getByText("2 Jan · 07:30–15:00");
  within(block).getByText("and 1 more");
  within(block).getByText("Remove them in the schedule or choose a later day");
  expect((close as HTMLButtonElement).disabled).toBe(true);

  // Another date is asked again.
  fireEvent.change(within(dialog).getByLabelText("Closes on"), {
    target: { value: "2100-02-01" },
  });
  expect(within(dialog).queryByRole("alert")).toBeNull();
  expect((close as HTMLButtonElement).disabled).toBe(false);
});

test("with point_close_names_employee each shift in the way is day, employee and time", async () => {
  stub(edit);
  stubPost(409, {
    code: "shifts_after_closing",
    params: {
      shifts: [
        {
          point: "Gedimino 12",
          date: "2099-12-31",
          employee: "Anna Petraitė",
          from: "07:30",
          to: "15:00",
        },
        {
          point: "Gedimino 12",
          date: "2100-01-02",
          employee: "Jonas Kazlauskas",
          from: "07:30",
          to: "15:00",
        },
      ],
      more: 1,
    },
  });
  renderAt("/orgs/o1/points/p1", { pointCloseNamesEmployee: true });

  fireEvent.click(await screen.findByRole("button", { name: "Close point…" }));
  const dialog = screen.getByRole("dialog", { name: "Close Gedimino 12?" });
  fireEvent.change(within(dialog).getByLabelText("Closes on"), {
    target: { value: "2099-12-31" },
  });
  const close = within(dialog).getByRole("button", { name: "Close point" });
  fireEvent.click(close);

  const block = await within(dialog).findByRole("alert");
  within(block).getByText("3 shifts are on or after 31 Dec 2099");
  within(block).getByText("31 Dec · Anna Petraitė · 07:30–15:00");
  within(block).getByText("2 Jan · Jonas Kazlauskas · 07:30–15:00");
  within(block).getByText("and 1 more");
  within(block).getByText("Remove them in the schedule or choose a later day");
  expect((close as HTMLButtonElement).disabled).toBe(true);

  // Another date is asked again.
  fireEvent.change(within(dialog).getByLabelText("Closes on"), {
    target: { value: "2100-02-01" },
  });
  expect(within(dialog).queryByRole("alert")).toBeNull();
  expect((close as HTMLButtonElement).disabled).toBe(false);
});

test("a point closed meanwhile says so, not that shifts are in the way", async () => {
  stub(edit);
  stubPost(409, { code: "point_already_closed" });
  renderAt("/orgs/o1/points/p1");

  fireEvent.click(await screen.findByRole("button", { name: "Close point…" }));
  const dialog = screen.getByRole("dialog", { name: "Close Gedimino 12?" });
  fireEvent.click(within(dialog).getByRole("button", { name: "Close point" }));

  const block = await within(dialog).findByRole("alert");
  within(block).getByText(/This point is already closed/);
  expect(within(dialog).queryByText(/shifts? (is|are) on or after/)).toBeNull();
});

test("a refused closing with another code shows its sentence in the red block", async () => {
  stub(edit);
  stubPost(409, { code: "day_in_past" });
  renderAt("/orgs/o1/points/p1");

  fireEvent.click(await screen.findByRole("button", { name: "Close point…" }));
  const dialog = screen.getByRole("dialog", { name: "Close Gedimino 12?" });
  fireEvent.click(within(dialog).getByRole("button", { name: "Close point" }));

  const block = await within(dialog).findByRole("alert");
  within(block).getByText("Choose today or a later day.");
  expect(
    (
      within(dialog).getByRole("button", {
        name: "Close point",
      }) as HTMLButtonElement
    ).disabled,
  ).toBe(true);
});

const costsRefusal = {
  code: "costs_after_closing",
  params: {
    costs: [
      { id: "c1", name: "Lease" },
      { id: "c2", name: "Cleaning" },
    ],
  },
};

test("with costs a refused closing names each recurring cost that runs on, linked to the point's costs", async () => {
  stub([...edit, "org.costs.view"]);
  stubPost(409, costsRefusal);
  renderAt("/orgs/o1/points/p1", { costs: true });

  fireEvent.click(await screen.findByRole("button", { name: "Close point…" }));
  const dialog = screen.getByRole("dialog", { name: "Close Gedimino 12?" });
  fireEvent.change(within(dialog).getByLabelText("Closes on"), {
    target: { value: "2099-12-31" },
  });
  const close = within(dialog).getByRole("button", { name: "Close point" });
  fireEvent.click(close);

  const block = await within(dialog).findByRole("alert");
  within(block).getByText("Recurring costs of the point run past its last day");
  for (const name of ["Lease", "Cleaning"]) {
    expect(within(block).getByRole("link", { name }).getAttribute("href")).toBe(
      "/orgs/o1/costs?month=2099-12&point=p1",
    );
  }
  within(block).getByText("End them by the point's last day first");
  expect((close as HTMLButtonElement).disabled).toBe(true);
});

test("without costs.view the costs in the way are named without links", async () => {
  stub(edit);
  stubPost(409, costsRefusal);
  renderAt("/orgs/o1/points/p1", { costs: true });

  fireEvent.click(await screen.findByRole("button", { name: "Close point…" }));
  const dialog = screen.getByRole("dialog", { name: "Close Gedimino 12?" });
  fireEvent.click(within(dialog).getByRole("button", { name: "Close point" }));

  const block = await within(dialog).findByRole("alert");
  within(block).getByText("Lease");
  expect(within(block).queryByRole("link")).toBeNull();
  expect(screen.queryByRole("link", { name: "Costs of the point" })).toBeNull();
});

test("with costs.view at the point the card links to its costs; without the feature it does not", async () => {
  vi.mocked(token).mockResolvedValue("t1");
  stubGet({
    "/v1/me/organisations": { platform: false, organisations: [coffee] },
    "/v1/orgs/{org_id}/me/access": {
      employee_id: "e1",
      rights: view.map((right) => ({ right, via_platform_role: false })),
      points: [{ point_id: "p1", rights: ["point.costs.view"] }],
    },
    "/v1/orgs/{org_id}/points": [gedimino, uzupio, old],
    "/v1/orgs/{org_id}/points/{point_id}/hours": [],
  });
  renderAt("/orgs/o1/points/p1", { costs: true });

  const link = await screen.findByRole("link", { name: "Costs of the point" });
  expect(link.getAttribute("href")).toBe("/orgs/o1/costs?point=p1");
});

test("with org.costs.view the card links to the point's costs", async () => {
  stub([...view, "org.costs.view"]);
  renderAt("/orgs/o1/points/p1", { costs: true });

  await screen.findByRole("link", { name: "Costs of the point" });
});

test("without the costs feature the card has no link to costs", async () => {
  stub([...view, "org.costs.view"]);
  renderAt("/orgs/o1/points/p1");

  await screen.findByText("Gedimino 12", { selector: "h1" });
  expect(screen.queryByRole("link", { name: "Costs of the point" })).toBeNull();
});

test("without points.edit the card changes nothing", async () => {
  stub(view);
  renderAt("/orgs/o1/points/p1");

  await screen.findByRole("heading", { name: "Gedimino 12" });
  expect(screen.queryByRole("button", { name: "Save" })).toBeNull();
  expect(
    screen.queryByRole("button", { name: "Change from a date" }),
  ).toBeNull();
  expect(screen.queryByRole("button", { name: "Close point…" })).toBeNull();
});

test("in Russian the frame and the points follow the glossary; names stay as entered", async () => {
  window.localStorage.setItem("crew.language", "ru");
  stub(["org.points.view", "org.shifts.view", "org.settings.view"]);
  renderAt("/orgs/o1/points", { languages: true });

  const menu = (
    await screen.findAllByRole("navigation", { name: "Разделы" })
  )[0];
  await within(menu as HTMLElement).findByRole("link", { name: "Точки" });
  within(menu as HTMLElement).getByRole("link", { name: "Настройки" });
  // The table on a desktop and the list on a phone both name each point.
  await screen.findAllByText("Gedimino 12");
  expect(screen.getAllByText("Работает").length).toBeGreaterThan(0);
  // The date follows the language: "Откроется 5 янв. 2099".
  expect(screen.getAllByText("Откроется 5 янв. 2099").length).toBeGreaterThan(
    0,
  );
});

test("with equipment a refused closing names each item that stands there, linked to its card", async () => {
  stub([...edit, "org.costs.view"]);
  stubPost(409, {
    code: "equipment_after_closing",
    params: {
      equipment: [
        { id: "i1", name: "Grinder" },
        { id: "i2", name: "Oven" },
      ],
    },
  });
  renderAt("/orgs/o1/points/p1", { costs: true, equipment: true });

  fireEvent.click(await screen.findByRole("button", { name: "Close point…" }));
  const dialog = screen.getByRole("dialog", { name: "Close Gedimino 12?" });
  fireEvent.click(within(dialog).getByRole("button", { name: "Close point" }));

  const block = await within(dialog).findByRole("alert");
  within(block).getByText("Equipment stands at the point past its last day");
  expect(
    within(block).getByRole("link", { name: "Grinder" }).getAttribute("href"),
  ).toBe("/orgs/o1/equipment/i1");
  expect(
    within(block).getByRole("link", { name: "Oven" }).getAttribute("href"),
  ).toBe("/orgs/o1/equipment/i2");
});

test("with equipment and costs.view the card links to the point's equipment; without the feature it does not", async () => {
  stub([...view, "org.costs.view"]);
  renderAt("/orgs/o1/points/p1", { costs: true, equipment: true });

  const link = await screen.findByRole("link", {
    name: "Equipment of the point",
  });
  expect(link.getAttribute("href")).toBe("/orgs/o1/equipment?point=p1");
  cleanup();
  stub([...view, "org.costs.view"]);
  renderAt("/orgs/o1/points/p1", { costs: true });
  await screen.findByRole("link", { name: "Costs of the point" });
  expect(
    screen.queryByRole("link", { name: "Equipment of the point" }),
  ).toBeNull();
});

test("with orders_to_stock a new point asks the orders it works with, all off by default", async () => {
  stub(edit);
  const post = stubPost(201, { ...uzupio, id: "p9" });
  renderAt("/orgs/o1/points", { ordersToStock: true });

  fireEvent.click(await screen.findByRole("button", { name: "New point" }));
  const dialog = screen.getByRole("dialog", { name: "New point" });
  for (const name of ["On site", "Takeaway", "To stock"]) {
    expect(
      within(dialog).getByRole("switch", { name }).getAttribute("aria-checked"),
    ).toBe("false");
  }
  within(dialog).getByText(
    "On site and takeaway only mark the point until guests' orders are built",
  );
  fireEvent.change(within(dialog).getByLabelText("Name"), {
    target: { value: "Kitchen" },
  });
  fireEvent.click(within(dialog).getByRole("switch", { name: "To stock" }));
  fireEvent.click(screen.getByRole("button", { name: "Create point" }));
  await waitFor(() => expect(post).toHaveBeenCalled());
  const [, init] = post.mock.calls[0] as unknown as [
    string,
    { body: { order_types: object } },
  ];
  expect(init.body.order_types).toEqual({
    on_site: false,
    takeaway: false,
    to_stock: true,
  });
});

test("with orders_to_stock the card changes the orders the point works with; without it there are none", async () => {
  stub(edit, [
    {
      ...gedimino,
      order_types: { on_site: true, takeaway: true, to_stock: false },
    },
  ]);
  const put = vi.spyOn(client, "PUT").mockResolvedValue({
    data: gedimino,
    error: undefined,
    response: new Response(),
  } as never);
  renderAt("/orgs/o1/points/p1", { ordersToStock: true });

  const toStock = await screen.findByRole("switch", { name: "To stock" });
  // Without the shipments feature there is no Shipment.
  expect(screen.queryByRole("switch", { name: "Shipment" })).toBeNull();
  expect(
    screen
      .getByRole("switch", { name: "On site" })
      .getAttribute("aria-checked"),
  ).toBe("true");
  fireEvent.click(toStock);
  fireEvent.click(screen.getByRole("button", { name: "Save" }));
  await waitFor(() => expect(put).toHaveBeenCalled());
  const [, init] = put.mock.calls[0] as unknown as [
    string,
    { body: { order_types: object } },
  ];
  expect(init.body.order_types).toEqual({
    on_site: true,
    takeaway: true,
    to_stock: true,
  });
  cleanup();

  stub(edit);
  renderAt("/orgs/o1/points/p1");
  await screen.findByRole("button", { name: "Save" });
  expect(screen.queryByRole("switch", { name: "To stock" })).toBeNull();
});

test("with shipments a new point and the card have Shipment between Takeaway and To stock (#941)", async () => {
  stub(edit);
  const post = stubPost(201, { ...uzupio, id: "p9" });
  renderAt("/orgs/o1/points", { ordersToStock: true, shipments: true });

  fireEvent.click(await screen.findByRole("button", { name: "New point" }));
  const dialog = screen.getByRole("dialog", { name: "New point" });
  const shipment = within(dialog).getByRole("switch", { name: "Shipment" });
  expect(shipment.getAttribute("aria-checked")).toBe("false");
  // Between Takeaway and To stock.
  const switches = within(dialog).getAllByRole("switch");
  const at = switches.indexOf(shipment);
  expect(switches[at - 1]).toBe(
    within(dialog).getByRole("switch", { name: "Takeaway" }),
  );
  expect(switches[at + 1]).toBe(
    within(dialog).getByRole("switch", { name: "To stock" }),
  );
  fireEvent.change(within(dialog).getByLabelText("Name"), {
    target: { value: "Kitchen" },
  });
  fireEvent.click(shipment);
  fireEvent.click(screen.getByRole("button", { name: "Create point" }));
  await waitFor(() => expect(post).toHaveBeenCalled());
  const [, init] = post.mock.calls[0] as unknown as [
    string,
    { body: { order_types: object } },
  ];
  expect(init.body.order_types).toEqual({
    on_site: false,
    takeaway: false,
    shipment: true,
    to_stock: false,
  });
  cleanup();

  stub(edit, [
    {
      ...gedimino,
      order_types: {
        on_site: true,
        takeaway: true,
        shipment: true,
        to_stock: false,
      },
    },
  ]);
  const put = vi.spyOn(client, "PUT").mockResolvedValue({
    data: gedimino,
    error: undefined,
    response: new Response(),
  } as never);
  renderAt("/orgs/o1/points/p1", { ordersToStock: true, shipments: true });
  const onCard = await screen.findByRole("switch", { name: "Shipment" });
  expect(onCard.getAttribute("aria-checked")).toBe("true");
  fireEvent.click(onCard);
  fireEvent.click(screen.getByRole("button", { name: "Save" }));
  await waitFor(() => expect(put).toHaveBeenCalled());
  const [, change] = put.mock.calls[0] as unknown as [
    string,
    { body: { order_types: object } },
  ];
  expect(change.body.order_types).toEqual({
    on_site: true,
    takeaway: true,
    shipment: false,
    to_stock: false,
  });
});

test("turning Shipment off while an order to ship is open names it", async () => {
  stub(edit, [
    {
      ...gedimino,
      order_types: {
        on_site: false,
        takeaway: false,
        shipment: true,
        to_stock: false,
      },
    },
  ]);
  vi.spyOn(client, "PUT").mockResolvedValue({
    data: undefined,
    error: {
      code: "order_type_open_order",
      params: { order: { type: "shipment", number: 4, date: "2026-12-27" } },
    },
    response: new Response(null, { status: 409 }),
  } as never);
  renderAt("/orgs/o1/points/p1", { ordersToStock: true, shipments: true });
  fireEvent.click(await screen.findByRole("switch", { name: "Shipment" }));
  fireEvent.click(screen.getByRole("button", { name: "Save" }));
  await screen.findByText(
    /Shipment has an open order at the point: number 4 of/,
  );
});

test("a refused closing names the goods held and the open orders", async () => {
  stub(edit);
  const post = stubPost(409, {
    code: "stock_after_closing",
    params: {
      products: [
        { id: "x1", name: "Flour" },
        { id: "x2", name: "Milk" },
      ],
    },
  });
  renderAt("/orgs/o1/points/p1", { ordersToStock: true });

  fireEvent.click(await screen.findByRole("button", { name: "Close point…" }));
  let dialog = screen.getByRole("dialog", { name: "Close Gedimino 12?" });
  fireEvent.click(within(dialog).getByRole("button", { name: "Close point" }));
  let block = await within(dialog).findByRole("alert");
  within(block).getByText("The point holds goods");
  within(block).getByText("Flour");
  within(block).getByText("Milk");
  cleanup();
  post.mockRestore();

  stub(edit);
  stubPost(409, {
    code: "orders_after_closing",
    params: {
      orders: [{ id: "o9", type: "to_stock", number: 3, date: "2026-12-01" }],
    },
  });
  renderAt("/orgs/o1/points/p1", { ordersToStock: true });
  fireEvent.click(await screen.findByRole("button", { name: "Close point…" }));
  dialog = screen.getByRole("dialog", { name: "Close Gedimino 12?" });
  fireEvent.click(within(dialog).getByRole("button", { name: "Close point" }));
  block = await within(dialog).findByRole("alert");
  within(block).getByText("The point has open orders");
  within(block).getByText("Order 3 of 1 Dec 2026");
});

test("turning a type off while it has an open order is refused with the order named", async () => {
  stub(edit, [
    {
      ...gedimino,
      order_types: { on_site: false, takeaway: false, to_stock: true },
    },
  ]);
  vi.spyOn(client, "PUT").mockResolvedValue({
    data: undefined,
    error: {
      code: "order_type_open_order",
      params: { order: { type: "to_stock", number: 3, date: "2026-12-01" } },
    },
    response: new Response(null, { status: 409 }),
  } as never);
  renderAt("/orgs/o1/points/p1", { ordersToStock: true });

  fireEvent.click(await screen.findByRole("switch", { name: "To stock" }));
  fireEvent.click(screen.getByRole("button", { name: "Save" }));
  await screen.findByText(
    /To stock has an open order at the point: number 3 of/,
  );
});

test("with sales a new point no longer says On site and Takeaway only mark it (#1128)", async () => {
  stub(edit);
  renderAt("/orgs/o1/points", { ordersToStock: true, sales: true });
  fireEvent.click(await screen.findByRole("button", { name: "New point" }));
  const dialog = screen.getByRole("dialog", { name: "New point" });
  within(dialog).getByRole("switch", { name: "On site" });
  expect(
    within(dialog).queryByText(
      "On site and takeaway only mark the point until guests' orders are built",
    ),
  ).toBeNull();
  expect(
    within(dialog).queryByText("The first two only mark the point for now"),
  ).toBeNull();
});

test("with sales a point's card no longer says On site and Takeaway only mark it (#1128)", async () => {
  stub(edit);
  renderAt("/orgs/o1/points/p1", { ordersToStock: true, sales: true });
  await screen.findByRole("switch", { name: "On site" });
  expect(
    screen.queryByText(
      "On site and takeaway only mark the point until guests' orders are built",
    ),
  ).toBeNull();
  expect(
    screen.queryByText("The first two only mark the point for now"),
  ).toBeNull();
});

test("on a phone New point stays at the bottom", async () => {
  onPhone();
  stub(edit);
  renderAt("/orgs/o1/points");

  pinnedToBottom(await screen.findByRole("button", { name: "New point" }));
});

test("coming back from a card brings the same place in the list", async () => {
  stub(view);
  const router = renderAt("/orgs/o1/points");
  await keepsPlace(
    router,
    () => screen.findByRole("table"),
    async (table) => {
      fireEvent.click(within(table).getByText("Gedimino pr. 12, Vilnius"));
      await waitFor(() =>
        expect(router.state.location.pathname).toBe("/orgs/o1/points/p1"),
      );
    },
  );
});
