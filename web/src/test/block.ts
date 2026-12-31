import { act, fireEvent, waitFor, within } from "@testing-library/react";
import { expect, onTestFinished, vi } from "vitest";

/** The list scrolls inside its block, under its head (docs/web/design.md#patterns). */
export async function scrollsInBlock(table: HTMLElement) {
  const block = table.parentElement as HTMLElement;
  expect(block.className.split(" ")).toContain("overflow-y-auto");
  await waitFor(() => expect(block.style.maxHeight).not.toBe(""));
  for (const head of within(table).getAllByRole("columnheader")) {
    expect(head.className.split(" ")).toContain("sticky");
  }
}

/** A list that is not a table scrolls inside itself, under the head that stands above it. */
export async function scrollsAlone(list: HTMLElement) {
  expect(list.className.split(" ")).toContain("md:overflow-y-auto");
  await waitFor(() => expect(list.style.maxHeight).not.toBe(""));
}

/** The row of totals stays in view at the bottom of the block. */
export function pinsTotal(row: HTMLElement) {
  expect(row.className.split(" ")).toEqual(
    expect.arrayContaining(["*:sticky", "*:bottom-0"]),
  );
}

/** What holds a control of the filters at the top of a phone. */
export function pinnedOnPhone(control: HTMLElement): HTMLElement {
  const holder = control.closest<HTMLElement>('[class*="max-md:sticky"]');
  if (holder === null) {
    throw new Error("the control is not pinned to the top of a phone");
  }
  expect(holder.className.split(" ")).toContain("max-md:top-0");
  return holder;
}

/** The window of a phone, until the test ends. */
export function onPhone() {
  vi.stubGlobal("matchMedia", () => ({
    matches: false,
    addEventListener: () => {},
    removeEventListener: () => {},
  }));
  onTestFinished(() => {
    vi.unstubAllGlobals();
  });
}

/** The only button of this name stands in the bar pinned to the bottom of a phone. */
export function pinnedToBottom(button: HTMLElement) {
  const bar = button.closest<HTMLElement>('[class*="fixed"]');
  if (bar === null) {
    throw new Error("the button is not pinned to the bottom of a phone");
  }
  expect(bar.className.split(" ")).toEqual(
    expect.arrayContaining(["inset-x-0", "bottom-0"]),
  );
  // Room under the last card, so that it is reached above the bar.
  expect(button.closest("section")?.className).toMatch(/max-md:pb-/);
}

/**
 * The list keeps the place in its block: scrolled there, left for a card by `open` and come back to with the
 * browser's Back, it is where it was.
 */
export async function keepsPlace(
  router: { navigate: (delta: number) => Promise<void> },
  table: () => Promise<HTMLElement>,
  open: (table: HTMLElement) => Promise<void>,
) {
  const first = await table();
  await scrollsInBlock(first);
  const block = first.parentElement as HTMLElement;
  block.scrollTop = 240;
  fireEvent.scroll(block);
  await open(first);
  await act(() => router.navigate(-1));
  const again = (await table()).parentElement as HTMLElement;
  expect(again).not.toBe(block);
  await waitFor(() => expect(again.scrollTop).toBe(240));
}
