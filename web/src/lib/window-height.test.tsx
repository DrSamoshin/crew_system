import { act, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, expect, test, vi } from "vitest";

import { BlocksPage } from "../components/ui/BlocksPage";
import { Table, TableCell, TableRow } from "../components/ui/Table";
import { onPhone } from "../test/block";
import { sharedHeight } from "./window-height";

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

test("the blocks of a page share the height in equal parts", () => {
  expect(sharedHeight(1000, [900, 2000])).toBe(500);
});

test("what a short list leaves goes to the others", () => {
  expect(sharedHeight(1200, [2000, 200, 900])).toBe(500);
  // All of them fit: none is cut.
  expect(sharedHeight(1200, [500, 200])).toBeGreaterThanOrEqual(500);
});

test("a part is never lower than 320 px: the page scrolls then", () => {
  expect(sharedHeight(500, [900, 900])).toBe(320);
  expect(sharedHeight(-100, [900, 100])).toBe(320);
});

// Two blocks as high as the page says they are now, each with so many pixels of rows.
function blocksPage(first: number, second: number) {
  vi.spyOn(Element.prototype, "scrollHeight", "get").mockImplementation(
    function (this: Element) {
      return this.querySelector("caption, th")?.textContent === "First"
        ? first
        : second;
    },
  );
  return (
    <main style={{ paddingBottom: "24px" }}>
      <BlocksPage className="page">
        {["First", "Second"].map((label) => (
          <Table key={label} scrolls columns={[{ label }]}>
            <TableRow>
              <TableCell>A row</TableCell>
            </TableRow>
          </Table>
        ))}
      </BlocksPage>
    </main>
  );
}

const heights = () =>
  screen
    .getAllByRole("table")
    .map((table) => (table.parentElement as HTMLElement).style.maxHeight);

test("two long lists of a page take equal parts of the window, and follow it", () => {
  vi.stubGlobal("innerHeight", 924);
  render(blocksPage(2000, 3000));
  expect(heights()).toEqual(["450px", "450px"]);
  vi.stubGlobal("innerHeight", 400);
  act(() => {
    window.dispatchEvent(new Event("resize"));
  });
  expect(heights()).toEqual(["320px", "320px"]);
});

test("a short list leaves the rest of its part to the long one", () => {
  vi.stubGlobal("innerHeight", 924);
  render(blocksPage(100, 3000));
  expect(heights()[1]).toBe("800px");
});

test("on a phone the blocks of a page do not scroll", () => {
  onPhone();
  render(blocksPage(2000, 3000));
  expect(heights()).toEqual(["", ""]);
});
