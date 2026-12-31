import { act, fireEvent } from "@testing-library/react";
import { expect } from "vitest";

// What a user does with a Select of the pages (components/ui/Select.tsx), on a desktop. `field` is what
// getByLabelText or getByRole("combobox") finds while its list is closed.

const rows = (field: HTMLElement) => [
  ...(field.parentElement?.querySelectorAll<HTMLElement>('[role="option"]') ??
    []),
];
const nameOf = (row: HTMLElement) =>
  row.querySelector(".text-body")?.textContent ?? "";

/** What the field shows: the choice, or "" with search and the placeholder without it. */
export function shown(field: HTMLElement): string {
  return field instanceof HTMLInputElement
    ? field.value
    : (field.textContent ?? "");
}

/** The names of the choices: the list is opened, read and closed. Not inside waitFor, as it changes the page. */
export function choices(field: HTMLElement): string[] {
  fireEvent.click(field);
  const names = rows(field).map(nameOf);
  // With no rows yet it has not opened, and Escape would close the dialog around it.
  if (field.getAttribute("aria-expanded") === "true") {
    fireEvent.keyDown(field, { key: "Escape" });
  }
  return names;
}

/** Opens the list again until `ready`, for a second at most: its rows may still be loading. */
async function read(field: HTMLElement, ready: (names: string[]) => boolean) {
  let names = choices(field);
  for (let i = 0; i < 100 && !ready(names); i++) {
    await act(() => new Promise<void>((done) => setTimeout(done, 10)));
    names = choices(field);
  }
  return names;
}

/** Waits until the list has the choice. */
export async function offered(field: HTMLElement, name: string) {
  expect(await read(field, (names) => names.includes(name))).toContain(name);
}

/** Waits until these are the choices, and no others. */
export async function offers(field: HTMLElement, names: string[]) {
  expect(
    await read(field, (now) => now.join("\n") === names.join("\n")),
  ).toEqual(names);
}

async function press(field: HTMLElement, name: string) {
  await offered(field, name);
  fireEvent.click(field);
  const row = rows(field).find((x) => nameOf(x) === name);
  fireEvent.click(row as HTMLElement);
}

/** Chooses by name from a short list of the system, once the choice is there: a list without search. */
export async function choose(field: HTMLElement, name: string) {
  expect(field, "a list without search").toBeInstanceOf(HTMLButtonElement);
  await press(field, name);
}

/** Chooses by name from what the organisation has or a long list, once the choice is there: a list with search. */
export async function chooseWithSearch(field: HTMLElement, name: string) {
  expect(field, "a list with search").toBeInstanceOf(HTMLInputElement);
  await press(field, name);
}
