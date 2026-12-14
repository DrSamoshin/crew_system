import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { token } from "../lib/session";
import { renderAt, stubGet } from "../test/render";
import { difference, query } from "./AuditLog";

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
  name: "Coffee on Mira",
  created_at: "2026-12-01T10:00:00Z",
  active: true,
  employees: 3,
};

const renamed = {
  id: "r2",
  occurred_at: "2026-12-14T10:00:00Z",
  org_id: "o1",
  user_id: "u1",
  action: "renameEmployee",
  target_type: "employees",
  target_id: "e1",
  actor: { kind: "user" },
  request: { name: "Anna K." },
  before: { "employees/e1": { display_name: "Anna", org_id: "o1" } },
  after: { "employees/e1": { display_name: "Anna K.", org_id: "o1" } },
};
const created = {
  id: "r1",
  occurred_at: "2026-12-13T10:00:00Z",
  action: "createRegistrationInvitation",
  actor: { kind: "user" },
  before: {},
  after: { "registration_invitations/i1": { code: "K7Q2M9XW4H" } },
};

test("the difference of fields keeps only what changed, a created row from nothing", () => {
  expect(difference(renamed.before, renamed.after)).toEqual([
    {
      row: "employees/e1",
      field: "display_name",
      before: "Anna",
      after: "Anna K.",
    },
  ]);
  expect(difference(created.before, created.after)).toEqual([
    {
      row: "registration_invitations/i1",
      field: "code",
      before: undefined,
      after: "K7Q2M9XW4H",
    },
  ]);
});

test("the query sends only the filters given; the period's end day is included", () => {
  const q = query({
    org_id: "o1",
    user_id: " ",
    action: "renameEmployee",
    target_type: "",
    target_id: "",
    from: "2026-12-01",
    to: "2026-12-14",
  });
  expect(Object.keys(q).sort()).toEqual(["action", "from", "org_id", "to"]);
  expect(
    new Date(q.to ?? "").getTime() - new Date(q.from ?? "").getTime(),
  ).toBe(new Date(2026, 11, 15).getTime() - new Date(2026, 11, 1).getTime());
});

test("filters apply on Apply; the records keep the server's newest-first order and open to the request and the changes", async () => {
  vi.mocked(token).mockResolvedValue("t1");
  const get = stubGet({
    "/v1/platform/organisations": [coffee],
    "/v1/platform/audit-records": [renamed, created],
  });

  renderAt("/platform");

  await screen.findByText("Audit log");
  const items = await screen.findAllByRole("listitem", {
    name: /renameEmployee|createRegistrationInvitation/,
  });
  expect(items.map((i) => i.getAttribute("aria-label"))).toEqual([
    "renameEmployee 2026-12-14T10:00:00Z",
    "createRegistrationInvitation 2026-12-13T10:00:00Z",
  ]);

  fireEvent.change(screen.getByLabelText("Organisation"), {
    target: { value: "o1" },
  });
  fireEvent.change(screen.getByLabelText("Action"), {
    target: { value: "renameEmployee" },
  });
  fireEvent.change(screen.getByLabelText("Who acted (user id)"), {
    target: { value: "u1" },
  });
  fireEvent.change(screen.getByLabelText("Target table"), {
    target: { value: "employees" },
  });
  fireEvent.change(screen.getByLabelText("Target id"), {
    target: { value: "e1" },
  });
  fireEvent.click(screen.getByRole("button", { name: "Apply" }));
  await waitFor(() => {
    expect(get).toHaveBeenCalledWith("/v1/platform/audit-records", {
      params: {
        query: {
          org_id: "o1",
          user_id: "u1",
          action: "renameEmployee",
          target_type: "employees",
          target_id: "e1",
        },
      },
    });
  });

  const first = await screen.findByRole("listitem", {
    name: /renameEmployee/,
  });
  expect(first.textContent).toMatch(/Coffee on Mira/);
  fireEvent.click(
    within(first).getByRole("button", { name: /^renameEmployee/ }),
  );
  expect(within(first).getByText(/"name": "Anna K."/)).toBeTruthy();
  const row = within(first).getByRole("row", { name: /display_name/ });
  expect(row.textContent).toMatch(/"Anna".*"Anna K\."/);
  expect(within(first).queryByRole("row", { name: /org_id/ })).toBeNull();
});

test("a record's user narrows the log to what they did", async () => {
  vi.mocked(token).mockResolvedValue("t1");
  const get = stubGet({
    "/v1/platform/organisations": [coffee],
    "/v1/platform/audit-records": [renamed],
  });

  renderAt("/platform");

  fireEvent.click(
    await screen.findByRole("button", { name: "Only by user u1" }),
  );
  await waitFor(() => {
    expect(get).toHaveBeenCalledWith("/v1/platform/audit-records", {
      params: { query: { user_id: "u1" } },
    });
  });
  expect(screen.getByLabelText("Who acted (user id)")).toHaveProperty(
    "value",
    "u1",
  );
});

test("without audit.view the log is not shown", async () => {
  vi.mocked(token).mockResolvedValue("t1");
  const get = stubGet({ "/v1/platform/organisations": [coffee] });

  renderAt("/platform");

  await waitFor(() => {
    expect(get).toHaveBeenCalledWith("/v1/platform/audit-records", {
      params: { query: {} },
    });
  });
  await waitFor(() => {
    expect(screen.queryByText("Audit log")).toBeNull();
  });
});
