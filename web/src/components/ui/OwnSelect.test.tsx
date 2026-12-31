import { fireEvent, render, screen, within } from "@testing-library/react";
import { type ComponentProps, useState } from "react";
import { expect, test, vi } from "vitest";

import { Modal } from "./Dialog";
import { OwnSelect, placeList } from "./OwnSelect";

// Select with its own list, without search (#1254). See docs/web/design.md#choosing-from-a-list.

const OPTIONS = [
  { value: "a", label: "Alpha" },
  { value: "b", label: "Beta", detail: "Second letter" },
  { value: "c", label: "Gamma" },
];

type Props = Partial<ComponentProps<typeof OwnSelect>>;

function Field({ value: start = "", onChange, ...props }: Props) {
  const [value, setValue] = useState(start);
  return (
    <OwnSelect
      label="Letter"
      options={OPTIONS}
      {...props}
      value={value}
      onChange={(next) => {
        setValue(next);
        onChange?.(next);
      }}
    />
  );
}

const field = () => screen.getByRole("combobox", { name: "Letter" });
const list = () => screen.queryByRole("listbox", { name: "Letter" });
const rows = () => screen.getAllByRole("option");
const activeRow = () =>
  document.getElementById(field().getAttribute("aria-activedescendant") ?? "");

test("a press opens the list with the choice ticked; a press on a row chooses it and closes", () => {
  const onChange = vi.fn();
  render(<Field value="b" onChange={onChange} />);
  expect(field().textContent).toBe("Beta");
  expect(list()).toBeNull();
  fireEvent.click(field());
  expect(list()).not.toBeNull();
  expect(rows().map((r) => r.getAttribute("aria-selected"))).toEqual([
    "false",
    "true",
    "false",
  ]);
  expect(rows().map((r) => r.querySelector("svg") !== null)).toEqual([
    false,
    true,
    false,
  ]);
  fireEvent.click(screen.getByText("Gamma"));
  expect(onChange.mock.calls).toEqual([["c"]]);
  expect(list()).toBeNull();
  expect(field().textContent).toBe("Gamma");
});

test("the empty choice stands first, and a choice may have a second line, muted", () => {
  const onChange = vi.fn();
  render(<Field value="a" empty="All letters" onChange={onChange} />);
  fireEvent.click(field());
  expect(rows()).toHaveLength(4);
  expect(rows()[0]?.textContent).toBe("All letters");
  expect(screen.getByText("Second letter").className).toContain(
    "text-text-muted",
  );
  fireEvent.click(screen.getByText("All letters"));
  expect(onChange.mock.calls).toEqual([[""]]);
  // It is a choice, not a placeholder: read in the text colour, and ticked.
  expect(field().textContent).toBe("All letters");
  expect(field().className).toContain("text-text-primary");
  fireEvent.click(field());
  expect(rows()[0]?.getAttribute("aria-selected")).toBe("true");
});

test("arrow down opens it, arrows move within the list, Enter chooses", () => {
  const onChange = vi.fn();
  render(<Field value="b" onChange={onChange} />);
  fireEvent.keyDown(field(), { key: "ArrowDown" });
  // It opens on the current choice.
  expect(activeRow()?.textContent).toContain("Beta");
  fireEvent.keyDown(field(), { key: "ArrowDown" });
  fireEvent.keyDown(field(), { key: "ArrowDown" });
  expect(activeRow()?.textContent).toBe("Gamma");
  for (let i = 0; i < 4; i++) {
    fireEvent.keyDown(field(), { key: "ArrowUp" });
  }
  expect(activeRow()?.textContent).toBe("Alpha");
  expect(onChange).not.toHaveBeenCalled();
  // Prevented, so that the browser does not press the field and open the list again.
  expect(fireEvent.keyDown(field(), { key: "Enter" })).toBe(false);
  expect(onChange.mock.calls).toEqual([["a"]]);
  expect(list()).toBeNull();
});

