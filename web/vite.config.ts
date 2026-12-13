import tailwindcss from "@tailwindcss/vite";
import react from "@vitejs/plugin-react";
import { defineConfig } from "vite";

// The build goes to dist/, which the Dockerfile embeds in the Go binary.
// In development, /v1 is proxied to the backend on its default address.
export default defineConfig({
  plugins: [react(), tailwindcss()],
  server: {
    proxy: {
      "/v1": "http://localhost:8080",
    },
  },
});
