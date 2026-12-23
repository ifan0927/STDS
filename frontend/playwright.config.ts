import { defineConfig, devices } from '@playwright/test';

// End-to-end tests (docs/adr/0017). `make e2e` builds the backend and the
// frontend once, starts the backend serving the built frontend, and runs
// these tests in the official Playwright Docker image, where the browser
// reaches the backend at E2E_BASE_URL.
const baseURL = process.env['E2E_BASE_URL'] ?? 'http://localhost:18080';
const inCI = Boolean(process.env['CI']);

// Screenshots are compared with, and written as, baselines only in the
// official Docker image (docs/adr/0017); scripts/e2e.sh marks its
// container. Anywhere else a run would compare against, or write, the
// wrong rendering.
if (!process.env['E2E_IN_CONTAINER']) {
  throw new Error(
    'The end-to-end tests run only in the Playwright Docker image: ' +
      'use `make e2e`, or `make e2e-update-snapshots` to write screenshot baselines.',
  );
}

export default defineConfig({
  testDir: './e2e',
  outputDir: './test-results/e2e',
  fullyParallel: true,
  forbidOnly: inCI,
  // CI retries a failed test once, only to record a trace of it
  // (trace: on-first-retry); failOnFlakyTests still fails the run when the
  // retry passes, so a retry never hides a failure.
  retries: inCI ? 1 : 0,
  failOnFlakyTests: true,
  reporter: [['list'], ['html', { open: 'never', outputFolder: './playwright-report' }]],
  // Screenshots are compared only, never written, unless
  // `make e2e-update-snapshots` asks for it: a missing baseline fails.
  updateSnapshots: 'none',
  // One name per screenshot, without the OS or project: baselines come
  // only from the Linux Docker image.
  snapshotPathTemplate: '{testDir}/__screenshots__/{testFilePath}/{arg}{ext}',
  use: {
    baseURL,
    trace: 'on-first-retry',
    locale: 'zh-TW',
    timezoneId: 'Asia/Taipei',
  },
  projects: [
    {
      name: 'chromium',
      use: {
        ...devices['Desktop Chrome'],
        // Full Chromium rather than the default headless shell, which
        // ignores the flag below.
        channel: 'chromium',
        launchOptions: {
          // The forms create Idempotency-Keys with crypto.randomUUID, which
          // browsers offer only on https or localhost. The backend is
          // http://127.0.0.1:18080 from Linux local containers (host network),
          // and http://host.docker.internal:18080 from macOS and CI containers.
          args: [`--unsafely-treat-insecure-origin-as-secure=${new URL(baseURL).origin}`],
        },
      },
    },
  ],
});
