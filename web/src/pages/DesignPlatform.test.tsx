import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { presetPeriod } from "../components/AuditLog";
import { client } from "../lib/client";
import { token, userId } from "../lib/session";
import {
  onPhone,
  pinnedOnPhone,
  pinnedToBottom,
  scrollsInBlock,
} from "../test/block";
import { renderAt, stubGet } from "../test/render";
import { chooseWithSearch, offers } from "../test/select";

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
const renamed = {
  id: "r2",
  occurred_at: "2026-12-14T10:00:00Z",
  org_id: "o1",
  user_id: "u1234567890",
  action: "renameEmployee",
  target_type: "employees",
  target_id: "e1",
  actor: { kind: "user" },
  request: { name: "Anna K." },
  before: { "employees/e1": { display_name: "Anna", org_id: "o1" } },
  after: { "employees/e1": { display_name: "Anna K.", org_id: "o1" } },
};

function stub(edit: boolean, more: Record<string, unknown> = {}) {
  vi.mocked(token).mockResolvedValue("t1");
  vi.mocked(userId).mockResolvedValue("u1");
  return stubGet({
    "/v1/platform/organisations": [coffee, bakery],
    ...(edit && { "/v1/platform/registration-invitations": [valid, used] }),
    ...more,
  });
}

function stubSend(method: "POST" | "DELETE", data?: unknown) {
  return vi.spyOn(client, method).mockImplementation((async () => ({
    data,
    error: undefined,
    response: new Response(null, { status: data === undefined ? 204 : 201 }),
  })) as never);
}

test("the organisations list as a table with a search; Open enters one", async () => {
  const get = stub(false);
  renderAt("/platform");

  const table = await screen.findByRole("table");
  await scrollsInBlock(table);
  pinnedOnPhone(screen.getByRole("searchbox", { name: "Search by name" }));
  const row = within(table)
    .getByText("Coffee on Mira")
    .closest("tr") as HTMLElement;
  within(row).getByText("12");
  within(row).getByText("Working");
  expect(
    within(row).getByRole("link", { name: "Open" }).getAttribute("href"),
  ).toBe("/orgs/o1");
  within(
    within(table).getByText("Bakery").closest("tr") as HTMLElement,
  ).getByText("Deactivated");
  fireEvent.change(screen.getByRole("searchbox", { name: "Search by name" }), {
    target: { value: "Bak" },
  });
  await waitFor(() =>
    expect(get).toHaveBeenCalledWith("/v1/platform/organisations", {
      params: { query: { search: "Bak" } },
    }),
  );
  // Without orgs.edit nothing changes, and there is no Invitations item.
  expect(screen.queryByRole("button", { name: /More for/ })).toBeNull();
  expect(screen.queryByRole("link", { name: "Invitations" })).toBeNull();
});

test("the platform menu has no Requests item", async () => {
  stub(true);
  renderAt("/platform", { platformAdmin: true });

  const nav = (
    await screen.findAllByRole("navigation", { name: "Platform" })
  )[0] as HTMLElement;
  await within(nav).findByRole("link", { name: "Invitations" });
  expect(
    within(nav)
      .getAllByRole("link")
      .map((a) => a.textContent),
  ).toEqual(["Organisations", "Invitations", "Administrators", "Audit log"]);

  fireEvent.click(screen.getByRole("button", { name: "Open the menu" }));
  const menu = screen.getByRole("dialog", { name: "Menu" });
  within(menu).getByText("Crew Platform");
  within(menu).getByText("Every organisation · actions are recorded");
  expect(within(menu).queryByText("Requests")).toBeNull();
  within(menu).getByRole("link", { name: /Organisations I work in/ });
  within(menu).getByRole("button", { name: "Sign out" });
});

test("deactivating is confirmed by typing the organisation's name", async () => {
  stub(true);
  const post = stubSend("POST");
  renderAt("/platform");

  fireEvent.click(
    (
      await screen.findAllByRole("button", { name: "More for Coffee on Mira" })
    )[0] as HTMLElement,
  );
  fireEvent.click(screen.getByRole("button", { name: "Deactivate…" }));
  const dialog = screen.getByRole("dialog", {
    name: "Deactivate Coffee on Mira?",
  });
  within(dialog).getByText(/Its 12 employees lose access at once/);
  const deactivate = within(dialog).getByRole("button", { name: "Deactivate" });
  expect((deactivate as HTMLButtonElement).disabled).toBe(true);
  fireEvent.change(
    within(dialog).getByLabelText("Type Coffee on Mira to confirm"),
    {
      target: { value: "Coffee on Mira" },
    },
  );
  fireEvent.click(deactivate);
  await waitFor(() =>
    expect(post).toHaveBeenCalledWith(
      "/v1/platform/organisations/{org_id}/deactivate",
      { params: { path: { org_id: "o1" } } },
    ),
  );

  fireEvent.click(
    screen.getAllByRole("button", {
      name: "More for Bakery",
    })[0] as HTMLElement,
  );
  fireEvent.click(screen.getByRole("button", { name: "Reactivate" }));
  await waitFor(() =>
    expect(post).toHaveBeenCalledWith(
      "/v1/platform/organisations/{org_id}/reactivate",
      { params: { path: { org_id: "o2" } } },
    ),
  );
});

