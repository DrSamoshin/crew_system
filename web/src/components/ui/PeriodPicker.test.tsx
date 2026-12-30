import { fireEvent, render, screen, within } from "@testing-library/react";
import { useState } from "react";
import { afterEach, expect, test } from "vitest";

import { LanguageScope, STORAGE_KEY } from "../../lib/language";
import { MonthSwitcher } from "../../pages/DesignCalendar";
import { MonthPicker, currentMonth, shiftMonth } from "./PeriodPicker";

// Choosing a month (#1087). See docs/web/design.md#choosing-a-period.

afterEach(() => window.localStorage.removeItem(STORAGE_KEY));

function Page({ start = "2026-11", current = "2026-12" }) {
  const [month, setMonth] = useState(start);
  return (
    <div>
      <button type="button" onClick={() => setMonth(shiftMonth(month, -1))}>
        Previous month
      </button>
      <MonthPicker
        month={month}
        label={`Month ${month}`}
        current={current}
        onChoose={setMonth}
      />
      <p data-testid="page">{month}</p>
      <p>Outside</p>
    </div>
  );
}

const opener = () => screen.getByRole("button", { name: /^Month / });
const shown = () => screen.getByTestId("page").textContent;

test("months move across years", () => {
  expect(shiftMonth("2026-12", 1)).toBe("2027-01");
  expect(shiftMonth("2026-01", -1)).toBe("2025-12");
  expect(shiftMonth("2026-05", -12)).toBe("2025-05");
  expect(currentMonth(new Date(2026, 0, 31))).toBe("2026-01");
});

test("the month opens the twelve months of its year; a month pressed opens it and closes", () => {
  render(<Page />);
  expect(opener().getAttribute("aria-haspopup")).toBe("dialog");
  expect(opener().getAttribute("aria-expanded")).toBe("false");
  fireEvent.click(opener());
  const dialog = screen.getByRole("dialog", { name: "Choose a month" });
  expect(opener().getAttribute("aria-expanded")).toBe("true");
  within(dialog).getByText("2026");
  expect(
    within(dialog).getAllByRole("button", { name: / 2026$/ }),
  ).toHaveLength(12);
  // The month shown is filled and has the focus; the current one is in the accent colour.
  const november = within(dialog).getByRole("button", {
    name: "November 2026",
  });
  expect(november.getAttribute("aria-pressed")).toBe("true");
  expect(november.className).toContain("bg-accent-subtle");
  expect(document.activeElement).toBe(november);
  const december = within(dialog).getByRole("button", {
    name: "December 2026",
  });
  expect(december.getAttribute("aria-current")).toBe("date");
  expect(december.className).toContain("text-accent-default");
  within(dialog).getByText("Nov");

  // The arrows turn the years and change nothing on the page; no month is closed.
  fireEvent.click(
    within(dialog).getByRole("button", { name: "Previous year" }),
  );
  fireEvent.click(
    within(dialog).getByRole("button", { name: "Previous year" }),
  );
  within(dialog).getByText("2024");
  expect(shown()).toBe("2026-11");
  fireEvent.click(within(dialog).getByRole("button", { name: "Next year" }));
  const march = within(dialog).getByRole("button", { name: "March 2025" });
  expect((march as HTMLButtonElement).disabled).toBe(false);
  fireEvent.click(march);
  expect(shown()).toBe("2025-03");
  expect(screen.queryByRole("dialog")).toBeNull();
  expect(document.activeElement).toBe(opener());

  // This month goes to the current one.
  fireEvent.click(opener());
  fireEvent.click(screen.getByRole("button", { name: "This month" }));
  expect(shown()).toBe("2026-12");
  expect(screen.queryByRole("dialog")).toBeNull();

  // The arrows beside it work as before.
  fireEvent.click(screen.getByRole("button", { name: "Previous month" }));
  expect(shown()).toBe("2026-11");
});

