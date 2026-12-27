import { defineConfig } from '@playwright/test';

// Screenshots for checking a screen by eye, without the backend, Docker or a
// database: `make ui-shots`, after `ng build --configuration development`.
// The browser opens https://stds.test, an address that does not exist;
// e2e/ui-shots/harness.ts answers every request, the app's files from dist/
// and the API from fixed data, so nothing listens on a port.
//
// These pictures are for looking at only. They are rendered with the host's
// own Chinese fonts, which can differ from the Linux image, so they are never
// baselines for `make e2e-update-snapshots` (docs/adr/0017).
export default defineConfig({
  testDir: './e2e/ui-shots',
  // Not *.spec.ts: playwright.config.ts collects those under e2e/ for `make e2e`.
  testMatch: '**/*.shots.ts',
  outputDir: './ui-shots/.results',
  reporter: 'list',
  retries: 0,
  use: {
    // https, so browser features offered only to secure origins
    // (crypto.randomUUID) exist as in production.
    baseURL: 'https://stds.test',
    viewport: { width: 1280, height: 720 },
    locale: 'zh-TW',
    timezoneId: 'Asia/Taipei',
    serviceWorkers: 'block',
    contextOptions: { reducedMotion: 'reduce' },
  },
});
