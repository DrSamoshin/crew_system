import { cleanup } from "@testing-library/react";
import { afterEach, vi } from "vitest";

// Without Vitest globals, Testing Library does not unmount on its own.
afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});
