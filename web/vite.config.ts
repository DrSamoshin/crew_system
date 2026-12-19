import tailwindcss from "@tailwindcss/vite";
import react from "@vitejs/plugin-react";
import { defineConfig } from "vitest/config";

// The build goes to dist/, which the Dockerfile embeds in the Go binary.
// In development, /v1 is proxied to the backend on its default address.
// Tests (`npm test`) run once in jsdom; src/test/setup.ts runs before each test file.
export default defineConfig({
  plugins: [react(), tailwindcss()],
  server: {
    proxy: {
      "/v1": "http://localhost:8080",
    },
  },
  test: {
    environment: "jsdom",
    setupFiles: ["./src/test/setup.ts"],
    // design-tokens.test.ts reads index.css as text; Vitest empties every other stylesheet.
    css: { include: [/src\/index\.css/] },
  },
});
