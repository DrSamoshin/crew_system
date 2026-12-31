import { fireEvent, render, screen, within } from "@testing-library/react";
import { type ComponentProps, useState } from "react";
import { afterEach, expect, test, vi } from "vitest";

import { en } from "../../lib/dictionaries/en";
import { ru } from "../../lib/dictionaries/ru";
import { Modal } from "./Dialog";
import { Select } from "./Select";

// Select with search, and Select on a phone (#1255). See docs/web/design.md#choosing-from-a-list.

const OPTIONS = [
  { value: "a", label: "Alpha one", detail: "First" },
  { value: "b", label: "Beta", detail: "Second" },
  { value: "g", label: "Big alpha", detail: "Third" },
];

type Props = Partial<ComponentProps<typeof Select>>;

function Field({ value: start = "", onChange, ...props }: Props) {
  const [value, setValue] = useState(start);
  return (
    <Select
      label="Letter"
      options={OPTIONS}
      search
      {...props}
      value={value}
      onChange={(next) => {
        setValue(next);
        onChange?.(next);
      }}
    />
  );
}

/** The window of a phone; returns what turns it into a desktop. */
function onPhone() {
  let desktop = false;
  const listeners = new Set<() => void>();
  vi.stubGlobal("matchMedia", () => ({
    get matches() {
      return desktop;
    },
    addEventListener: (_: string, listener: () => void) =>
      listeners.add(listener),
    removeEventListener: (_: string, listener: () => void) =>
      listeners.delete(listener),
  }));
  return () => {
    desktop = true;
    listeners.forEach((listener) => listener());
  };
}

afterEach(() => {
  vi.unstubAllGlobals();
});

const field = () =>
  screen.getByRole<HTMLInputElement>("combobox", { name: "Letter" });
const list = () => screen.queryByRole("listbox", { name: "Letter" });
const rows = () => screen.getAllByRole("option");
const names = () =>
  rows().map((row) => row.querySelector(".text-body")?.textContent);
const type = (into: HTMLElement, value: string) =>
  fireEvent.change(into, { target: { value } });

test("with search a press opens the whole list, the choice ticked, active and in the field", () => {
  render(<Field value="b" empty="All letters" />);
  expect(field().value).toBe("Beta");
  fireEvent.click(field());
  expect(names()).toEqual(["All letters", "Alpha one", "Beta", "Big alpha"]);
  expect(rows().map((row) => row.getAttribute("aria-selected"))).toEqual([
    "false",
    "false",
    "true",
    "false",
  ]);
  expect(field().getAttribute("aria-activedescendant")).toBe(rows()[2]?.id);
  // Its text is selected, so that typing replaces it; a second press leaves the list open.
  expect([field().selectionStart, field().selectionEnd]).toEqual([0, 4]);
  fireEvent.click(field());
  expect(list()).not.toBeNull();
});

test("typing opens the list and keeps what has the text anywhere in the name, in any case", () => {
  const onChange = vi.fn();
  render(<Field empty="All letters" onChange={onChange} />);
  type(field(), "ALPHA");
  expect(names()).toEqual(["Alpha one", "Big alpha"]);
  // The text found is not marked, and the second line is not searched.
  expect(rows()[0]?.querySelector("mark")).toBeNull();
  type(field(), "second");
  expect(screen.queryAllByRole("option")).toHaveLength(0);
  // With the text removed nothing is typed: the empty choice is back.
  type(field(), "");
  expect(names()).toEqual(["All letters", "Alpha one", "Beta", "Big alpha"]);
  expect(field().value).toBe("");
  expect(onChange).not.toHaveBeenCalled();
});

test("nothing that fits says so, and Enter then chooses nothing", () => {
  const onChange = vi.fn();
  render(<Field value="a" onChange={onChange} />);
  type(field(), "zzz");
  expect(screen.getByRole("status").textContent).toBe("Nothing found");
  expect(fireEvent.keyDown(field(), { key: "Enter" })).toBe(false);
  fireEvent.keyDown(field(), { key: "ArrowDown" });
  expect(onChange).not.toHaveBeenCalled();
  screen.getByRole("status");
  type(field(), "beta");
  fireEvent.keyDown(field(), { key: "Enter" });
  expect(onChange.mock.calls).toEqual([["b"]]);
  expect(en.common.nothingFound).toBe("Nothing found");
  expect(ru.common.nothingFound).toBe("Ничего не найдено");
});

