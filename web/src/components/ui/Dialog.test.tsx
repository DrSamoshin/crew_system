import { fireEvent, render, screen } from "@testing-library/react";
import { expect, test, vi } from "vitest";

import { Button } from "./Button";
import { Drawer, Modal, Sheet } from "./Dialog";

function footer() {
  return (
    <>
      <Button>Cancel</Button>
      <Button variant="primary">Save</Button>
    </>
  );
}

test("a modal is named by its title and puts the secondary action before the primary", () => {
  render(
    <Modal
      title="Give a role"
      context="An employee"
      onClose={() => {}}
      footer={footer()}
    >
      Form
    </Modal>,
  );
  const dialog = screen.getByRole("dialog", { name: "Give a role" });
  expect(dialog.getAttribute("aria-modal")).toBe("true");
  const buttons = Array.from(dialog.querySelectorAll("footer button")).map(
    (b) => b.textContent,
  );
  expect(buttons).toEqual(["Cancel", "Save"]);
  expect(dialog.querySelector("footer")?.className).toContain("md:justify-end");
});

test("Escape and the close button close a dialog", () => {
  const onClose = vi.fn();
  render(<Drawer title="Point" onClose={onClose} />);
  fireEvent.keyDown(document, { key: "Escape" });
  fireEvent.click(
    screen.getAllByRole("button", { name: "Close" })[0] as HTMLElement,
  );
  expect(onClose).toHaveBeenCalledTimes(2);
});

test("a dialog takes the focus when it opens", () => {
  render(<Modal title="Edit" onClose={() => {}} />);
  expect(document.activeElement).toBe(screen.getByRole("dialog"));
});

test("a form is a full-screen page on a phone, a drawer from the right on a computer", () => {
  render(<Drawer title="Point" onClose={() => {}} />);
  const className = screen.getByRole("dialog").className;
  expect(className).toContain("inset-0");
  expect(className).toContain("md:right-0");
});

test("a sheet sits at the bottom with a grabber", () => {
  render(<Sheet title="Delete event?" onClose={() => {}} footer={footer()} />);
  const dialog = screen.getByRole("dialog");
  expect(dialog.className).toContain("bottom-0");
  expect(dialog.querySelector('[aria-hidden="true"] span')).not.toBeNull();
});
