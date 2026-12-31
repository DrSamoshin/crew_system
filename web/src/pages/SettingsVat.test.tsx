import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, expect, test, vi } from "vitest";

import { client } from "../lib/client";
import { STORAGE_KEY } from "../lib/language";
import { token } from "../lib/session";
import { renderAt, stubGet } from "../test/render";
import { choices, choose, shown } from "../test/select";

vi.mock("../lib/session", () => ({
  token: vi.fn(),
  signOut: vi.fn(),
  userId: vi.fn(),
}));

beforeEach(() => {
  vi.useFakeTimers({ toFake: ["Date"] });
  vi.setSystemTime(new Date("2026-12-15T12:00:00Z"));
});

afterEach(() => {
  vi.useRealTimers();
  window.localStorage.clear();
  vi.restoreAllMocks();
});

const stopped = { id: "v3", month: "2027-06", pays: false, rate: "0.00" };
const raised = { id: "v2", month: "2027-01", pays: true, rate: "21.00" };
const first = { id: "v1", month: "2026-03", pays: true, rate: "9.50" };
const edit = ["org.settings.view", "org.settings.edit"];

function show(rights: string[], vat: object, on = true) {
  vi.mocked(token).mockResolvedValue("t1");
  stubGet({
    "/v1/me/organisations": {
      platform: false,
      organisations: [
        {
          id: "o1",
          name: "Northside Coffee",
          active: true,
          employee: true,
          roles: ["Owner"],
        },
      ],
    },
    "/v1/orgs/{org_id}/me/access": {
      employee_id: "e1",
      rights: rights.map((right) => ({ right, via_platform_role: false })),
      points: [],
    },
    "/v1/orgs/{org_id}/settings": {
      name: "Northside Coffee",
      vacation_norms: [],
      ...vat,
    },
  });
  renderAt("/orgs/o1/settings", { vat: on });
}

async function section(title = "VAT"): Promise<HTMLElement> {
  const heading = await screen.findByRole("heading", { name: title });
  return heading.closest("section") as HTMLElement;
}

async function open(): Promise<HTMLElement> {
  fireEvent.click(
    within(await section()).getByRole("button", {
      name: "Change from a month",
    }),
  );
  return screen.getByRole("dialog", { name: "Change the VAT" });
}

function answer(method: "PUT" | "DELETE", status: number, body: object) {
  return vi.spyOn(client, method).mockImplementation((async () => ({
    ...body,
    response: new Response(null, { status }),
  })) as never);
}

test("with vat off Settings has no VAT", async () => {
  show(edit, { vat: first, vat_changes: [first] }, false);
  await screen.findByRole("heading", { name: "Vacation norm" });
  expect(screen.queryByRole("heading", { name: "VAT" })).toBeNull();
});

test("never set, the organisation does not pay it", async () => {
  show(edit, { vat_changes: [] });
  const vat = within(await section());
  vat.getByText("Not paid");
  expect(vat.queryByText("History")).toBeNull();
  // The tax and the card fee are of another feature.
  expect(screen.queryByRole("heading", { name: "Tax" })).toBeNull();
});

test("paid and since when, the history, and Delete only by what has not begun", async () => {
  show(edit, { vat: first, vat_changes: [stopped, raised, first] });
  const vat = within(await section());
  vat.getByText("Paid, 9.5% offered");
  vat.getByText("In force since March 2026");
  const rows = vat.getAllByRole("listitem");
  expect(rows.map((r) => r.querySelector("span")?.textContent)).toEqual([
    "from June 2027 · Not paid",
    "January 2027 – May 2027 · Paid, 21% offered",
    "March 2026 – now · Paid, 9.5% offered",
  ]);
  expect(
    rows.map((r) => within(r).queryByRole("button", { name: "Delete" })),
  ).toEqual([expect.anything(), expect.anything(), null]);
});

test("without settings.edit it is read-only", async () => {
  show(["org.settings.view"], { vat: first, vat_changes: [raised, first] });
  const vat = within(await section());
  vat.getByText("Paid, 9.5% offered");
  expect(vat.queryByRole("button")).toBeNull();
});

test("VAT starts from a month to come only, and the dialog says what changes", async () => {
  show(edit, { vat_changes: [] });
  const put = answer("PUT", 200, { data: raised });
  const dialog = await open();
  const month = within(dialog).getByLabelText("From");
  expect(shown(month)).toBe("January 2027");
  const offered = choices(month);
  expect(offered[0]).toBe("January 2027");
  expect(offered).toHaveLength(12);
  within(dialog).getByText("From January 2027 sums are entered with a rate");
  within(dialog).getByText("The months before do not change");
  const save = within(dialog).getByRole("button", { name: "Save" });
  expect((save as HTMLButtonElement).disabled).toBe(true);
  const rate = within(dialog).getByLabelText("Rate offered, %");
  fireEvent.change(rate, { target: { value: "101" } });
  within(dialog).getByText("0 to 100, up to 2 decimals");
  expect((save as HTMLButtonElement).disabled).toBe(true);
  fireEvent.change(rate, { target: { value: "20,5" } });
  await choose(month, "February 2027");
  fireEvent.click(save);
  await waitFor(() =>
    expect(put).toHaveBeenCalledWith("/v1/orgs/{org_id}/vat/{month}", {
      params: { path: { org_id: "o1", month: "2027-02" } },
      body: { pays: true, rate: "20.5" },
    }),
  );
  await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
});

test("VAT is stopped from a month to come, with no rate", async () => {
  show(edit, { vat: first, vat_changes: [first] });
  const put = answer("PUT", 200, { data: stopped });
  const dialog = await open();
  fireEvent.click(within(dialog).getByRole("radio", { name: "Does not pay" }));
  expect(within(dialog).queryByLabelText("Rate offered, %")).toBeNull();
  within(dialog).getByText("From January 2027 sums are entered without a rate");
  fireEvent.click(within(dialog).getByRole("button", { name: "Save" }));
  await waitFor(() =>
    expect(put).toHaveBeenCalledWith("/v1/orgs/{org_id}/vat/{month}", {
      params: { path: { org_id: "o1", month: "2027-01" } },
      body: { pays: false },
    }),
  );
});

test("a month that has begun meanwhile is refused with its reason", async () => {
  show(edit, { vat: first, vat_changes: [first] });
  answer("PUT", 409, { error: { code: "vat_month" } });
  const dialog = await open();
  fireEvent.click(within(dialog).getByRole("button", { name: "Save" }));
  await within(dialog).findByText(
    "VAT starts, stops and changes its rate only from a month to come. To stop it, choose a month to come.",
  );
});

test("Delete removes a change that has not begun", async () => {
  show(edit, { vat: first, vat_changes: [raised, first] });
  const del = answer("DELETE", 204, {});
  fireEvent.click(
    within(await section()).getByRole("button", { name: "Delete" }),
  );
  const dialog = screen.getByRole("dialog", {
    name: "Delete the VAT from January 2027?",
  });
  fireEvent.click(within(dialog).getByRole("button", { name: "Delete" }));
  await waitFor(() =>
    expect(del).toHaveBeenCalledWith("/v1/orgs/{org_id}/vat/{month}", {
      params: { path: { org_id: "o1", month: "2027-01" } },
    }),
  );
});

test("the section is in Russian too", async () => {
  window.localStorage.setItem(STORAGE_KEY, "ru");
  show(edit, { vat: first, vat_changes: [first] });
  within(await section("НДС")).getByText("Платит, предлагается ставка 9,5%");
});