test("registration invitations list with their statuses and are created and revoked", async () => {
  stub(true);
  const post = vi.spyOn(client, "POST").mockImplementation((async (
    path: string,
  ) =>
    path === "/v1/platform/registration-invitations"
      ? {
          data: {
            ...valid,
            id: "i3",
            code: "NEW0000001",
            link: "https://crew.example/register/NEW0000001",
          },
          error: undefined,
          response: new Response(null, { status: 201 }),
        }
      : {
          data: undefined,
          error: undefined,
          response: new Response(null, { status: 204 }),
        }) as never);
  renderAt("/platform/invitations");

  const table = await screen.findByRole("table");
  await scrollsInBlock(table);
  const validRow = within(table)
    .getByText("K7Q2M9XW4H")
    .closest("tr") as HTMLElement;
  within(validRow).getByText("Valid");
  const usedRow = within(table)
    .getByText("USED000001")
    .closest("tr") as HTMLElement;
  within(usedRow).getByText("Used");
  expect(
    within(usedRow)
      .getByRole("link", { name: /Coffee on Mira/ })
      .getAttribute("href"),
  ).toBe("/orgs/o1");

  fireEvent.click(screen.getByRole("button", { name: /Create invitation/ }));
  expect(
    await screen.findByText(
      "Invitation created — send this link to the future owner",
    ),
  ).toBeTruthy();
  expect((screen.getByLabelText("Link") as HTMLInputElement).value).toBe(
    "https://crew.example/register/NEW0000001",
  );
  expect((screen.getByLabelText("Code") as HTMLInputElement).value).toBe(
    "NEW0000001",
  );

  fireEvent.click(within(validRow).getByRole("button", { name: "Revoke" }));
  const confirm = screen.getByRole("dialog", { name: "Revoke K7Q2M9XW4H?" });
  fireEvent.click(within(confirm).getByRole("button", { name: "Revoke" }));
  await waitFor(() =>
    expect(post).toHaveBeenCalledWith(
      "/v1/platform/registration-invitations/{invitation_id}/revoke",
      { params: { path: { invitation_id: "i1" } } },
    ),
  );
});

test("administrators: never removing oneself; others removed after a confirmation; appointed by search", async () => {
  stub(true, {
    "/v1/platform/administrators": [
      { id: "u1", name: "Darius", email: "darius@example.com" },
      { id: "u2", name: "Ona", email: "ona@example.com" },
    ],
    "/v1/platform/users": [
      { id: "u3", name: "Ieva", email: "ieva@example.com" },
    ],
  });
  const del = stubSend("DELETE");
  const post = stubSend("POST");
  renderAt("/platform/administrators", { platformAdmin: true });

  const table = await screen.findByRole("table");
  await scrollsInBlock(table);
  const me = within(table).getByText("Darius").closest("tr") as HTMLElement;
  await within(me).findByText("Cannot remove yourself");
  within(me).getByText("You");
  const ona = within(table).getByText("Ona").closest("tr") as HTMLElement;
  fireEvent.click(within(ona).getByRole("button", { name: "Remove" }));
  const dialog = screen.getByRole("dialog", { name: "Remove Ona?" });
  fireEvent.click(within(dialog).getByRole("button", { name: "Remove" }));
  await waitFor(() =>
    expect(del).toHaveBeenCalledWith("/v1/platform/administrators/{user_id}", {
      params: { path: { user_id: "u2" } },
    }),
  );

  fireEvent.change(
    screen.getByRole("searchbox", { name: "Appoint an administrator" }),
    {
      target: { value: "iev" },
    },
  );
  const ieva = await screen.findByRole("listitem", { name: "Ieva" });
  fireEvent.click(within(ieva).getByRole("button", { name: "Appoint" }));
  await waitFor(() =>
    expect(post).toHaveBeenCalledWith("/v1/platform/administrators", {
      body: { user_id: "u3" },
    }),
  );
});

