import { defineConfig } from "@playwright/test";

const baseURL = "http://127.0.0.1:3100";
const apiOrigin = "http://127.0.0.1:18180";

export default defineConfig({
  testDir: "./tests",
  testMatch: "**/*.spec.ts",
  globalSetup: "./tests/start-stack.ts",
  timeout: 120_000,
  expect: { timeout: 10_000 },
  use: {
    baseURL,
    browserName: "chromium",
    channel: process.env.PLAYWRIGHT_CHROMIUM_CHANNEL,
  },
  webServer: {
    command: "npm run dev -- --hostname 127.0.0.1 --port 3100",
    url: baseURL,
    env: { NEXT_TELEMETRY_DISABLED: "1", API_PROXY_TARGET: apiOrigin },
  },
});