test("Escape closes the list with nothing changed and leaves the dialog open", () => {
  const onChange = vi.fn();
  const onClose = vi.fn();
  render(
    <Modal title="Form" onClose={onClose}>
      <Field value="a" onChange={onChange} />
    </Modal>,
  );
  fireEvent.click(field());
  // The list is a part of the dialog for a screen reader.
  within(screen.getByRole("dialog")).getByRole("listbox");
  fireEvent.keyDown(field(), { key: "ArrowDown" });
  fireEvent.keyDown(field(), { key: "Escape" });
  expect(list()).toBeNull();
  expect(onChange).not.toHaveBeenCalled();
  expect(onClose).not.toHaveBeenCalled();
  fireEvent.keyDown(field(), { key: "Escape" });
  expect(onClose).toHaveBeenCalledOnce();
});

test("a press outside, leaving the field and a second press close it with nothing changed", () => {
  const onChange = vi.fn();
  render(<Field value="a" onChange={onChange} />);
  fireEvent.click(field());
  fireEvent.pointerDown(rows()[1] as HTMLElement);
  expect(list()).not.toBeNull();
  fireEvent.pointerDown(document.body);
  expect(list()).toBeNull();
  fireEvent.click(field());
  fireEvent.blur(field());
  expect(list()).toBeNull();
  fireEvent.click(field());
  fireEvent.click(field());
  expect(list()).toBeNull();
  expect(onChange).not.toHaveBeenCalled();
});

test("a screen reader is told the name, that it opens a list, and the choice", () => {
  const { rerender } = render(<Field value="a" />);
  expect(field().getAttribute("aria-haspopup")).toBe("listbox");
  expect(field().getAttribute("aria-expanded")).toBe("false");
  expect(field().textContent).toBe("Alpha");
  fireEvent.click(field());
  expect(field().getAttribute("aria-expanded")).toBe("true");
  expect(field().getAttribute("aria-controls")).toBe(list()?.id);
  // Without a label shown, the name is given.
  rerender(<Field label={undefined} aria-label="Letter" />);
  field();
});

test("the field has the states of Input, and its chevron 12 px from the right edge", () => {
  const { container, rerender } = render(
    <Field placeholder="Choose a letter" />,
  );
  expect(field().textContent).toBe("Choose a letter");
  expect(field().className).toContain("text-text-muted");
  expect(field().className).toContain("border-border-control");
  expect(field().className).toContain("focus:border-accent-default");
  expect(field().className).toContain("focus:ring-accent-border");
  // A long name is cut before the chevron.
  expect(field().className).toContain("truncate");
  expect(field().className).toContain("pr-9");
  const chevron = container.querySelector("svg")?.parentElement;
  expect(chevron?.className).toContain("right-3");
  expect(chevron?.className).toContain("text-text-muted");
  // The placeholder is not a choice.
  fireEvent.click(field());
  expect(rows()).toHaveLength(3);
  fireEvent.click(field());

  rerender(<Field error="Choose one" />);
  expect(field().getAttribute("aria-invalid")).toBe("true");
  expect(field().className).toContain("border-status-danger-outline");
  expect(field().getAttribute("aria-describedby")).toBe(
    screen.getByText("Choose one").id,
  );
});

test("a locked field shows a lock and why, and neither it nor a disabled one opens", () => {
  const { rerender } = render(<Field value="a" locked hint="The only one" />);
  screen.getByRole("img", { name: "Locked" });
  screen.getByText("The only one");
  expect(field().getAttribute("aria-readonly")).toBe("true");
  expect(field().className).toContain("bg-bg-subtle");
  fireEvent.click(field());
  fireEvent.keyDown(field(), { key: "ArrowDown" });
  expect(list()).toBeNull();
  rerender(<Field value="a" disabled />);
  expect((field() as HTMLButtonElement).disabled).toBe(true);
  fireEvent.click(field());
  expect(list()).toBeNull();
});

