import {
  act,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { createMemoryRouter, Link, RouterProvider } from "react-router";
import { beforeEach, expect, test, vi } from "vitest";

import { backToList, forgetLists, useListPlace, useListView } from "./listView";

const KINDS = ["all", "products"] as const;

function List() {
  const [view, set] = useListView({ search: "", kind: KINDS, hidden: false });
  useListPlace(true);
  return (
    <>
      <Link to="/list">Menu</Link>
      <Link to="/list/1">Card</Link>
      <input
        aria-label="Search"
        value={view.search}
        onChange={(e) => set({ search: e.target.value })}
      />
      <button type="button" onClick={() => set({ kind: "products" })}>
        Products
      </button>
      <button type="button" onClick={() => set({ hidden: !view.hidden })}>
        Hidden
      </button>
      <output>{JSON.stringify(view)}</output>
    </>
  );
}

function Card() {
  return <Link {...backToList("/list")}>Over the card</Link>;
}

function open(address: string) {
  const router = createMemoryRouter(
    [
      { path: "/list", element: <List /> },
      { path: "/list/:id", element: <Card /> },
    ],
    { initialEntries: [address] },
  );
  render(<RouterProvider router={router} />);
  return router;
}

const shown = () =>
  JSON.parse(screen.getByRole("status").textContent ?? "") as unknown;
const nothing = { search: "", kind: "all", hidden: false };

function scrolled(y: number) {
  Object.defineProperty(window, "scrollY", { value: y, configurable: true });
}

beforeEach(() => {
  window.sessionStorage.clear();
  scrolled(0);
  vi.spyOn(window, "scrollTo").mockImplementation(((_x: number, y: number) =>
    scrolled(y)) as never);
});

test("what is chosen stands in the address, what is not is left out, other parameters stay", async () => {
  const router = open("/list?month=2026-11");
  fireEvent.change(screen.getByLabelText("Search"), {
    target: { value: "cro" },
  });
  fireEvent.click(screen.getByText("Products"));
  fireEvent.click(screen.getByText("Hidden"));
  await waitFor(() =>
    expect(router.state.location.search).toBe(
      "?month=2026-11&search=cro&kind=products&hidden=true",
    ),
  );
  fireEvent.click(screen.getByText("Hidden"));
  fireEvent.change(screen.getByLabelText("Search"), { target: { value: "" } });
  await waitFor(() =>
    expect(router.state.location.search).toBe("?month=2026-11&kind=products"),
  );
});

test("an address opens its view; a value it does not know is the first one", () => {
  open("/list?search=cro&kind=nonsense&hidden=true");
  expect(shown()).toEqual({ search: "cro", kind: "all", hidden: true });
});

test("the link over a card and Back bring the same view and place", async () => {
  const router = open("/list");
  fireEvent.change(screen.getByLabelText("Search"), {
    target: { value: "cro" },
  });
  await waitFor(() => expect(router.state.location.search).toBe("?search=cro"));
  scrolled(700);
  fireEvent.scroll(window);

  fireEvent.click(screen.getByText("Card"));
  await screen.findByText("Over the card");
  scrolled(0);
  fireEvent.click(screen.getByText("Over the card"));
  await screen.findByRole("status");
  expect(shown()).toEqual({ ...nothing, search: "cro" });
  expect(window.scrollY).toBe(700);

  fireEvent.click(screen.getByText("Card"));
  await screen.findByText("Over the card");
  scrolled(0);
  await act(() => router.navigate(-1));
  await screen.findByRole("status");
  expect(shown()).toEqual({ ...nothing, search: "cro" });
  expect(window.scrollY).toBe(700);
});

test("the menu opens the list with nothing chosen, over the list itself too, and Back returns", async () => {
  const router = open("/list?search=cro");
  fireEvent.click(screen.getByText("Menu"));
  await waitFor(() => expect(shown()).toEqual(nothing));
  expect(window.scrollTo).not.toHaveBeenCalled();
  await act(() => router.navigate(-1));
  expect(shown()).toEqual({ ...nothing, search: "cro" });
});

test("a list never looked at, or forgotten on signing out, opens with nothing chosen", () => {
  expect(backToList("/list").to).toBe("/list");
  open("/list?search=cro");
  expect(backToList("/list").to).toBe("/list?search=cro");
  forgetLists();
  expect(backToList("/list").to).toBe("/list");
});
