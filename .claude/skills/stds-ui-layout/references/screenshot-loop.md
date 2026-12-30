# Screenshot loop

`make ui-shots` renders screens from the built app with a fixed backend: no server, Docker, database or open port. The browser opens `https://stds.test`, which does not exist; `frontend/e2e/ui-shots/harness.ts` answers every request, files from `frontend/dist/stds/browser` and API paths from fixed data. Pictures are 1280x720 PNGs in `frontend/ui-shots/latest/` (git-ignored).

## Running

1. `cd frontend && npx ng build --configuration development`
2. From the repository root, as the whole command: `make ui-shots`

It takes the screens your change can affect and lists their shot files first; pictures of other screens in `latest/` may be old. CI takes all of them. After a CI failure in 截圖, take all with `make ui-shots FULL=1`.

Run it directly on the machine: no Docker image and no `LD_LIBRARY_PATH`. Keep it exactly `make ui-shots`: from `frontend/`, make answers "Nothing to be done" because a directory named `ui-shots` exists there. If the machine runs agents in a sandbox, run this command outside it.

Because this command may run your test code outside a sandbox, keep the shot files to navigation, waiting, measuring and screenshots. No file writes, network calls or shell use in them.

| Message | Meaning |
|---|---|
| `no build at …: run ng build` | step 1 was skipped or failed |
| `no fixture: GET /api/v1/…` | the screen calls something the test did not answer: add it to the map |
| `external request: …` | the page asked another origin; find out why before allowing anything |
| `pageerror: …` | a runtime error in the app: a finding, fix it |
| `Executable doesn't exist … chromium` | ask the reviewer to run `cd frontend && npx playwright install chromium` |
| `error while loading shared libraries: …` | the machine lacks a Chromium system library: do not work around it; write under CI 未涵蓋的驗證 that the screenshots did not run, and name the library |
| `MachPortRendezvousServer … Permission denied` | macOS only: the command ran inside a sandbox: run it bare from the root |

## Adding a screen

Files in `frontend/e2e/ui-shots/`, named `*.shots.ts` (not `.spec.ts`, which `make e2e` collects).

1. Data in `fixtures.ts`, typed by the generated client (`import type { … } from '../../src/app/api/generated/client/model'`). `loggedIn` holds what every screen needs after login; spread it and add the screen's own calls. `problem(status, title, code)` builds an error the app shows with the backend's message.
2. A case table with one row per state and what to wait for, as in `people-list.shots.ts`:

```ts
import { loggedIn, problem } from './fixtures';
import { expect, test, type ApiReply } from './harness';

const cases: readonly { state: string; leases: ApiReply; waitFor: string }[] = [
  { state: 'ready', leases: { json: leasePage }, waitFor: 'td:has-text("歐陽陳美玲")' },
  { state: 'empty', leases: { json: noLeases }, waitFor: 'text=沒有符合條件的租約' },
  { state: 'error', leases: problem(500, '系統暫時無法處理您的要求，請稍後再試。', 'internal'), waitFor: '.ant-alert-error' },
  { state: 'forbidden', leases: problem(403, '沒有權限', 'forbidden'), waitFor: '.ant-result' },
  { state: 'loading', leases: 'pending', waitFor: '.ant-spin-spinning' },
];

for (const { state, leases, waitFor } of cases) {
  test(`lease list ${state}`, async ({ page, api, shot }) => {
    api({ ...loggedIn, 'GET /api/v1/leases': leases });
    await page.goto('/leases');
    await expect(page.locator(waitFor).first()).toBeVisible();
    if (state !== 'loading') {
      await expect(page.locator('.ant-spin-spinning, .ant-spin-blur')).toHaveCount(0);
    }
    await shot(`lease-list-${state}`);
  });
}
```

Rules that keep pictures trustworthy:

- Wait for something only that state shows, and for no loading overlay. Never a fixed delay.
- Fixture data looks like real work: names from one to twenty characters, a long address, a missing value, statuses of every kind, amounts such as 38,500 and 112,000 rather than round thousands, dates spread over years. Rows follow the sort the screen shows as active.
- States reached by acting (a field error, a confirm dialog, outcome unknown): act in the test (fill, click, answer the POST with a `problem(...)`), then shoot.
- Window-sized pictures by default. With `fullPage: true`, fixed elements (the sider's fold button) stay where the first window ended; that is the picture, not the screen.
- Pictures differ by a couple of colour levels at antialiased edges between runs. Compare by eye or by measuring, never by file hash.
- These pictures use this machine's fonts. They are never baselines for `make e2e-update-snapshots`.

## Measuring

When a rubric item is about pixels, measure in a temporary shot file and delete it afterwards (or keep it if the reviewer wants the numbers checked every run).

```ts
import { loggedIn, peoplePage } from './fixtures';
import { expect, test } from './harness';

test('measure people list', async ({ page, api }) => {
  api({ ...loggedIn, 'GET /api/v1/users': { json: peoplePage } });
  await page.goto('/users');
  await expect(page.locator('tbody tr').first()).toBeVisible();

  const m = await page.evaluate(() => {
    const box = (selector: string) => document.querySelector(selector)?.getBoundingClientRect();
    const textBox = (element: Element) => {
      const range = document.createRange();
      range.selectNodeContents(element);
      return range.getBoundingClientRect();
    };
    const mid = (r: DOMRect) => r.top + r.height / 2;
    const title = document.querySelector('h1');
    const action = box('[pageActions]');
    const filters = box('[listFilters]');
    const table = box('nz-table');
    const lastHeader = [...document.querySelectorAll('th')].at(-1);
    const firstAction = box('app-row-actions > [nz-button]');
    return {
      titleToAction: title && action ? mid(action) - mid(textBox(title)) : null,
      filtersToTable: filters && table ? table.top - filters.bottom : null,
      tableOverflow: table ? table.right - (box('.ant-card-body')?.right ?? 0) + 24 : null,
      actionsUnderHeader:
        lastHeader && firstAction ? firstAction.left - textBox(lastHeader).left : null,
      rowHeights: [...document.querySelectorAll('tbody tr')].map((r) => r.getBoundingClientRect().height),
    };
  });
  console.log(JSON.stringify(m));
  expect(Math.abs(m.titleToAction ?? 99)).toBeLessThanOrEqual(1);
  expect(m.filtersToTable).toBe(16);
});
```

Expected on the people list: `titleToAction` 0, `filtersToTable` 16, `tableOverflow` 0, `actionsUnderHeader` within 1px of zero (first button border relative to the header text), single-line rows 49. Reading `.ant-*` selectors in a measurement is fine; styling them is not.

## What reading alone catches

Tested on this project with a reader that had not seen the changes: title/action misalignment of 7px, a missing white container, an over-wide input, a left-aligned amount column, a 4px gap where 16px belongs, and columns squeezed into vertical text were all found from the PNG. It also noticed data that made no sense (rows out of the shown sort order), so keep fixtures coherent. It was fooled once by a full-page picture's fixed element.
