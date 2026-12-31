import { fireEvent, render, screen } from "@testing-library/react";
import { createMemoryRouter, RouterProvider } from "react-router";
import { expect, test, vi } from "vitest";

import { Badge } from "./Badge";
import { Button } from "./Button";
import { Input } from "./Input";
import { NavItem } from "./NavItem";
import { Segmented } from "./Segmented";
import { Toggle } from "./Toggle";

test("a button draws each variant from the tokens and disables", () => {
  render(
    <>
      <Button variant="primary">Save</Button>
      <Button>Cancel</Button>
      <Button variant="danger">Delete</Button>
      <Button variant="danger-outline">Try again</Button>
      <Button variant="primary" disabled>
        Saving
      </Button>
    </>,
  );
  expect(screen.getByRole("button", { name: "Save" }).className).toContain(
    "bg-accent-default",
  );
  expect(screen.getByRole("button", { name: "Cancel" }).className).toContain(
    "border-border-control",
  );
  expect(screen.getByRole("button", { name: "Delete" }).className).toContain(
    "bg-status-danger-strong",
  );
  expect(screen.getByRole("button", { name: "Try again" }).className).toContain(
    "border-status-danger-outline",
  );
  const disabled = screen.getByRole("button", {
    name: "Saving",
  }) as HTMLButtonElement;
  expect(disabled.disabled).toBe(true);
  expect(disabled.className).toContain("disabled:bg-accent-disabled");
  expect(
    screen.getByRole("button", { name: "Save" }).getAttribute("type"),
  ).toBe("button");
});

test("an input with an error is invalid and says what is wrong", () => {
  render(<Input label="Name" error="Enter a name" />);
  const input = screen.getByLabelText("Name");
  expect(input.getAttribute("aria-invalid")).toBe("true");
  expect(input.className).toContain("border-status-danger-outline");
  expect(screen.getByText("Enter a name").id).toBe(
    input.getAttribute("aria-describedby"),
  );
});

test("a locked input shows a lock and the hint why, and cannot be changed", () => {
  render(
    <Input
      label="Kind"
      locked
      hint="Fixed after creation"
      defaultValue="Salary"
    />,
  );
  const input = screen.getByLabelText("Kind") as HTMLInputElement;
  expect(input.readOnly).toBe(true);
  expect(screen.getByRole("img", { name: "Locked" })).toBeTruthy();
  expect(screen.getByText("Fixed after creation")).toBeTruthy();
});

test("an input's placeholder is muted", () => {
  render(<Input label="Address" placeholder="Street and number" />);
  expect(screen.getByPlaceholderText("Street and number").className).toContain(
    "placeholder:text-text-muted",
  );
});

test("a badge takes the colours of its tone", () => {
  render(<Badge tone="positive">Working</Badge>);
  expect(screen.getByText("Working").className).toContain(
    "bg-status-positive-bg",
  );
});

test("a toggle is a switch that reports its new state", () => {
  const onChange = vi.fn();
  render(
    <Toggle checked={false} onChange={onChange} label="Show only closed" />,
  );
  const toggle = screen.getByRole("switch", { name: "Show only closed" });
  expect(toggle.getAttribute("aria-checked")).toBe("false");
  fireEvent.click(toggle);
  expect(onChange).toHaveBeenCalledWith(true);
});

test("a segmented control chooses one value", () => {
  const onChange = vi.fn();
  render(
    <Segmented
      label="Access"
      value="view"
      onChange={onChange}
      options={[
        { value: "none", label: "None" },
        { value: "view", label: "View" },
        { value: "edit", label: "Edit" },
      ]}
    />,
  );
  expect(
    screen.getByRole("radio", { name: "View" }).getAttribute("aria-checked"),
  ).toBe("true");
  expect(
    screen.getByRole("radio", { name: "Edit" }).getAttribute("aria-checked"),
  ).toBe("false");
  fireEvent.click(screen.getByRole("radio", { name: "Edit" }));
  expect(onChange).toHaveBeenCalledWith("edit");
});

test("a segmented option shrinks down to its label and keeps room for it in semibold", () => {
  render(
    <Segmented
      label="Kind"
      value="all"
      onChange={() => {}}
      options={[
        { value: "all", label: "Все" },
        { value: "ingredients", label: "Ингредиенты" },
        { value: "products", label: "Продукты" },
      ]}
    />,
  );
  const track = screen.getByRole("radiogroup", { name: "Kind" });
  // The track never grows past its column; on a phone, when the labels do not fit, it scrolls.
  expect(track.className).toContain("max-w-full");
  expect(track.className).toContain("max-md:overflow-x-auto");
  for (const option of screen.getAllByRole("radio")) {
    // 80 px where there is room, down to the label (and never below it) in a narrow place.
    expect(option.className).toContain("w-20");
    expect(option.className).toContain("min-w-max");
    expect(option.className).not.toContain("min-w-20");
    expect(option.className).toContain("whitespace-nowrap");
    // The semibold copy of the label reserves its width, whether the option is selected or not.
    expect(option.className).toContain("after:font-semibold");
    expect(option.className).toContain("after:content-[attr(data-label)]");
    expect(option.getAttribute("data-label")).toBe(option.textContent);
  }
  // The reserved copy is not text: the accessible name and the text are the label once.
  expect(screen.getByRole("radio", { name: "Ингредиенты" }).textContent).toBe(
    "Ингредиенты",
  );
});

test("a nav item is active on its own address", () => {
  const router = createMemoryRouter(
    [
      {
        path: "*",
        element: (
          <nav>
            <NavItem to="/points" label="Points" />
            <NavItem to="/schedule" label="Schedule" />
          </nav>
        ),
      },
    ],
    { initialEntries: ["/points"] },
  );
  render(<RouterProvider router={router} />);
  expect(screen.getByRole("link", { name: "Points" }).className).toContain(
    "bg-accent-subtle",
  );
  expect(
    screen.getByRole("link", { name: "Schedule" }).className,
  ).not.toContain("bg-accent-subtle");
});