test("a list closed by disabling the field does not come back when it is enabled", () => {
  const { rerender } = render(<Field value="a" />);
  fireEvent.click(field());
  rerender(<Field value="a" disabled />);
  expect(list()).toBeNull();
  rerender(<Field value="a" />);
  expect(list()).toBeNull();
});

test("the list is under the field, up to eight rows, and above it when there is no room below", () => {
  const eight = 8 * 36 + 7 * 2 + 10;
  // Three rows take what they need; twenty take eight.
  expect(placeList({ top: 100, bottom: 140 }, 900, 3, 36)).toEqual({
    top: 144,
    height: 3 * 36 + 2 * 2 + 10,
  });
  expect(placeList({ top: 100, bottom: 140 }, 900, 20, 36)).toEqual({
    top: 144,
    height: eight,
  });
  expect(placeList({ top: 800, bottom: 840 }, 900, 20, 36)).toEqual({
    top: 796 - eight,
    height: eight,
  });
  // No room for all of it on either side: the larger side, scrolling inside.
  expect(placeList({ top: 100, bottom: 140 }, 300, 20, 36)).toEqual({
    top: 144,
    height: 148,
  });
});

test("the list is as wide as the field, and opens scrolled to the choice", () => {
  const options = Array.from({ length: 20 }, (_, i) => ({
    value: `${i}`,
    label: `Row ${i}`,
  }));
  vi.spyOn(HTMLElement.prototype, "getBoundingClientRect").mockReturnValue(
    new DOMRect(30, 100, 250, 40),
  );
  vi.spyOn(Element.prototype, "clientHeight", "get").mockReturnValue(310);
  render(<Field value="15" options={options} />);
  fireEvent.click(field());
  expect(list()?.style.left).toBe("30px");
  expect(list()?.style.width).toBe("250px");
  expect(list()?.style.top).toBe("144px");
  // The bottom of row 15 is at the bottom of the list.
  expect(list()?.scrollTop).toBe(15 * 38 + 36 + 8 - 310);
});

test("the list stands above a field at the bottom of the window", () => {
  vi.spyOn(HTMLElement.prototype, "getBoundingClientRect").mockReturnValue(
    new DOMRect(30, window.innerHeight - 50, 250, 40),
  );
  render(<Field value="a" options={[{ value: "a", label: "Alpha" }]} />);
  fireEvent.click(field());
  // One row of 36 px with its padding and border, 4 px over the field.
  expect(list()?.style.height).toBe("46px");
  expect(list()?.style.top).toBe(`${window.innerHeight - 50 - 4 - 46}px`);
});

test("the list goes to the top layer of the page once, where the browser has one", () => {
  // jsdom has no popover: a stand-in that, as the browser does, refuses to show one twice.
  let shown = 0;
  const showPopover = vi.fn(() => {
    if (shown > 0) {
      throw new Error("shown already");
    }
    shown += 1;
  });
  const matches = Element.prototype.matches;
  vi.spyOn(Element.prototype, "matches").mockImplementation(function (
    this: Element,
    selector: string,
  ) {
    return selector === ":popover-open"
      ? shown > 0
      : matches.call(this, selector);
  });
  Object.defineProperty(HTMLElement.prototype, "showPopover", {
    configurable: true,
    value: showPopover,
  });
  try {
    const { rerender } = render(<Field value="a" />);
    fireEvent.click(field());
    expect(showPopover).toHaveBeenCalledOnce();
    // The rows change while it is open.
    rerender(<Field value="a" options={OPTIONS.slice(0, 2)} />);
    expect(document.querySelectorAll('[role="option"]')).toHaveLength(2);
    expect(showPopover).toHaveBeenCalledOnce();
  } finally {
    Reflect.deleteProperty(HTMLElement.prototype, "showPopover");
  }
});