test("Escape, a press outside and ✕ close it with nothing changed, the focus back on the button", () => {
  render(<Page />);
  fireEvent.click(opener());
  fireEvent.click(screen.getByRole("button", { name: "Next year" }));
  fireEvent.keyDown(document, { key: "Escape" });
  expect(screen.queryByRole("dialog")).toBeNull();
  expect(document.activeElement).toBe(opener());
  expect(shown()).toBe("2026-11");

  fireEvent.click(opener());
  fireEvent.mouseDown(screen.getByText("Outside"));
  expect(screen.queryByRole("dialog")).toBeNull();
  expect(document.activeElement).toBe(opener());

  fireEvent.click(opener());
  fireEvent.click(screen.getByRole("button", { name: "Close" }));
  expect(screen.queryByRole("dialog")).toBeNull();
  expect(document.activeElement).toBe(opener());
  expect(shown()).toBe("2026-11");

  // A press on the button itself closes it as well.
  fireEvent.click(opener());
  fireEvent.mouseDown(opener());
  expect(screen.getByRole("dialog")).toBeTruthy();
  fireEvent.click(opener());
  expect(screen.queryByRole("dialog")).toBeNull();
});

test("arrow keys move between months across years, Page Up and Down turn the year, Enter chooses", () => {
  render(<Page start="2026-02" />);
  fireEvent.click(opener());
  const dialog = screen.getByRole("dialog");
  const key = (k: string) =>
    fireEvent.keyDown(document.activeElement as Element, { key: k });
  key("ArrowUp");
  expect(document.activeElement?.getAttribute("aria-label")).toBe(
    "November 2025",
  );
  within(dialog).getByText("2025");
  key("ArrowRight");
  key("ArrowRight");
  expect(document.activeElement?.getAttribute("aria-label")).toBe(
    "January 2026",
  );
  key("PageDown");
  expect(document.activeElement?.getAttribute("aria-label")).toBe(
    "January 2027",
  );
  key("ArrowDown");
  key("ArrowLeft");
  key("PageUp");
  expect(document.activeElement?.getAttribute("aria-label")).toBe("March 2026");
  // Only the month with the focus is in the tab order.
  expect(
    within(dialog)
      .getAllByRole("button")
      .filter((b) => b.getAttribute("aria-label")?.endsWith("2026"))
      .filter((b) => b.tabIndex === 0),
  ).toHaveLength(1);
  // A button chooses on Enter as a native button; the press is the same.
  fireEvent.click(document.activeElement as Element);
  expect(shown()).toBe("2026-03");
});

test("in Russian it speaks Russian", () => {
  window.localStorage.setItem(STORAGE_KEY, "ru");
  render(
    <LanguageScope on>
      <Page />
    </LanguageScope>,
  );
  fireEvent.click(opener());
  const dialog = screen.getByRole("dialog", { name: "Выберите месяц" });
  within(dialog).getByRole("button", { name: "Этот месяц" });
  within(dialog).getByRole("button", { name: "Предыдущий год" });
  within(dialog).getByRole("button", { name: "Следующий год" });
  within(dialog).getByRole("button", { name: "Закрыть" });
  within(dialog).getByRole("button", { name: /^Ноябрь 2026/ });
});

test("the switcher of the month pages: the month between its arrows opens the calendar, the arrows work as before", () => {
  function Switcher() {
    const [month, setMonth] = useState("2026-11");
    return (
      <>
        <MonthSwitcher month={month} setMonth={setMonth} />
        <p data-testid="page">{month}</p>
      </>
    );
  }
  render(<Switcher />);
  fireEvent.click(screen.getByRole("button", { name: "Next month" }));
  expect(shown()).toBe("2026-12");
  fireEvent.click(screen.getByRole("button", { name: "Previous month" }));
  fireEvent.click(screen.getByRole("button", { name: "Previous month" }));
  expect(shown()).toBe("2026-10");
  fireEvent.click(screen.getByRole("button", { name: "October 2026" }));
  const dialog = screen.getByRole("dialog", { name: "Choose a month" });
  fireEvent.click(within(dialog).getByRole("button", { name: "June 2026" }));
  expect(shown()).toBe("2026-06");
  expect(screen.queryByRole("dialog")).toBeNull();
});
