import path from "node:path";

import react from "@vitejs/plugin-react";
import { defineConfig } from "vitest/config";

export default defineConfig({
  plugins: [react()],
  resolve: {
    alias: {
      "@": path.resolve(import.meta.dirname, "./src"),
    },
  },
  test: {
    // Playwright owns e2e/*.spec.ts; vitest runs the src unit suite and the
    // tests for the build/lint scripts.
    include: ["src/**/*.test.{ts,tsx}", "scripts/**/*.test.mjs"],
    environment: "jsdom",
    // Same origin as VITE_API_URL: MSW sees requests after jsdom's own
    // XMLHttpRequest, which enforces CORS, so a cross-origin page would send
    // unmocked OPTIONS preflights before every write.
    environmentOptions: { jsdom: { url: "http://localhost:8080" } },
    setupFiles: ["./src/test/setup.ts"],
    // Multi-step dialog flows run 3–5s under a parallel coverage run, where
    // the 5s default flakes; a real hang still fails, just later.
    testTimeout: 15_000,
    // Tests run fully offline: MSW intercepts every request, and env.ts needs
    // a valid URL to pass its boot validation. Nothing listens on this port.
    env: {
      VITE_API_URL: "http://localhost:8080/api/v1",
      // Local-timezone rendering (formatDateTime, the audit date filters) must
      // assert literal wall-clock output, so the suite pins the product's home
      // timezone instead of inheriting the machine's.
      TZ: "Asia/Ho_Chi_Minh",
    },
  },
});
