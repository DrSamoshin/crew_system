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
import { scrollsAlone } from "../test/block";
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
  name: "Northside Coffee",
  active: true,
  employee: true,
  roles: ["Owner"],
};
const settings = {
  name: "Northside Coffee",
  vacation_norm: { id: "n1", days_per_year: 28, starts_on: "2026-01-01" },
  vacation_norms: [{ id: "n1", days_per_year: 28, starts_on: "2026-01-01" }],
};
const tags = [
  { id: "t1", name: "Regular guest", hidden: false, used: true },
  { id: "t2", name: "No sugar", hidden: false, used: false },
  { id: "t3", name: "Old campaign", hidden: true, used: true },
];

const edit = ["org.settings.view", "org.settings.edit"];

function stub(rights = edit) {
  vi.mocked(token).mockResolvedValue("t1");
  return stubGet({
    "/v1/me/organisations": { platform: false, organisations: [coffee] },
    "/v1/orgs/{org_id}/me/access": {
      employee_id: "e1",
      rights: rights.map((right) => ({ right, via_platform_role: false })),
      points: [],
    },
    "/v1/orgs/{org_id}/settings": settings,
    "/v1/orgs/{org_id}/discounts": [],
    "/v1/orgs/{org_id}/tags": tags,
  });
}

function ok(data: unknown = undefined, status = 200) {
  return (async () => ({
    data,
    error: undefined,
    response: new Response(null, { status }),
  })) as never;
}

const section = async () =>
  (await screen.findByText("Regular guest")).closest("section") as HTMLElement;

test("Settings show Tags with their names, a hidden one marked", async () => {
  stub();
  renderAt("/orgs/o1/settings", { discountsAndTags: true });
  const card = await section();
  await scrollsAlone(within(card).getByRole("list"));
  within(card).getByText("Tags");
  within(card).getByText("Hidden");
  const row = (name: string) =>
    within(card).getByText(name).closest("li") as HTMLElement;
  within(row("Regular guest")).getByRole("button", { name: "Rename" });
  within(row("Regular guest")).getByRole("button", { name: "Hide" });
  expect(
    within(row("Regular guest")).queryByRole("button", { name: "Delete" }),
  ).toBeNull();
  within(row("No sugar")).getByRole("button", { name: "Delete" });
  within(row("Old campaign")).getByRole("button", { name: "Show again" });
});

test("Add takes a name; Rename keeps whether it is hidden; Hide sends it hidden", async () => {
  stub();
  const post = vi.spyOn(client, "POST").mockImplementation(ok(tags[0], 201));
  const put = vi.spyOn(client, "PUT").mockImplementation(ok(tags[0]));
  renderAt("/orgs/o1/settings", { discountsAndTags: true });
  const card = await section();
  const [add] = within(card).getAllByRole("button", { name: "Add" });
  fireEvent.click(add as HTMLElement);
  const dialog = screen.getByRole("dialog", { name: "New tag" });
  fireEvent.change(within(dialog).getByLabelText("Name"), {
    target: { value: " Instagram " },
  });
  fireEvent.click(within(dialog).getByRole("button", { name: "Add" }));
  await waitFor(() =>
    expect(post).toHaveBeenCalledWith("/v1/orgs/{org_id}/tags", {
      params: { path: { org_id: "o1" } },
      body: { name: "Instagram" },
    }),
  );
  const row = within(card)
    .getByText("Regular guest")
    .closest("li") as HTMLElement;
  fireEvent.click(within(row).getByRole("button", { name: "Rename" }));
  const rename = screen.getByRole("dialog", { name: "Rename the tag" });
  fireEvent.change(within(rename).getByLabelText("Name"), {
    target: { value: "Regular" },
  });
  fireEvent.click(within(rename).getByRole("button", { name: "Save" }));
  await waitFor(() =>
    expect(put).toHaveBeenCalledWith("/v1/orgs/{org_id}/tags/{tag_id}", {
      params: { path: { org_id: "o1", tag_id: "t1" } },
      body: { name: "Regular", hidden: false },
    }),
  );
  fireEvent.click(within(row).getByRole("button", { name: "Hide" }));
  await waitFor(() =>
    expect(put).toHaveBeenCalledWith("/v1/orgs/{org_id}/tags/{tag_id}", {
      params: { path: { org_id: "o1", tag_id: "t1" } },
      body: { name: "Regular guest", hidden: true },
    }),
  );
});

test("an unused tag is deleted after asking", async () => {
  stub();
  const del = vi.spyOn(client, "DELETE").mockImplementation(ok(undefined, 204));
  renderAt("/orgs/o1/settings", { discountsAndTags: true });
  const card = await section();
  const row = within(card).getByText("No sugar").closest("li") as HTMLElement;
  fireEvent.click(within(row).getByRole("button", { name: "Delete" }));
  const confirm = screen.getByRole("dialog", { name: "Delete No sugar?" });
  fireEvent.click(within(confirm).getByRole("button", { name: "Delete" }));
  await waitFor(() =>
    expect(del).toHaveBeenCalledWith("/v1/orgs/{org_id}/tags/{tag_id}", {
      params: { path: { org_id: "o1", tag_id: "t2" } },
    }),
  );
});

test("without settings.edit the list is read only", async () => {
  stub(["org.settings.view"]);
  renderAt("/orgs/o1/settings", { discountsAndTags: true });
  const card = await section();
  expect(within(card).queryAllByRole("button")).toHaveLength(0);
});

test("without the feature there are no tags in Settings", async () => {
  const get = stub();
  renderAt("/orgs/o1/settings");
  await screen.findByLabelText("Organisation name");
  expect(screen.queryByText("Tags")).toBeNull();
  expect(get).not.toHaveBeenCalledWith(
    "/v1/orgs/{org_id}/tags",
    expect.anything(),
  );
});

test("the texts are in Russian", async () => {
  window.localStorage.setItem("crew.language", "ru");
  stub();
  renderAt("/orgs/o1/settings", { discountsAndTags: true });
  const card = await section();
  within(card).getByText("Маркеры");
  expect(
    within(card).getAllByRole("button", { name: "Переименовать" }).length,
  ).toBeGreaterThan(0);
});
