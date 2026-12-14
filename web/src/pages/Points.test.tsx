import { fireEvent, screen, waitFor, within } from "@testing-library/react";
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
  vi.restoreAllMocks();
});

const coffee = {
  id: "o1",
  name: "Coffee",
  active: true,
  employee: true,
  roles: ["Owner"],
};
const day = { open: "08:00", close: "20:00" };
const mira = {
  id: "p1",
  name: "Mira",
  address: "Mira 1",
  timezone: "Europe/Vilnius",
  opens_on: "2026-01-01",
  status: "working",
  hours: {
    monday: day,
    tuesday: day,
    wednesday: day,
    thursday: day,
    friday: day,
  },
};
const harbour = {
  id: "p2",
  name: "Harbour",
  timezone: "Europe/Vilnius",
  opens_on: "2027-03-01",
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

function stub(rights: string[]) {
  vi.mocked(token).mockResolvedValue("t1");
  return stubGet({
    "/v1/me/organisations": { platform: false, organisations: [coffee] },
    "/v1/orgs/{org_id}/me/access": {
      employee_id: "e1",
      rights: rights.map((right) => ({ right, via_platform_role: false })),
      points: [],
    },
    "/v1/orgs/{org_id}/points": [harbour, mira, old],
    "/v1/orgs/{org_id}/points/{point_id}/hours": [
      { id: "h2", starts_on: "2026-12-20", hours: { monday: day } },
      { id: "h1", starts_on: "2026-01-01", hours: mira.hours },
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

test("the list shows name, address, status and hours in short; closed points are hidden by default", async () => {
  stub(["org.points.view"]);

  renderAt("/orgs/o1/points");

  const row = await screen.findByRole("listitem", { name: "Mira" });
  expect(row.textContent).toMatch(/working/);
  expect(row.textContent).toMatch(/Mira 1/);
  expect(row.textContent).toMatch(/Mon–Fri 08:00–20:00, Sat–Sun closed/);
  expect(screen.getByRole("listitem", { name: "Harbour" }).textContent).toMatch(
    /opens on 2027-03-01/,
  );
  expect(screen.queryByRole("listitem", { name: "Old town" })).toBeNull();

  fireEvent.click(screen.getByRole("checkbox", { name: "Show closed points" }));
  expect(
    screen.getByRole("listitem", { name: "Old town" }).textContent,
  ).toMatch(/closed since 2026-06-01/);
  // Without points.edit nothing is created.
  expect(screen.queryByRole("button", { name: "New point" })).toBeNull();
});

test("creating a point: name, address, timezone, opening date and hours per weekday", async () => {
  stub(["org.points.view", "org.points.edit"]);
  const post = stubPost(201, { ...mira, id: "p9" });

  const router = renderAt("/orgs/o1/points");

  fireEvent.click(await screen.findByRole("button", { name: "New point" }));
  const form = screen.getByRole("form", { name: "New point" });
  fireEvent.change(within(form).getByLabelText("Name"), {
    target: { value: "Dock" },
  });
  fireEvent.change(within(form).getByLabelText("Address"), {
    target: { value: "Dock 2" },
  });
  expect(
    (within(form).getByLabelText("Timezone") as HTMLInputElement).value,
  ).toBe(Intl.DateTimeFormat().resolvedOptions().timeZone);
  fireEvent.change(within(form).getByLabelText("Timezone"), {
    target: { value: "Europe/Riga" },
  });
  fireEvent.change(within(form).getByLabelText("Opening date"), {
    target: { value: "2027-01-10" },
  });
  // Friday closed, Saturday open 10–16.
  fireEvent.click(within(form).getByRole("checkbox", { name: "friday" }));
  fireEvent.click(within(form).getByRole("checkbox", { name: "saturday" }));
  fireEvent.change(within(form).getByLabelText("saturday opens"), {
    target: { value: "10:00" },
  });
  fireEvent.change(within(form).getByLabelText("saturday closes"), {
    target: { value: "16:00" },
  });
  fireEvent.click(within(form).getByRole("button", { name: "Create" }));

  await waitFor(() => {
    expect(router.state.location.pathname).toBe("/orgs/o1/points/p9");
  });
  expect(post).toHaveBeenCalledWith("/v1/orgs/{org_id}/points", {
    params: { path: { org_id: "o1" } },
    body: {
      name: "Dock",
      address: "Dock 2",
      timezone: "Europe/Riga",
      opens_on: "2027-01-10",
      hours: {
        monday: day,
        tuesday: day,
        wednesday: day,
        thursday: day,
        saturday: { open: "10:00", close: "16:00" },
      },
    },
  });
});

test("the card: timezone and opening date change only before the point opens; hours have a history", async () => {
  stub(["org.points.view", "org.points.edit"]);

  renderAt("/orgs/o1/points/p1");

  const details = await screen.findByRole("form", { name: "Point" });
  expect(within(details).getByLabelText("Name")).toHaveProperty(
    "disabled",
    false,
  );
  expect(within(details).getByLabelText("Address")).toHaveProperty(
    "disabled",
    false,
  );
  expect(within(details).getByLabelText("Timezone")).toHaveProperty(
    "disabled",
    true,
  );
  expect(within(details).getByLabelText("Opening date")).toHaveProperty(
    "disabled",
    true,
  );
  await screen.findByText(/From 2026-12-20: Mon 08:00–20:00, Tue–Sun closed/);
  screen.getByText(/From 2026-01-01: Mon–Fri 08:00–20:00/);
  // What a point sells and produces is not shown.
  expect(screen.queryByText(/sell|produce/i)).toBeNull();
});

test("a point not yet open has its timezone and opening date editable", async () => {
  stub(["org.points.view", "org.points.edit"]);

  renderAt("/orgs/o1/points/p2");

  const details = await screen.findByRole("form", { name: "Point" });
  expect(within(details).getByLabelText("Timezone")).toHaveProperty(
    "disabled",
    false,
  );
  expect(within(details).getByLabelText("Opening date")).toHaveProperty(
    "disabled",
    false,
  );
});

test("changing the hours from a date", async () => {
  stub(["org.points.view", "org.points.edit"]);
  const post = stubPost(201, { id: "h3", starts_on: "2027-01-01", hours: {} });

  renderAt("/orgs/o1/points/p1");

  fireEvent.click(
    await screen.findByRole("button", { name: "Change from a date" }),
  );
  const form = screen.getByRole("form", { name: "Change hours" });
  fireEvent.change(within(form).getByLabelText("From"), {
    target: { value: "2027-01-01" },
  });
  fireEvent.click(within(form).getByRole("checkbox", { name: "monday" }));
  fireEvent.click(within(form).getByRole("button", { name: "Change hours" }));

  await waitFor(() => {
    expect(post).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/points/{point_id}/hours",
      {
        params: { path: { org_id: "o1", point_id: "p1" } },
        body: {
          starts_on: "2027-01-01",
          hours: { tuesday: day, wednesday: day, thursday: day, friday: day },
        },
      },
    );
  });
});

test("closing is confirmed, and a refusal shows the server's plain message", async () => {
  stub(["org.points.view", "org.points.edit"]);
  // Whatever is in the way — the shifts it names, once shifts exist — comes as Error.error.
  const post = stubPost(400, {
    error: "The closing date is not after the opening date",
  });

  renderAt("/orgs/o1/points/p1");

  fireEvent.change(await screen.findByLabelText("Closing date"), {
    target: { value: "2027-01-01" },
  });
  fireEvent.click(screen.getByRole("button", { name: "Close the point" }));
  screen.getByText(/does not reopen/);
  fireEvent.click(
    screen.getByRole("button", { name: "Close from 2027-01-01" }),
  );

  expect((await screen.findByRole("alert")).textContent).toMatch(
    /not after the opening date/,
  );
  expect(post).toHaveBeenCalledWith(
    "/v1/orgs/{org_id}/points/{point_id}/close",
    {
      params: { path: { org_id: "o1", point_id: "p1" } },
      body: { closes_on: "2027-01-01" },
    },
  );
});

test("a point not yet open closes only after its opening date", async () => {
  stub(["org.points.view", "org.points.edit"]);

  renderAt("/orgs/o1/points/p2");

  const date = await screen.findByLabelText("Closing date");
  expect(date).toHaveProperty("value", "2027-03-02");
  expect(date.getAttribute("min")).toBe("2027-03-02");
});

test("without points.view the screen shows nothing", async () => {
  stub([]);

  renderAt("/orgs/o1/points");

  await screen.findByText(/may not see the organisation's points/);
  expect(screen.queryByRole("listitem", { name: "Mira" })).toBeNull();
});

test("without points.edit the card changes nothing", async () => {
  stub(["org.points.view"]);

  renderAt("/orgs/o1/points/p1");

  const details = await screen.findByRole("form", { name: "Point" });
  expect(within(details).getByLabelText("Name")).toHaveProperty(
    "disabled",
    true,
  );
  expect(screen.queryByRole("button", { name: "Save" })).toBeNull();
  expect(
    screen.queryByRole("button", { name: "Change from a date" }),
  ).toBeNull();
  expect(screen.queryByRole("button", { name: "Close the point" })).toBeNull();
});