test("leaving the field without a choice brings back what was chosen", () => {
  const onChange = vi.fn();
  render(<Field value="b" onChange={onChange} />);
  type(field(), "alp");
  expect(field().value).toBe("alp");
  fireEvent.blur(field());
  expect(field().value).toBe("Beta");
  expect(list()).toBeNull();
  type(field(), "alp");
  fireEvent.pointerDown(document.body);
  expect(field().value).toBe("Beta");
  fireEvent.click(field());
  expect(rows()).toHaveLength(3);
  expect(onChange).not.toHaveBeenCalled();
});

test("with search arrows, Enter and Escape work as without it", () => {
  const onChange = vi.fn();
  const onClose = vi.fn();
  const onSubmit = vi.fn((event: Event) => event.preventDefault());
  render(
    <Modal title="Form" onClose={onClose}>
      <form onSubmit={(event) => onSubmit(event.nativeEvent)}>
        <Field value="b" onChange={onChange} />
      </form>
    </Modal>,
  );
  fireEvent.keyDown(field(), { key: "ArrowDown" });
  expect(field().getAttribute("aria-activedescendant")).toBe(rows()[1]?.id);
  type(field(), "alpha");
  fireEvent.keyDown(field(), { key: "ArrowDown" });
  fireEvent.keyDown(field(), { key: "Escape" });
  expect(list()).toBeNull();
  expect(field().value).toBe("Beta");
  expect(onChange).not.toHaveBeenCalled();
  expect(onClose).not.toHaveBeenCalled();
  type(field(), "alpha");
  fireEvent.keyDown(field(), { key: "ArrowDown" });
  fireEvent.keyDown(field(), { key: "Enter" });
  expect(onChange.mock.calls).toEqual([["g"]]);
  expect(field().value).toBe("Big alpha");
  // Enter on a closed one opens it, as a button does, and does not send the form.
  expect(fireEvent.keyDown(field(), { key: "Enter" })).toBe(false);
  expect(list()).not.toBeNull();
  expect(onSubmit).not.toHaveBeenCalled();
});

test("a locked field with search is not typed in and does not open", () => {
  render(<Field value="a" locked hint="The only one" />);
  expect(field().readOnly).toBe(true);
  fireEvent.click(field());
  type(field(), "beta");
  expect(list()).toBeNull();
  expect(field().value).toBe("Alpha one");
});

test("on a phone a press opens a sheet with the name of the field, the search and the list", () => {
  onPhone();
  const onChange = vi.fn();
  render(<Field value="b" empty="All letters" onChange={onChange} />);
  expect(field().tagName).toBe("BUTTON");
  expect(field().textContent).toBe("Beta");
  fireEvent.click(field());
  const sheet = screen.getByRole("dialog", { name: "Letter" });
  within(sheet).getByRole("heading", { name: "Letter" });
  expect(names()).toEqual(["All letters", "Alpha one", "Beta", "Big alpha"]);
  expect(rows()[2]?.querySelector("svg")).not.toBeNull();
  expect(screen.getByText("Second").className).toContain("text-text-muted");
  // It is a list first: the focus, and so the keyboard of the phone, is not in the search.
  expect(document.activeElement).toBe(list());
  const search = within(sheet).getByRole<HTMLInputElement>("combobox");
  expect(search.value).toBe("");
  type(search, "ALPHA");
  expect(names()).toEqual(["Alpha one", "Big alpha"]);
  type(search, "zzz");
  expect(within(sheet).getByRole("status").textContent).toBe("Nothing found");
  type(search, "big");
  fireEvent.click(screen.getByText("Big alpha"));
  expect(onChange.mock.calls).toEqual([["g"]]);
  expect(screen.queryByRole("dialog")).toBeNull();
  expect(field().textContent).toBe("Big alpha");
  expect(document.activeElement).toBe(field());
});

test("on a phone the sheet without search has the list alone, moved over by the keyboard", () => {
  onPhone();
  const onChange = vi.fn();
  render(<Field value="a" search={false} onChange={onChange} />);
  fireEvent.click(field());
  const sheet = screen.getByRole("dialog", { name: "Letter" });
  expect(within(sheet).queryByRole("combobox")).toBeNull();
  expect(within(sheet).queryByRole("textbox")).toBeNull();
  const listbox = within(sheet).getByRole("listbox");
  fireEvent.keyDown(listbox, { key: "ArrowDown" });
  expect(listbox.getAttribute("aria-activedescendant")).toBe(rows()[1]?.id);
  fireEvent.keyDown(listbox, { key: "Enter" });
  expect(onChange.mock.calls).toEqual([["b"]]);
  expect(screen.queryByRole("dialog")).toBeNull();
});