test("the platform is shown only to a platform role", async () => {
  vi.mocked(token).mockResolvedValue("t1");
  stubGet({});
  renderAt("/platform");

  expect(
    await screen.findByText(/for the platform's administrators/),
  ).toBeTruthy();
});

test("in Russian the platform's texts and dates follow the language; Administrator keeps its name", async () => {
  window.localStorage.setItem("crew.language", "ru");
  stub(true);
  renderAt("/platform", { platformAdmin: true, languages: true });

  await screen.findByRole("heading", { name: "Организации" });
  const table = await screen.findByRole("table");
  within(table).getByText("Создана 1 дек. 2026");
  within(table).getByText("Работает");
  within(table).getByText("Деактивирована");
  const nav = screen.getAllByRole("navigation", { name: "Платформа" })[0];
  within(nav as HTMLElement).getByRole("link", { name: "Журнал действий" });
  within(nav as HTMLElement).getByRole("link", { name: "Приглашения" });
  // The fixed role keeps its name: the user menu says who the user is.
  fireEvent.click(screen.getByRole("button", { name: "Ваше меню" }));
  screen.getByText("Administrator платформы");
  screen.getByRole("button", { name: "Выйти" });
});

test("in Russian deactivating counts the employees in the language's plural", async () => {
  window.localStorage.setItem("crew.language", "ru");
  stub(true);
  renderAt("/platform", { languages: true });

  const table = await screen.findByRole("table");
  const row = within(table)
    .getByText("Coffee on Mira")
    .closest("tr") as HTMLElement;
  fireEvent.click(
    within(row).getByRole("button", { name: "Ещё для Coffee on Mira" }),
  );
  fireEvent.click(screen.getByRole("button", { name: "Деактивировать…" }));
  const dialog = await screen.findByRole("dialog");
  within(dialog).getByText(/^Её 12 сотрудников сразу теряют доступ;/);
});

test("in Russian the invitations' dates follow the language", async () => {
  window.localStorage.setItem("crew.language", "ru");
  stub(true);
  renderAt("/platform/invitations", { languages: true });

  await screen.findByRole("heading", { name: "Приглашения на регистрацию" });
  const table = await screen.findByRole("table");
  within(table).getByText("Создано 14 дек. 2026 · истекает 28 дек. 2026");
  within(table).getByText("Действует");
});

/** The reads of the log so far, by their query. */
function reads(get: ReturnType<typeof stub>) {
  const calls = get.mock.calls as unknown as [
    string,
    { params: { query: Record<string, string> } },
  ][];
  return calls
    .filter(([path]) => path === "/v1/platform/audit-records")
    .map(([, options]) => options.params.query);
}

test("the log is read on choosing, with no Apply button", async () => {
  const get = stub(true, {
    "/v1/platform/audit-records": [renamed],
    "/v1/platform/audit-actors": [
      { id: "u1234567890", name: "Anna Admin" },
      { id: "u2", name: "Boris" },
    ],
    "/v1/platform/audit-actions": ["renameEmployee"],
  });
  renderAt("/platform/audit-log");

  const record = await screen.findByRole("listitem", {
    name: "renameEmployee 2026-12-14T10:00:00Z",
  });
  // The records scroll inside their block, under the head of the list.
  const block = record.parentElement as HTMLElement;
  expect(block.className.split(" ")).toContain("md:overflow-y-auto");
  await waitFor(() => expect(block.style.maxHeight).not.toBe(""));
  expect(block.firstElementChild?.className.split(" ")).toContain("sticky");
  pinnedOnPhone(screen.getByRole("form", { name: "Filters" }));
  // Who acted reads as a name.
  await within(record).findByText("Anna Admin");
  const filters = screen.getByRole("form", { name: "Filters" });
  expect(within(filters).queryByRole("button", { name: "Apply" })).toBeNull();
  expect(within(filters).queryByLabelText("Target table")).toBeNull();
  expect(reads(get)).toHaveLength(1);

  await chooseWithSearch(
    within(filters).getByLabelText("Organisation"),
    "Coffee on Mira",
  );
  await waitFor(() => expect(reads(get).at(-1)).toEqual({ org_id: "o1" }));
  // Who acted is listed within the chosen organisation.
  await waitFor(() =>
    expect(get).toHaveBeenCalledWith("/v1/platform/audit-actors", {
      params: { query: { org_id: "o1" } },
    }),
  );

  // The actions are listed within the chosen organisation too.
  await waitFor(() =>
    expect(get).toHaveBeenCalledWith("/v1/platform/audit-actions", {
      params: { query: { org_id: "o1" } },
    }),
  );
});

test("the action is a list from the API; choosing one reads the log once", async () => {
  const get = stub(true, {
    "/v1/platform/audit-records": [renamed],
    "/v1/platform/audit-actors": [],
    "/v1/platform/audit-actions": ["giveRole", "renameEmployee"],
  });
  renderAt("/platform/audit-log");

  await screen.findByRole("listitem", {
    name: "renameEmployee 2026-12-14T10:00:00Z",
  });
  const action = screen.getByLabelText("Action");
  await offers(action, ["All actions", "giveRole", "renameEmployee"]);
  await chooseWithSearch(action, "giveRole");
  await waitFor(() =>
    expect(reads(get).at(-1)).toEqual({ action: "giveRole" }),
  );
  expect(reads(get)).toHaveLength(2);
});

test("the period is read once when both ends are chosen, and a preset on one click", async () => {
  const get = stub(true, {
    "/v1/platform/audit-records": [renamed],
    "/v1/platform/audit-actors": [],
    "/v1/platform/audit-actions": [],
  });
  renderAt("/platform/audit-log");

  await screen.findByRole("listitem", {
    name: "renameEmployee 2026-12-14T10:00:00Z",
  });
  const filters = screen.getByRole("form", { name: "Filters" });
  expect(within(filters).queryByLabelText("From")).toBeNull();
  const field = within(filters).getByRole("button", { name: "Period" });
  fireEvent.click(field);
  const calendar = screen.getByRole("dialog", { name: "Period" });
  const now = new Date();
  const p = (n: number) => String(n).padStart(2, "0");
  const ym = `${now.getFullYear()}-${p(now.getMonth() + 1)}`;
  // The later end first: the period is put in order.
  fireEvent.click(within(calendar).getByRole("button", { name: `${ym}-05` }));
  expect(reads(get)).toHaveLength(1);
  fireEvent.click(within(calendar).getByRole("button", { name: `${ym}-02` }));
  await waitFor(() => expect(reads(get)).toHaveLength(2));
  expect(reads(get).at(-1)).toEqual({
    from: new Date(`${ym}-02T00:00:00`).toISOString(),
    to: new Date(`${ym}-06T00:00:00`).toISOString(),
  });
  expect(screen.queryByRole("dialog", { name: "Period" })).toBeNull();

  fireEvent.click(field);
  fireEvent.click(
    within(screen.getByRole("dialog", { name: "Period" })).getByRole("button", {
      name: "Today",
    }),
  );
  await waitFor(() => expect(reads(get)).toHaveLength(3));
  const today = new Date(now.getFullYear(), now.getMonth(), now.getDate());
  const tomorrow = new Date(today);
  tomorrow.setDate(tomorrow.getDate() + 1);
  expect(reads(get).at(-1)).toEqual({
    from: today.toISOString(),
    to: tomorrow.toISOString(),
  });

  // Every preset applies on one click, each a single read. A preset whose days are those just read (on the
  // 30th of a 31-day month the last 30 days are this month) is answered from what was read: no new read.
  let expected = 3;
  let lastFrom = reads(get).at(-1)?.from;
  for (const [preset, name] of [
    ["last7", "Last 7 days"],
    ["last30", "Last 30 days"],
    ["thisMonth", "This month"],
  ] as const) {
    const from = new Date(
      `${presetPeriod(preset, now).from}T00:00:00`,
    ).toISOString();
    if (from !== lastFrom) {
      expected++;
    }
    lastFrom = from;
    fireEvent.click(field);
    fireEvent.click(
      within(screen.getByRole("dialog", { name: "Period" })).getByRole(
        "button",
        { name },
      ),
    );
    await waitFor(() => expect(reads(get)).toHaveLength(expected));
    expect(reads(get).at(-1)?.to).toBe(tomorrow.toISOString());
  }
});

test("who acted is a list searched by name; choosing one reads the log by their id", async () => {
  const get = stub(true, {
    "/v1/platform/audit-records": [renamed],
    "/v1/platform/audit-actors": [
      { id: "u1234567890", name: "Anna Admin" },
      { id: "u2", name: "Boris" },
    ],
    "/v1/platform/audit-actions": ["renameEmployee"],
  });
  renderAt("/platform/audit-log");

  await screen.findByRole("listitem", {
    name: "renameEmployee 2026-12-14T10:00:00Z",
  });
  const filters = screen.getByRole("form", { name: "Filters" });
  const whoActed = within(filters).getByLabelText("Who acted");
  await offers(whoActed, ["Anyone", "Anna Admin", "Boris"]);
  const before = reads(get).length;
  fireEvent.change(whoActed, { target: { value: "bor" } });
  // The search only narrows the list.
  expect(
    within(filters).queryByRole("option", { name: "Anna Admin" }),
  ).toBeNull();
  expect(reads(get)).toHaveLength(before);
  fireEvent.click(within(filters).getByRole("option", { name: "Boris" }));
  await waitFor(() => expect(reads(get).at(-1)).toEqual({ user_id: "u2" }));
  expect(reads(get)).toHaveLength(before + 1);
});

test("the target is read on Enter or on leaving it, never per keystroke", async () => {
  const get = stub(true, {
    "/v1/platform/audit-records": [renamed],
    "/v1/platform/audit-actors": [],
    "/v1/platform/audit-actions": [],
  });
  renderAt("/platform/audit-log");

  await screen.findByRole("listitem", {
    name: "renameEmployee 2026-12-14T10:00:00Z",
  });
  const target = screen.getByLabelText("Target id");
  fireEvent.change(target, { target: { value: "e" } });
  fireEvent.change(target, { target: { value: "e1" } });
  expect(reads(get)).toHaveLength(1);
  fireEvent.keyDown(target, { key: "Enter" });
  await waitFor(() => expect(reads(get).at(-1)).toEqual({ target_id: "e1" }));
  fireEvent.change(target, { target: { value: "e2" } });
  fireEvent.blur(target);
  await waitFor(() => expect(reads(get).at(-1)).toEqual({ target_id: "e2" }));
  expect(reads(get)).toHaveLength(3);
});

test("a record's target or who acted sets that filter", async () => {
  const get = stub(true, {
    "/v1/platform/audit-records": [renamed],
    "/v1/platform/audit-actors": [{ id: "u1234567890", name: "Anna Admin" }],
    "/v1/platform/audit-actions": [],
  });
  renderAt("/platform/audit-log");

  const record = await screen.findByRole("listitem", {
    name: "renameEmployee 2026-12-14T10:00:00Z",
  });
  fireEvent.click(
    within(record).getByRole("button", { name: "Only this target’s history" }),
  );
  await waitFor(() => expect(reads(get).at(-1)).toEqual({ target_id: "e1" }));
  expect(reads(get)).toHaveLength(2);
  expect((screen.getByLabelText("Target id") as HTMLInputElement).value).toBe(
    "e1",
  );
  const again = await screen.findByRole("listitem", {
    name: "renameEmployee 2026-12-14T10:00:00Z",
  });
  fireEvent.click(
    await within(again).findByRole("button", {
      name: "Only Anna Admin’s records",
    }),
  );
  await waitFor(() =>
    expect(reads(get).at(-1)).toEqual({
      target_id: "e1",
      user_id: "u1234567890",
    }),
  );
  expect(reads(get)).toHaveLength(3);
});

test("a record opens to its before and after, and to its request", async () => {
  stub(true, {
    "/v1/platform/audit-records": [renamed],
    "/v1/platform/audit-actors": [],
    "/v1/platform/audit-actions": [],
  });
  renderAt("/platform/audit-log");

  const record = await screen.findByRole("listitem", {
    name: "renameEmployee 2026-12-14T10:00:00Z",
  });
  within(record).getByText("Coffee on Mira");
  fireEvent.click(within(record).getByRole("button", { expanded: false }));
  within(record).getByText("display_name");
  within(record).getByText("Anna");
  within(record).getByText("Anna K.");
  // Only the fields that changed.
  expect(within(record).queryByText("org_id")).toBeNull();
  fireEvent.click(
    within(record).getByRole("button", { name: /Show the request/ }),
  );
  within(record).getByText(/"name": "Anna K."/);
});

test("the log opens as its address says, read once; half a period is none", async () => {
  const get = stub(true, {
    "/v1/platform/audit-records": [renamed],
    "/v1/platform/audit-actors": [],
    "/v1/platform/audit-actions": ["renameEmployee"],
  });
  renderAt(
    "/platform/audit-log?action=renameEmployee&target_id=e1&from=2026-12-01",
  );
  await screen.findByRole("listitem", {
    name: "renameEmployee 2026-12-14T10:00:00Z",
  });
  expect(reads(get)).toEqual([{ action: "renameEmployee", target_id: "e1" }]);
  expect((screen.getByLabelText("Target id") as HTMLInputElement).value).toBe(
    "e1",
  );
});

test("on a phone Create invitation stays at the bottom", async () => {
  onPhone();
  stub(true);
  renderAt("/platform/invitations");

  pinnedToBottom(
    await screen.findByRole("button", { name: "Create invitation" }),
  );
});
