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
const discounts = [
  {
    id: "d1",
    name: "Neighbours",
    kind: "percent",
    value: "10.00",
    hidden: false,
    used: true,
  },
  {
    id: "d2",
    name: "Own cup",
    kind: "amount",
    value: "0.30",
    hidden: false,
    used: false,
  },
  {
    id: "d3",
    name: "Old campaign",
    kind: "percent",
    value: "15.00",
    hidden: true,
    used: true,
  },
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
    "/v1/orgs/{org_id}/discounts": discounts,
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
  (await screen.findByText("Neighbours")).closest("section") as HTMLElement;

test("Settings show Discounts, each with its name and its percentage or sum, a hidden one marked", async () => {
  stub();
  renderAt("/orgs/o1/settings", { discountsAndTags: true });
  const card = await section();
  await scrollsAlone(within(card).getByRole("list"));
  within(card).getByText("Discounts");
  within(card).getByText("10%");
  within(card).getByText("0.30");
  within(card).getByText("Old campaign");
  within(card).getByText("Hidden");
  // Every shown one is hidden, an unused one also deleted, a hidden one shown again.
  const row = (name: string) =>
    within(card).getByText(name).closest("li") as HTMLElement;
  within(row("Neighbours")).getByRole("button", { name: "Hide" });
  expect(
    within(row("Neighbours")).queryByRole("button", { name: "Delete" }),
  ).toBeNull();
  within(row("Own cup")).getByRole("button", { name: "Hide" });
  within(row("Own cup")).getByRole("button", { name: "Delete" });
  within(row("Old campaign")).getByRole("button", { name: "Show again" });
  within(row("Old campaign")).getByRole("button", { name: "Change" });
});

test("Add takes a name and a percentage or a sum", async () => {
  stub();
  const post = vi
    .spyOn(client, "POST")
    .mockImplementation(ok(discounts[0], 201));
  renderAt("/orgs/o1/settings", { discountsAndTags: true });
  const card = await section();
  const [add] = within(card).getAllByRole("button", { name: "Add" });
  fireEvent.click(add as HTMLElement);
  const dialog = screen.getByRole("dialog", { name: "New discount" });
  fireEvent.change(within(dialog).getByLabelText("Name"), {
    target: { value: "Birthday" },
  });
  const submit = within(dialog).getByRole("button", { name: "Add" });
  fireEvent.change(within(dialog).getByLabelText("How much"), {
    target: { value: "120" },
  });
  expect((submit as HTMLButtonElement).disabled).toBe(true);
  fireEvent.click(within(dialog).getByRole("radio", { name: "Sum" }));
  expect((submit as HTMLButtonElement).disabled).toBe(false);
  fireEvent.change(within(dialog).getByLabelText("How much"), {
    target: { value: "5,5" },
  });
  fireEvent.click(submit);
  await waitFor(() =>
    expect(post).toHaveBeenCalledWith("/v1/orgs/{org_id}/discounts", {
      params: { path: { org_id: "o1" } },
      body: { name: "Birthday", kind: "amount", value: "5.5" },
    }),
  );
});

test("Change keeps whether it is hidden; Hide sends it hidden", async () => {
  stub();
  const put = vi.spyOn(client, "PUT").mockImplementation(ok(discounts[0]));
  renderAt("/orgs/o1/settings", { discountsAndTags: true });
  const card = await section();
  const row = within(card).getByText("Neighbours").closest("li") as HTMLElement;
  fireEvent.click(within(row).getByRole("button", { name: "Change" }));
  const dialog = screen.getByRole("dialog", { name: "Change the discount" });
  fireEvent.change(within(dialog).getByLabelText("How much"), {
    target: { value: "12" },
  });
  fireEvent.click(within(dialog).getByRole("button", { name: "Save" }));
  await waitFor(() =>
    expect(put).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/discounts/{discount_id}",
      {
        params: { path: { org_id: "o1", discount_id: "d1" } },
        body: {
          name: "Neighbours",
          kind: "percent",
          value: "12",
          hidden: false,
        },
      },
    ),
  );
  fireEvent.click(within(row).getByRole("button", { name: "Hide" }));
  await waitFor(() =>
    expect(put).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/discounts/{discount_id}",
      {
        params: { path: { org_id: "o1", discount_id: "d1" } },
        body: {
          name: "Neighbours",
          kind: "percent",
          value: "10.00",
          hidden: true,
        },
      },
    ),
  );
});

test("an unused discount is deleted after asking; a refusal is shown", async () => {
  stub();
  const del = vi.spyOn(client, "DELETE").mockImplementation((async () => ({
    data: undefined,
    error: { code: "discount_used" },
    response: new Response(null, { status: 409 }),
  })) as never);
  renderAt("/orgs/o1/settings", { discountsAndTags: true });
  const card = await section();
  const row = within(card).getByText("Own cup").closest("li") as HTMLElement;
  fireEvent.click(within(row).getByRole("button", { name: "Delete" }));
  const confirm = screen.getByRole("dialog", { name: "Delete Own cup?" });
  fireEvent.click(within(confirm).getByRole("button", { name: "Delete" }));
  await waitFor(() =>
    expect(del).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/discounts/{discount_id}",
      { params: { path: { org_id: "o1", discount_id: "d2" } } },
    ),
  );
  await within(confirm).findByText(
    "An order has already taken this discount, so it cannot be deleted. Hide it instead.",
  );
});

test("without settings.edit the list is read only", async () => {
  stub(["org.settings.view"]);
  renderAt("/orgs/o1/settings", { discountsAndTags: true });
  const card = await section();
  expect(within(card).queryAllByRole("button")).toHaveLength(0);
});

test("on a phone a row opens the discount, whose dialog hides it or deletes an unused one", async () => {
  stub();
  const put = vi.spyOn(client, "PUT").mockImplementation(ok(discounts[1]));
  renderAt("/orgs/o1/settings", { discountsAndTags: true });
  const card = await section();
  fireEvent.click(within(card).getByRole("button", { name: "Open Own cup" }));
  const dialog = screen.getByRole("dialog", { name: "Change the discount" });
  within(dialog).getByRole("button", { name: "Delete" });
  fireEvent.click(within(dialog).getByRole("button", { name: "Hide" }));
  await waitFor(() =>
    expect(put).toHaveBeenCalledWith(
      "/v1/orgs/{org_id}/discounts/{discount_id}",
      {
        params: { path: { org_id: "o1", discount_id: "d2" } },
        body: { name: "Own cup", kind: "amount", value: "0.3", hidden: true },
      },
    ),
  );
});

test("without the feature there are no discounts in Settings", async () => {
  const get = stub();
  renderAt("/orgs/o1/settings");
  await screen.findByLabelText("Organisation name");
  expect(screen.queryByText("Discounts")).toBeNull();
  expect(get).not.toHaveBeenCalledWith(
    "/v1/orgs/{org_id}/discounts",
    expect.anything(),
  );
});

test("the texts are in Russian", async () => {
  window.localStorage.setItem("crew.language", "ru");
  stub();
  renderAt("/orgs/o1/settings", { discountsAndTags: true });
  const card = await section();
  within(card).getByText("Скидки");
  within(card).getByText("Скрыта");
});
