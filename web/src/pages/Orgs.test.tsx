import { fireEvent, screen, waitFor } from "@testing-library/react";
import { expect, test, vi } from "vitest";

import { token } from "../lib/session";
import { renderAt, stubGet } from "../test/render";

vi.mock("../lib/session", () => ({
  token: vi.fn(),
  signOut: vi.fn(),
}));

const coffee = {
  id: "o1",
  name: "Coffee on Mira",
  active: true,
  employee: true,
  roles: ["Manager", "Barista"],
};
const bakery = {
  id: "o2",
  name: "Bakery",
  active: false,
  employee: false,
  roles: [],
};

test("an employee of several businesses sees their organisations with their roles", async () => {
  vi.mocked(token).mockResolvedValue("t1");
  stubGet({
    "/v1/me/organisations": {
      platform: false,
      organisations: [coffee, { ...bakery, active: true, roles: ["Baker"] }],
    },
  });

  renderAt("/orgs");

  const link = await screen.findByRole("link", { name: /Coffee on Mira/ });
  expect(link.getAttribute("href")).toBe("/orgs/o1");
  expect(link.textContent).toMatch(/Manager, Barista/);
  screen.getByRole("link", { name: /Bakery.*Baker/ });
  expect(screen.queryByRole("searchbox")).toBeNull();
});

test("an administrator gets every organisation with a search", async () => {
  vi.mocked(token).mockResolvedValue("t1");
  const get = stubGet({
    "/v1/me/organisations": {
      platform: true,
      organisations: [coffee, bakery],
    },
  });

  renderAt("/orgs");

  await screen.findByRole("link", { name: /Bakery.*deactivated/ });
  fireEvent.change(screen.getByRole("searchbox"), {
    target: { value: "Bak" },
  });

  await waitFor(() =>
    expect(get).toHaveBeenCalledWith("/v1/me/organisations", {
      params: { query: { search: "Bak" } },
    }),
  );
});

test("the list keeps the server's order, an administrator's own organisations first", async () => {
  vi.mocked(token).mockResolvedValue("t1");
  stubGet({
    "/v1/me/organisations": {
      platform: true,
      organisations: [
        { ...bakery, active: true, employee: true, roles: ["Owner"] },
        { ...coffee, employee: false, roles: [] },
      ],
    },
  });

  renderAt("/orgs");

  await screen.findByRole("link", { name: /Bakery/ });
  expect(
    screen.getAllByRole("link").map((a) => a.getAttribute("href")),
  ).toEqual(["/orgs/o2", "/orgs/o1"]);
});
