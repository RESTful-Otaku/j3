import { defineConfig, devices } from '@playwright/test';

export default defineConfig({
  testDir: './e2e',
  timeout: 45_000,
  expect: { timeout: 10_000 },
  // The suite mutates one shared seeded SQLite database (fights, invites,
  // sessions), so parallel workers race each other. Run serially until the
  // fixtures are isolated per worker.
  fullyParallel: false,
  workers: 1,
  reporter: [['list']],
  use: {
    baseURL: 'http://127.0.0.1:5180',
    // Animations (FLIP reorders, transitions) must not race element geometry.
    reducedMotion: 'reduce',
    trace: 'retain-on-failure',
    screenshot: 'only-on-failure',
  },
  projects: [{ name: 'chromium', use: { ...devices['Desktop Chrome'] } }],
  webServer: [
    {
      command: 'cd .. && rm -f /tmp/j3-e2e.db* && go run ./cmd/j3d reset -okami -db /tmp/j3-e2e.db >/dev/null && go run ./cmd/j3d -addr 127.0.0.1:8791 -db /tmp/j3-e2e.db -seed',
      env: { J3_DEMO: '1' },
      url: 'http://127.0.0.1:8791/healthz',
      reuseExistingServer: true,
      timeout: 120_000,
    },
    {
      command: 'bun run dev -- --port 5180',
      url: 'http://127.0.0.1:5180/',
      env: { VITE_API_TARGET: 'http://127.0.0.1:8791', J3_DEMO: '1' },
      reuseExistingServer: true,
      timeout: 120_000,
    },
  ],
});
