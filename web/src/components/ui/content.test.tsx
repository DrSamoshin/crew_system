import { fireEvent, render, screen } from "@testing-library/react";
import { expect, test, vi } from "vitest";

import { Banner } from "./Banner";
import { Card } from "./Card";
import { EmptyState } from "./EmptyState";
import { ErrorPanel, SkeletonRows } from "./States";
import { RowTitle, Table, TableCell, TableRow } from "./Table";

test("a row that opens its card has a chevron and opens on click and Enter", () => {
  const onOpen = vi.fn();
  render(
    <Table
      columns={[{ label: "Name" }, { label: "Status", align: "right" }]}
      opensRows
    >
      <TableRow onOpen={onOpen}>
        <TableCell>
          <RowTitle title="A point" secondary="An address" />
        </TableCell>
        <TableCell align="right">Open</TableCell>
      </TableRow>
    </Table>,
  );
  expect(screen.getAllByRole("columnheader")).toHaveLength(3);
  const row = screen.getByText("A point").closest("tr") as HTMLElement;
  expect(row.querySelector("svg")).not.toBeNull();
  fireEvent.click(row);
  fireEvent.keyDown(row, { key: "Enter" });
  expect(onOpen).toHaveBeenCalledTimes(2);
});

test("a row that opens nothing has no chevron", () => {
  render(
    <Table columns={[{ label: "Name" }]}>
      <TableRow>
        <TableCell>A point</TableCell>
      </TableRow>
    </Table>,
  );
  const row = screen.getByText("A point").closest("tr") as HTMLElement;
  expect(row.querySelector("svg")).toBeNull();
  expect(row.tabIndex).toBe(-1);
});

test("an error banner is an alert, the others are statuses", () => {
  render(
    <>
      <Banner tone="error" title="Cannot close">
        Two shifts are in the way
      </Banner>
      <Banner tone="success">Saved</Banner>
    </>,
  );
  expect(screen.getByRole("alert").className).toContain(
    "bg-status-danger-surface",
  );
  expect(screen.getByRole("status").className).toContain(
    "bg-status-positive-surface",
  );
});

test("a card has its title", () => {
  render(<Card title="Details">Body</Card>);
  expect(screen.getByRole("heading", { name: "Details" })).toBeTruthy();
});

test("an empty state has a title, one line of help and the action that fills it", () => {
  render(
    <EmptyState
      title="Nothing here yet"
      help="What to do first"
      action={<button>Add</button>}
    />,
  );
  expect(screen.getByText("Nothing here yet")).toBeTruthy();
  expect(screen.getByText("What to do first")).toBeTruthy();
  expect(screen.getByRole("button", { name: "Add" })).toBeTruthy();
});

test("loading is skeleton rows, not a spinner", () => {
  render(<SkeletonRows rows={3} />);
  expect(
    screen.getByRole("status", { name: "Loading" }).getAttribute("aria-busy"),
  ).toBe("true");
  expect(screen.getAllByTestId("skeleton-row")).toHaveLength(3);
});

test("an error is a red panel with what failed and Try again", () => {
  const onRetry = vi.fn();
  render(<ErrorPanel title="Points could not be loaded" onRetry={onRetry} />);
  expect(screen.getByRole("alert").className).toContain(
    "bg-status-danger-surface",
  );
  expect(screen.getByText("Points could not be loaded")).toBeTruthy();
  fireEvent.click(screen.getByRole("button", { name: "Try again" }));
  expect(onRetry).toHaveBeenCalled();
});
