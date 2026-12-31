import { act, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, expect, test, vi } from "vitest";

import { Table, TableCell, TableRow } from "../components/ui/Table";
import { onPhone } from "../test/block";

// The block of a list (docs/web/design.md#patterns). jsdom lays nothing out: each element says where it
// stands with data-box, "top bottom".
beforeEach(() => {
  vi.spyOn(Element.prototype, "getBoundingClientRect").mockImplementation(
    function (this: Element) {
      const [top = 0, bottom = 0] = (this.getAttribute("data-box") ?? "")
        .split(" ")
        .map(Number);
      return new DOMRect(0, top, 100, bottom - top);
    },
  );
  vi.stubGlobal("requestAnimationFrame", (run: () => void) => {
    run();
    return 0;
  });
});

afterEach(() => {
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

// The block starts at the top of the window and has no height: only what is under it counts.
function page() {
  return (
    <main style={{ paddingBottom: "24px" }}>
      <section data-box="0 500">
        <div>
          <Table scrolls columns={[{ label: "Name" }]} total={<td>In all</td>}>
            <TableRow>
              <TableCell>A cost</TableCell>
            </TableRow>
          </Table>
        </div>
        <aside data-box="-20 700">Beside the list</aside>
        <p data-box="16 56">A note under the list</p>
        <div data-box="800 900" style={{ position: "fixed" }}>
          A bar over the page
        </div>
      </section>
    </main>
  );
}

const block = () => screen.getByRole("table").parentElement as HTMLElement;

test("the block reaches the bottom of the window with the note under it in view", () => {
  vi.stubGlobal("innerHeight", 900);
  render(page());
  // Less the note with its gap, 56, and the padding of the page, 24.
  expect(block().style.maxHeight).toBe("820px");
});

test("it follows the window, and is never lower than 320 px", () => {
  vi.stubGlobal("innerHeight", 900);
  render(page());
  vi.stubGlobal("innerHeight", 300);
  act(() => {
    window.dispatchEvent(new Event("resize"));
  });
  expect(block().style.maxHeight).toBe("320px");
});

test("on a phone nothing scrolls inside the block", () => {
  onPhone();
  render(page());
  expect(block().style.maxHeight).toBe("");
});

test("the row of totals stays at the bottom of the block", () => {
  render(page());
  const row = screen.getByText("In all").closest("tr") as HTMLElement;
  expect(row.parentElement?.tagName).toBe("TFOOT");
  expect(row.className.split(" ")).toEqual(
    expect.arrayContaining(["*:sticky", "*:bottom-0"]),
  );
});
