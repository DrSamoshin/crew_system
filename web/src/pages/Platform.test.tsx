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
  name: "Coffee on Mira",
  created_at: "2026-12-01T10:00:00Z",
  active: true,
  employees: 12,
};
const bakery = {
  id: "o2",
  name: "Bakery",
  created_at: "2026-11-20T10:00:00Z",
  active: false,
  employees: 1,
};
const valid = {
  id: "i1",
  code: "K7Q2M9XW4H",
  link: "https://crew.example/register/K7Q2M9XW4H",
  status: "valid",
  expires_at: "2026-12-28T10:00:00Z",
  created_at: "2026-12-14T10:00:00Z",
};
const used = {
  id: "i2",
  code: "USED000001",
  link: "https://crew.example/register/USED000001",
  status: "used",
  expires_at: "2026-12-10T10:00:00Z",
  created_at: "2026-11-26T10:00:00Z",
  organisation: { id: "o1", name: "Coffee on Mira" },
};

function stubPost() {
  return vi.spyOn(client, "POST").mockImplementation((async (path: string) => {
    if (path === "/v1/platform/registration-invitations") {
      return {
        data: { ...valid, id: "i3", code: "NEW0000001" },
        error: undefined,
        response: new Response(null, { status: 201 }),
      };
    }
    return {
      data: undefined,
      error: undefined,
      response: new Response(null, { status: 204 }),
    };
  }) as never);
}

test("the list shows name, created, status and employees, with a search; Open enters", async () => {
  vi.mocked(token).mockResolvedValue("t1");
  const get = stubGet({ "/v1/platform/organisations": [coffee, bakery] });

  renderAt("/platform");

  const row = await screen.findByRole("listitem", { name: "Coffee on Mira" });
  expect(row.textContent).toMatch(/working · 12 employees/);
  expect(
    within(row).getByRole("link", { name: "Open" }).getAttribute("href"),
  ).toBe("/orgs/o1");
  expect(screen.getByRole("listitem", { name: "Bakery" }).textContent).toMatch(
    /deactivated · 1 employee/,
  );

  fireEvent.change(screen.getByRole("searchbox"), {
    target: { value: "Bak" },
  });
  await waitFor(() => {
    expect(get).toHaveBeenCalledWith("/v1/platform/organisations", {
      params: { query: { search: "Bak" } },
    });
  });
  // Without orgs.edit the invitations answer 404 and nothing can be changed.
  await waitFor(() => {
    expect(get).toHaveBeenCalledWith("/v1/platform/registration-invitations");
  });
  await new Promise((resolve) => setTimeout(resolve, 0));
  expect(screen.queryByRole("button", { name: "Deactivate" })).toBeNull();
  expect(screen.queryByRole("button", { name: "Reactivate" })).toBeNull();
  expect(screen.queryByText("Registration invitations")).toBeNull();
});

test("the page is shown only to a platform role", async () => {
  vi.mocked(token).mockResolvedValue("t1");
  stubGet({});

  renderAt("/platform");

  await screen.findByText(/for the platform's administrators/);
  expect(screen.queryByRole("searchbox")).toBeNull();
  expect(screen.queryByText(/Something went wrong/)).toBeNull();
});

test("a failed reactivation says so", async () => {
  vi.mocked(token).mockResolvedValue("t1");
  stubGet({
    "/v1/platform/organisations": [bakery],
    "/v1/platform/registration-invitations": [],
  });
  vi.spyOn(client, "POST").mockImplementation((async () => ({
    data: undefined,
    error: { error: "failed" },
    response: new Response(null, { status: 500 }),
  })) as never);

  renderAt("/platform");

  fireEvent.click(await screen.findByRole("button", { name: "Reactivate" }));
  await screen.findByRole("alert");
});

test("deactivating is confirmed by typing the organisation's name; reactivating is there", async () => {
  vi.mocked(token).mockResolvedValue("t1");
  stubGet({
    "/v1/platform/organisations": [coffee, bakery],
    "/v1/platform/registration-invitations": [],
  });
  const post = stubPost();

  renderAt("/platform");

  const row = await screen.findByRole("listitem", { name: "Coffee on Mira" });
  fireEvent.click(within(row).getByRole("button", { name: "Deactivate" }));
  const confirm = within(row).getByRole("button", {
    name: "Deactivate Coffee on Mira",
  });
  const typed = within(row).getByRole("textbox");
  fireEvent.change(typed, { target: { value: "Coffee" } });
  expect(confirm).toHaveProperty("disabled", true);
  fireEvent.change(typed, { target: { value: "Coffee on Mira" } });
  expect(confirm).toHaveProperty("disabled", false);
  fireEvent.click(confirm);

  await waitFor(() => {
    expect(post).toHaveBeenCalledWith(
      "/v1/platform/organisations/{org_id}/deactivate",
      { params: { path: { org_id: "o1" } } },
    );
  });

  fireEvent.click(
    within(screen.getByRole("listitem", { name: "Bakery" })).getByRole(
      "button",
      { name: "Reactivate" },
    ),
  );
  await waitFor(() => {
    expect(post).toHaveBeenCalledWith(
      "/v1/platform/organisations/{org_id}/reactivate",
      { params: { path: { org_id: "o2" } } },
    );
  });
});

test("registration invitations: create shows the link and code, the list has statuses, a valid one is revoked", async () => {
  vi.mocked(token).mockResolvedValue("t1");
  stubGet({
    "/v1/platform/organisations": [coffee],
    "/v1/platform/registration-invitations": [
      valid,
      used,
      { ...valid, id: "i4", code: "EXPIRED001", status: "expired" },
      { ...valid, id: "i5", code: "REVOKED001", status: "revoked" },
    ],
  });
  const post = stubPost();

  renderAt("/platform");

  const usedRow = await screen.findByRole("listitem", { name: "USED000001" });
  expect(usedRow.textContent).toMatch(/used/);
  expect(
    within(usedRow)
      .getByRole("link", { name: "Coffee on Mira" })
      .getAttribute("href"),
  ).toBe("/orgs/o1");
  expect(within(usedRow).queryByRole("button", { name: "Revoke" })).toBeNull();
  for (const [code, status] of [
    ["EXPIRED001", /expired/],
    ["REVOKED001", /revoked/],
  ] as const) {
    const row = screen.getByRole("listitem", { name: code });
    expect(row.textContent).toMatch(status);
    expect(within(row).queryByRole("button", { name: "Revoke" })).toBeNull();
  }

  fireEvent.click(
    within(screen.getByRole("listitem", { name: "K7Q2M9XW4H" })).getByRole(
      "button",
      { name: "Revoke" },
    ),
  );
  await waitFor(() => {
    expect(post).toHaveBeenCalledWith(
      "/v1/platform/registration-invitations/{invitation_id}/revoke",
      { params: { path: { invitation_id: "i1" } } },
    );
  });

  fireEvent.click(screen.getByRole("button", { name: "Create an invitation" }));
  const created = await screen.findByRole("status");
  expect(created.textContent).toMatch(
    /https:\/\/crew\.example\/register\/K7Q2M9XW4H/,
  );
  expect(created.textContent).toMatch(/NEW0000001/);
});
