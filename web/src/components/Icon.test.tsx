import { render, screen } from "@testing-library/react";
import { Search } from "lucide-react";
import { expect, test } from "vitest";

import { Icon } from "./Icon";

test("an icon in text draws at 16 px with stroke 1.75 in the text's colour", () => {
  const { container } = render(<Icon icon={Search} />);
  const svg = container.querySelector("svg");
  expect(svg?.getAttribute("width")).toBe("16");
  expect(svg?.getAttribute("height")).toBe("16");
  expect(svg?.getAttribute("stroke-width")).toBe("1.75");
  expect(svg?.getAttribute("stroke")).toBe("currentColor");
  expect(svg?.getAttribute("aria-hidden")).toBe("true");
});

test("an icon in the top bar or a menu draws at 20 px", () => {
  const { container } = render(<Icon icon={Search} place="bar" />);
  expect(container.querySelector("svg")?.getAttribute("width")).toBe("20");
});

test("an icon standing alone is named", () => {
  render(<Icon icon={Search} label="Search" />);
  expect(screen.getByRole("img", { name: "Search" })).toBeTruthy();
});
