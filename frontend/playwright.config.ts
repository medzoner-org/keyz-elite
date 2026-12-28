import { defineConfig } from "@playwright/test";

const port = 4183;
const baseURL = `http://127.0.0.1:${port}`;
const outDir = ".playwright-dist";

export default defineConfig({
  testDir: "./e2e",
  workers: 1,
  timeout: 15_000,
  use: {
    baseURL,
    browserName: "chromium",
    trace: "retain-on-failure",
  },
  webServer: {
    command: `npm run build -- --outDir ${outDir} && npm exec -- vite preview --outDir ${outDir} --host 127.0.0.1 --port ${port} --strictPort --bypass-lock`,
    url: baseURL,
    timeout: 25_000,
    reuseExistingServer: false,
    gracefulShutdown: { signal: "SIGTERM", timeout: 2_000 },
  },
});