test("closing the sheet changes nothing and leaves the dialog under it open", () => {
  onPhone();
  const onChange = vi.fn();
  const onClose = vi.fn();
  render(
    <Modal title="Form" onClose={onClose}>
      <Field value="b" onChange={onChange} />
    </Modal>,
  );
  const open = () => {
    fireEvent.click(field());
    const sheet = screen.getByRole("dialog", { name: "Letter" });
    type(within(sheet).getByRole("combobox"), "alpha");
    return sheet;
  };
  const closed = () => {
    expect(screen.queryByRole("dialog", { name: "Letter" })).toBeNull();
    screen.getByRole("dialog", { name: "Form" });
    expect(field().textContent).toBe("Beta");
  };
  fireEvent.click(within(open()).getByRole("button", { name: "Close" }));
  closed();
  fireEvent.keyDown(within(open()).getByRole("combobox"), { key: "Escape" });
  closed();
  open();
  fireEvent.click(screen.getByTestId("select-scrim"));
  closed();
  // What was typed is gone with the sheet.
  fireEvent.click(field());
  expect(rows()).toHaveLength(3);
  expect(onChange).not.toHaveBeenCalled();
  expect(onClose).not.toHaveBeenCalled();
});

test("a window that becomes a desktop closes the sheet", async () => {
  const toDesktop = onPhone();
  render(<Field value="b" />);
  fireEvent.click(field());
  toDesktop();
  await vi.waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  expect(field().tagName).toBe("INPUT");
  expect(list()).toBeNull();
});

test("Enter in the search of the sheet chooses only a row the arrows have marked", () => {
  onPhone();
  const onChange = vi.fn();
  render(<Field value="b" onChange={onChange} />);
  fireEvent.click(field());
  const sheet = screen.getByRole("dialog", { name: "Letter" });
  const search = within(sheet).getByRole("combobox");
  search.focus();
  type(search, "alpha");
  expect(search.getAttribute("aria-activedescendant")).toBeNull();
  fireEvent.keyDown(search, { key: "Enter" });
  // The keyboard of the phone goes away; the sheet and what was found stay.
  expect(document.activeElement).toBe(list());
  expect(names()).toEqual(["Alpha one", "Big alpha"]);
  expect(onChange).not.toHaveBeenCalled();
  // The first arrow marks the first row found, the next one moves on.
  fireEvent.keyDown(search, { key: "ArrowDown" });
  expect(rows()[0]?.className).toMatch(/(^| )bg-accent-subtle/);
  fireEvent.keyDown(search, { key: "ArrowDown" });
  expect(rows()[1]?.className).toMatch(/(^| )bg-accent-subtle/);
  fireEvent.keyDown(search, { key: "Enter" });
  expect(onChange.mock.calls).toEqual([["g"]]);
});

test("in the phone layout typing on the field or on the list goes to the search", () => {
  onPhone();
  render(<Field value="b" />);
  const search = () =>
    within(
      screen.getByRole("dialog", { name: "Letter" }),
    ).getByRole<HTMLInputElement>("combobox");
  fireEvent.keyDown(field(), { key: "p" });
  expect(search().value).toBe("p");
  expect(document.activeElement).toBe(search());
  expect(names()).toEqual(["Alpha one", "Big alpha"]);
  fireEvent.keyDown(search(), { key: "Escape" });
  fireEvent.click(field());
  fireEvent.keyDown(list() as HTMLElement, { key: "t" });
  expect(search().value).toBe("t");
  expect(names()).toEqual(["Beta"]);
});

test("Escape of an input method closes neither the list, nor the sheet, nor the dialog", () => {
  const onClose = vi.fn();
  const form = (
    <Modal title="Form" onClose={onClose}>
      <Field value="b" />
    </Modal>
  );
  const { unmount } = render(form);
  type(field(), "a");
  fireEvent.keyDown(field(), { key: "Escape", isComposing: true });
  expect(list()).not.toBeNull();
  unmount();
  onPhone();
  render(form);
  fireEvent.click(field());
  const sheet = screen.getByRole("dialog", { name: "Letter" });
  fireEvent.keyDown(within(sheet).getByRole("combobox"), {
    key: "Escape",
    isComposing: true,
  });
  expect(list()).not.toBeNull();
  expect(onClose).not.toHaveBeenCalled();
});

test("a list without choices opens only to say that what is typed finds nothing", () => {
  render(<Field options={[]} />);
  fireEvent.click(field());
  expect(screen.queryByRole("status")).toBeNull();
  type(field(), "a");
  screen.getByRole("status");
});

