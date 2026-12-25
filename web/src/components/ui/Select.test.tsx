import { fireEvent, render, screen } from "@testing-library/react";
import { expect, test, vi } from "vitest";

import { Select } from "./Select";

// docs/web/design.md#components: Select, as Input.

test("a select draws its own chevron, never the browser's arrow, and cuts a long name before it", () => {
  const { container } = render(
    <Select label="Point" value="p1" onChange={() => undefined}>
      <option value="p1">A point with a very long name indeed</option>
    </Select>,
  );
  const select = screen.getByLabelText("Point");
  expect(select.className).toContain("appearance-none");
  expect(select.className).toContain("truncate");
  // Room for the chevron, which stands 12 px from the right edge in text/muted.
  expect(select.className).toContain("pr-9");
  const chevron = container.querySelector("svg")?.parentElement;
  expect(chevron?.className).toContain("right-3");
  expect(chevron?.className).toContain("text-text-muted");
});

test("a select shows its placeholder muted while it is chosen, and chooses", () => {
  const onChange = vi.fn();
  const { rerender } = render(
    <Select
      label="Role"
      placeholder="Choose a role"
      value=""
      onChange={onChange}
    >
      <option value="r1">Barista</option>
    </Select>,
  );
  const select = screen.getByLabelText("Role") as HTMLSelectElement;
  expect([...select.options].map((o) => o.textContent)).toEqual([
    "Choose a role",
    "Barista",
  ]);
  expect(select.className).toContain("text-text-muted");
  fireEvent.change(select, { target: { value: "r1" } });
  expect(onChange).toHaveBeenCalled();
  rerender(
    <Select
      label="Role"
      placeholder="Choose a role"
      value="r1"
      onChange={onChange}
    >
      <option value="r1">Barista</option>
    </Select>,
  );
  expect(select.className).toContain("text-text-primary");
});

test("a select in error turns red and says why; a locked one shows a lock and why", () => {
  render(
    <>
      <Select
        label="Point"
        error="Choose a point"
        value=""
        onChange={() => undefined}
      >
        <option value="p1">Centre</option>
      </Select>
      <Select
        label="Role"
        locked
        hint="Their only role"
        value="r1"
        onChange={() => undefined}
      >
        <option value="r1">Barista</option>
      </Select>
    </>,
  );
  const point = screen.getByLabelText("Point");
  expect(point.getAttribute("aria-invalid")).toBe("true");
  expect(point.className).toContain("border-status-danger-outline");
  screen.getByText("Choose a point");
  const role = screen.getByLabelText("Role") as HTMLSelectElement;
  expect(role.disabled).toBe(true);
  expect(role.className).toContain("bg-bg-subtle");
  screen.getByText("Their only role");
  screen.getByRole("img", { name: "Locked" });
});

test("a select by default reads in the text colour with the control border, and rings on focus", () => {
  render(
    <Select label="Point" value="p1" onChange={() => undefined}>
      <option value="p1">Centre</option>
    </Select>,
  );
  const select = screen.getByLabelText("Point");
  expect(select.className).toContain("text-text-primary");
  expect(select.className).toContain("border-border-control");
  expect(select.className).toContain("focus:border-accent-default");
  expect(select.className).toContain("focus:ring-accent-border");
  expect(select.getAttribute("aria-invalid")).toBeNull();
});
