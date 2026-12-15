import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { client } from "../lib/client";
import { token } from "../lib/session";
import { renderAt, stubGet } from "../test/render";
import { localInput, moment } from "./EventDialog";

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
  roles: ["Manager"],
};

const tasting = {
  id: "v1",
  name: "Tasting",
  starts_at: "2026-12-20T10:00:00Z",
  ends_at: "2026-12-20T12:00:00Z",
  address: "Supplier",
};

function employee(id: string, name: string) {
  return { id, name, account: "none", roles: [] };
}

function stub(rights: string[], participants?: string[]) {
  vi.mocked(token).mockResolvedValue("t1");
  return stubGet({
    "/v1/me/organisations": { platform: false, organisations: [coffee] },
    "/v1/orgs/{org_id}/me/access": {
      employee_id: "e1",
      rights: rights.map((right) => ({ right, via_platform_role: false })),
      points: [],
    },
    "/v1/orgs/{org_id}/staff/{employee_id}/calendar": {
      employee_id: "e2",
      name: "Anna",
      month: "2026-12",
      salary_days: [],
      shifts: [],
      absences: [],
      events: [
        { ...tasting, ...(participants !== undefined && { participants }) },
      ],
    },
    "/v1/orgs/{org_id}/staff": [
      employee("e2", "Anna"),
      employee("e3", "Boris"),
    ],
  });
}

function answer(status: number, body: unknown) {
  return (async () => ({
    data: status < 400 ? body : undefined,
    error: status < 400 ? undefined : body,
    response: new Response(null, { status }),
  })) as never;
}

const edit = ["org.staff.view", "org.events.edit"];

test("a moment and a datetime-local value turn into each other on the browser's clock", () => {
  expect(moment(localInput("2026-12-20T10:00:00Z"))).toBe(
    "2026-12-20T10:00:00.000Z",
  );
});

test("adding an event: name, start, end, address, and this employee taking part by default", async () => {
  stub(edit, ["e2"]);
  const post = vi
    .spyOn(client, "POST")
    .mockImplementation(
      answer(201, { ...tasting, participants: ["e2", "e3"] }),
    );

  renderAt("/orgs/o1/staff/e2/calendar?month=2026-12");

  fireEvent.click(await screen.findByRole("button", { name: "Add an event" }));
  const form = screen.getByRole("form", { name: "Add an event" });
  fireEvent.change(within(form).getByLabelText("Name"), {
    target: { value: "Cupping" },
  });
  fireEvent.change(within(form).getByLabelText("Start"), {
    target: { value: "2026-12-21T09:00" },
  });
  fireEvent.change(within(form).getByLabelText("End"), {
    target: { value: "2026-12-21T11:00" },
  });
  fireEvent.change(within(form).getByLabelText("Address"), {
    target: { value: " Roastery " },
  });
  expect(
    ((await within(form).findByLabelText("Anna")) as HTMLInputElement).checked,
  ).toBe(true);
  fireEvent.click(within(form).getByLabelText("Boris"));
  fireEvent.click(within(form).getByRole("button", { name: "Save" }));

  await waitFor(() =>
    expect(post).toHaveBeenCalledWith("/v1/orgs/{org_id}/events", {
      params: { path: { org_id: "o1" } },
      body: {
        name: "Cupping",
        starts_at: moment("2026-12-21T09:00"),
        ends_at: moment("2026-12-21T11:00"),
        address: "Roastery",
        participants: ["e2", "e3"],
      },
    }),
  );
});

test("an event is changed from a participant's calendar with all its participants, and deleted", async () => {
  stub(edit, ["e2", "e9"]);
  const put = vi
    .spyOn(client, "PUT")
    .mockImplementation(
      answer(200, { ...tasting, participants: ["e2", "e9"] }),
    );
  const del = vi
    .spyOn(client, "DELETE")
    .mockImplementation(answer(204, undefined));
  vi.spyOn(window, "confirm").mockReturnValue(true);

  renderAt("/orgs/o1/staff/e2/calendar?month=2026-12");

  fireEvent.click(await screen.findByRole("button", { name: /^Tasting · / }));
  const form = screen.getByRole("form", { name: "Change the event" });
  expect((within(form).getByLabelText("Name") as HTMLInputElement).value).toBe(
    "Tasting",
  );
  // A participant the reader does not see in the list is kept.
  expect(
    await within(form).findByText("and 1 more you do not see in the list"),
  ).toBeTruthy();
  fireEvent.change(within(form).getByLabelText("Name"), {
    target: { value: "Cupping" },
  });
  fireEvent.click(within(form).getByRole("button", { name: "Save" }));
  await waitFor(() =>
    expect(put).toHaveBeenCalledWith("/v1/orgs/{org_id}/events/{event_id}", {
      params: { path: { org_id: "o1", event_id: "v1" } },
      body: {
        name: "Cupping",
        starts_at: moment(localInput(tasting.starts_at)),
        ends_at: moment(localInput(tasting.ends_at)),
        address: "Supplier",
        participants: ["e2", "e9"],
      },
    }),
  );

  fireEvent.click(await screen.findByRole("button", { name: /^Tasting · / }));
  fireEvent.click(
    within(screen.getByRole("form", { name: "Change the event" })).getByRole(
      "button",
      { name: "Delete" },
    ),
  );
  await waitFor(() =>
    expect(del).toHaveBeenCalledWith("/v1/orgs/{org_id}/events/{event_id}", {
      params: { path: { org_id: "o1", event_id: "v1" } },
    }),
  );
});

test("without events.edit events are only shown", async () => {
  stub(["org.staff.view"]);

  renderAt("/orgs/o1/staff/e2/calendar?month=2026-12");

  expect(await screen.findByText(/^Tasting · /)).toBeTruthy();
  expect(screen.queryByRole("button", { name: /^Tasting/ })).toBeNull();
  expect(screen.queryByRole("button", { name: "Add an event" })).toBeNull();
});
