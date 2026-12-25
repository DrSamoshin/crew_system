import { expect, test } from "vitest";

import css from "./index.css?raw";

// docs/web/design.md: the tokens every screen is built from.
function token(name: string): string | undefined {
  return new RegExp(`--${name}:\\s*([^;]+);`).exec(css)?.[1]?.trim();
}

const colours: Record<string, string> = {
  "bg-canvas": "#ffffff",
  "bg-subtle": "#f9fafb",
  "bg-muted": "#f3f4f6",
  "border-default": "#e5e7eb",
  "border-control": "#d1d5db",
  "text-primary": "#111827",
  "text-secondary": "#4b5563",
  "text-muted": "#9ca3af",
  "accent-default": "#2563eb",
  "accent-subtle": "#eff6ff",
  "accent-border": "#bfdbfe",
  "accent-text": "#1d4ed8",
  "accent-disabled": "#93c5fd",
  "accent-today": "#f5f9ff",
  "status-positive-bg": "#dcfce7",
  "status-positive-text": "#15803d",
  "status-positive-surface": "#f0fdf4",
  "status-positive-border": "#bbf7d0",
  "status-absence-bg": "#fef3c7",
  "status-absence-text": "#92400e",
  "status-warning-surface": "#fffbeb",
  "status-warning-border": "#fcd34d",
  "status-warning-strong": "#f59e0b",
  "status-missed-bg": "#fee2e2",
  "status-missed-text": "#b91c1c",
  "status-danger-surface": "#fef2f2",
  "status-danger-border": "#fecaca",
  "status-danger-strong": "#dc2626",
  "status-danger-outline": "#f87171",
  "status-event-bg": "#f5f3ff",
  "status-event-text": "#6d28d9",
  "status-event-strong": "#7c3aed",
  "status-closed-bg": "#f3f4f6",
  "overlay-scrim": "rgb(17 24 39 / 0.4)",
  "platform-brand": "#111827",
};

test("every colour of the table is a --color-<group>-<name> token", () => {
  for (const [name, value] of Object.entries(colours)) {
    expect(token(`color-${name}`), name).toBe(value);
  }
});

test("the type scale has a size and a weight for each step", () => {
  const scale: Record<string, [string, string]> = {
    display: ["30px", "700"],
    h1: ["22px", "600"],
    h2: ["18px", "600"],
    h3: ["16px", "600"],
    "body-strong": ["14px", "600"],
    body: ["14px", "400"],
    small: ["13px", "400"],
    caption: ["12px", "400"],
    micro: ["11px", "600"],
  };
  for (const [name, [size, weight]] of Object.entries(scale)) {
    expect(token(`text-${name}`), name).toBe(size);
    expect(token(`text-${name}--font-weight`), name).toBe(weight);
  }
});

test("the radii, layout sizes and the 768 px breakpoint are tokens", () => {
  expect(token("radius-control")).toBe("6px");
  expect(token("radius-small-card")).toBe("8px");
  expect(token("radius-card")).toBe("10px");
  expect(token("radius-large-card")).toBe("12px");
  expect(token("spacing-top-bar")).toBe("56px");
  expect(token("spacing-side-menu")).toBe("220px");
  expect(token("breakpoint-md")).toBe("768px");
});

test("Inter is served by the application from its npm package", () => {
  expect(css).toContain('@import "@fontsource-variable/inter";');
  expect(token("font-inter")).toMatch(/^"Inter Variable"/);
  expect(css).not.toMatch(/fonts\.googleapis|https?:\/\//);
});