test("the sheet opens scrolled to the choice", () => {
  onPhone();
  vi.spyOn(Element.prototype, "clientHeight", "get").mockReturnValue(310);
  const options = Array.from({ length: 20 }, (_, i) => ({
    value: `${i}`,
    label: `Row ${i}`,
  }));
  render(<Field value="15" options={options} />);
  fireEvent.click(field());
  // Rows of 44 px, 8 px apart.
  expect(list()?.scrollTop).toBe(15 * 52 + 44 + 8 - 310);
});

// The fields of a product (#1333): the one list where typed text may become a value, and several choices.

test("the last row adds the typed name when no choice has it, in any case", () => {
  const onAdd = vi.fn();
  const onChange = vi.fn();
  render(<Field value="b" onChange={onChange} onAdd={onAdd} />);
  type(field(), "bet");
  expect(names()).toEqual(["Beta", "Add “bet”"]);
  type(field(), " BETA ");
  expect(names()).toEqual(["Beta"]);
  type(field(), " Gamma ");
  expect(names()).toEqual(["Add “Gamma”"]);
  // Leaving without a choice brings back what was chosen.
  fireEvent.blur(field());
  expect(field().value).toBe("Beta");
  expect(onAdd).not.toHaveBeenCalled();
  type(field(), " Gamma ");
  fireEvent.keyDown(field(), { key: "Enter" });
  expect(onAdd.mock.calls).toEqual([["Gamma"]]);
  expect(onChange).not.toHaveBeenCalled();
  expect(list()).toBeNull();
  expect(ru.common.addTyped).toBe("Добавить «{name}»");
});

test("several choices are chips, and the list stays open for the next one", () => {
  const onChange = vi.fn();
  render(<Field several={OPTIONS.slice(1, 2)} onChange={onChange} />);
  expect(field().value).toBe("");
  fireEvent.click(field());
  expect(rows().map((row) => row.getAttribute("aria-selected"))).toEqual([
    "false",
    "true",
    "false",
  ]);
  type(field(), "big");
  fireEvent.click(rows()[0] as HTMLElement);
  expect(onChange.mock.calls).toEqual([["g"]]);
  expect(names()).toEqual(["Alpha one", "Beta", "Big alpha"]);
  expect(field().value).toBe("");
  fireEvent.click(screen.getByRole("button", { name: "Remove Beta" }));
  expect(onChange.mock.calls).toEqual([["g"], ["b"]]);
  // The focus does not go away with the cross.
  expect(document.activeElement).toBe(field());
});

test("on a phone the sheet opens without a single choice, to add the first one", () => {
  onPhone();
  const onAdd = vi.fn();
  render(<Field options={[]} several={[]} onAdd={onAdd} />);
  fireEvent.click(screen.getByRole("combobox", { name: "Letter" }));
  const sheet = screen.getByRole("dialog", { name: "Letter" });
  type(within(sheet).getByRole("combobox"), "Alpha");
  fireEvent.click(within(sheet).getByRole("option", { name: "Add “Alpha”" }));
  expect(onAdd.mock.calls).toEqual([["Alpha"]]);
});

// The categories over a list (#1334, docs/web/catalogue.md#filters-by-fields).
test("several choices stand as text, and as their number when they do not fit", () => {
  const onChange = vi.fn();
  const props = {
    empty: "All letters",
    summary: "2 letters",
    onChange,
  };
  const { unmount } = render(
    <Field {...props} several={OPTIONS.slice(0, 2)} />,
  );
  expect(field().value).toBe("Alpha one, Beta");
  expect(screen.queryByRole("button", { name: /Remove/ })).toBeNull();
  fireEvent.click(field());
  expect(rows().map((row) => row.getAttribute("aria-selected"))).toEqual([
    "false",
    "true",
    "true",
    "false",
  ]);
  fireEvent.click(rows()[0] as HTMLElement);
  expect(onChange.mock.calls).toEqual([[""]]);
  expect(list()).not.toBeNull();
  unmount();

  const wide = vi
    .spyOn(HTMLElement.prototype, "scrollWidth", "get")
    .mockReturnValue(400);
  const second = render(<Field {...props} several={OPTIONS.slice(0, 2)} />);
  expect(field().value).toBe("2 letters");
  second.unmount();
  // One name is cut and not counted.
  const third = render(<Field {...props} several={OPTIONS.slice(0, 1)} />);
  expect(field().value).toBe("Alpha one");
  third.unmount();
  wide.mockRestore();

  render(<Field {...props} several={[]} />);
  expect(field().value).toBe("All letters");
  fireEvent.click(field());
  expect(rows()[0]?.getAttribute("aria-selected")).toBe("true");
});
