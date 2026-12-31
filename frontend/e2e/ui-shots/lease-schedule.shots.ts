import { addDeposit, collectionLease } from './collection-data';
import { activeLeasePath, adminMe, loggedIn, scheduleReplies, tabReplies } from './fixtures';
import { expect, test } from './harness';

const me = {
  ...adminMe,
  allowedActions: [
    ...adminMe.allowedActions,
    'leasing.property.list',
    'leasing.room.list',
    'leasing.room.view',
  ],
};

for (const width of [1280, 1920]) {
  test(`seven charge statuses at ${width}`, async ({ page, api, shot }) => {
    await page.setViewportSize({ width, height: 720 });
    await page.clock.setFixedTime(new Date('2026-03-10T04:00:00Z'));
    const lease = collectionLease();
    addDeposit(lease);
    const charges = lease.charges;
    Object.assign(charges[1], {
      status: 'settled',
      receivedAmount: 5000,
      outstandingAmount: 0,
      overdueDays: 0,
    });
    Object.assign(charges[3], { status: 'partial', receivedAmount: 300, outstandingAmount: 5500 });
    Object.assign(charges[5], { status: 'paid', receivedAmount: 5800, outstandingAmount: 0 });
    Object.assign(charges.at(-1)!, {
      status: 'waived',
      amountDue: 0,
      outstandingAmount: 0,
      overdueDays: 0,
      adjustedByName: '林雅琪',
      adjustedAt: '2026-03-01T01:00:00Z',
    });
    lease.deposit.amount = 0;
    api({
      ...loggedIn,
      ...tabReplies,
      [activeLeasePath]: { json: lease },
      'GET /api/v1/me': { json: me },
    });
    await page.goto('/workbench');
    await page.getByRole('option').filter({ hasText: 'A05' }).click();
    const toggle = page.getByRole('button', { name: /顯示各期明細.*免收/ });
    await expect(toggle).toBeVisible();
    await expect(page.locator('.ant-spin-spinning, .ant-spin-blur')).toHaveCount(0);
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(width);
    await toggle.evaluate((el) => el.scrollIntoView({ block: 'center' }));
    expect(
      await toggle.evaluate(
        (el) => el.getBoundingClientRect().width <= el.parentElement!.clientWidth,
      ),
    ).toBe(true);
    await shot(`lease-counts-${width}`);
    await toggle.click();
    const table = page.locator('app-lease-data app-panel-table');
    await table.evaluate((el) => el.scrollIntoView({ block: 'center' }));
    await expect(table.locator('tbody nz-tag').nth(6)).toBeInViewport();
    expect(await table.evaluate((el) => el.scrollWidth - el.clientWidth)).toBe(0);
    await shot(`lease-statuses-${width}`);
  });

  for (const [room, periods] of [
    ['A05', 12],
    ['A02', 240],
    ['A01', 0],
  ] as const) {
    test(`lease ${room} at ${width}`, async ({ page, api, shot }) => {
      await page.setViewportSize({ width, height: 720 });
      api({ ...loggedIn, ...tabReplies, 'GET /api/v1/me': { json: me } });
      await page.goto('/workbench');
      await page.getByRole('option').filter({ hasText: room }).click();
      const table = page.locator('app-lease-data app-panel-table');
      if (periods) {
        await page.getByRole('button', { name: '顯示各期明細' }).click();
        await expect(table.locator('tbody tr')).toHaveCount(periods + 1);
        await table.evaluate((el) => el.scrollIntoView({ block: 'center' }));
        if (periods === 240) {
          const header = table.locator('thead tr');
          const top = await header.evaluate((el) => el.getBoundingClientRect().top);
          await table.evaluate((el) => (el.scrollTop = el.scrollHeight));
          await expect(table.locator('tbody tr').last()).toBeInViewport();
          expect(await header.evaluate((el) => el.getBoundingClientRect().top)).toBe(top);
        }
      } else {
        await expect(table.locator('tbody tr')).toHaveCount(2);
        await table.evaluate((el) => el.scrollIntoView({ block: 'end' }));
        if (width === 1280) {
          const fits = await table.evaluate((el) => {
            const panel = el
              .closest('app-panel')!
              .querySelector('.ant-card-body')!
              .getBoundingClientRect();
            const inside = (cell: Element) => {
              const box = cell.getBoundingClientRect();
              return box.left >= panel.left + 24 && box.right <= panel.right - 24 && box.width > 0;
            };
            return {
              columns: [...el.querySelectorAll('th')].map(inside),
              cells: [...el.querySelectorAll('td, button')].every(inside),
              overflow: el.scrollWidth - el.clientWidth,
            };
          });
          expect(fits).toEqual({ columns: [true, true, true, true], cells: true, overflow: 0 });
        }
      }
      await expect(page.locator('.ant-spin-spinning')).toHaveCount(0);
      await shot(`lease-${periods || 'others'}-${width}`);
    });
  }
}

const visibleScrollbars = test.extend({
  launchOptions: { ignoreDefaultArgs: ['--hide-scrollbars'] },
});

for (const visible of [false, true]) {
  const run = visible ? visibleScrollbars : test;
  const title = visible
    ? 'workbench schedule keeps 240 rows aligned after narrowing with visible scrollbars'
    : 'workbench schedule keeps the header aligned while scrolling 240 rows';

  run(title, async ({ page, api, shot }) => {
    const panel = page.locator('app-lease-data app-panel-table');
    const rows = panel.locator('tbody tr');
    const header = panel.locator('thead tr');
    const columns = header.locator('th');
    const middle = rows.nth(119).locator('td');
    const widths = (cells: Element[]) => cells.map((cell) => cell.getBoundingClientRect().width);

    async function openSchedule(count: 3 | 12 | 240) {
      api({ ...loggedIn, ...scheduleReplies(count), 'GET /api/v1/me': { json: me } });
      await page.goto('/workbench');
      await page.getByRole('option').filter({ hasText: 'A02' }).click();
      await page.getByRole('button', { name: '顯示各期明細' }).click();
      await expect(rows).toHaveCount(count + 1);
      await expect(page.locator('.ant-spin-spinning, .ant-spin-blur')).toHaveCount(0);
      await panel.evaluate((el) => el.scrollIntoView({ block: 'center' }));
    }

    for (const width of visible ? [1600] : [1280, 1920]) {
      await page.setViewportSize({ width, height: 720 });
      await openSchedule(3);
      await expect(rows.first()).toBeVisible();
      const short = await panel.evaluate((el: HTMLElement) => ({
        height: el.clientHeight,
        content: el.scrollHeight,
        table: el.querySelector('table')!.getBoundingClientRect().height,
        scrollbar: el.offsetWidth - el.clientWidth,
      }));
      expect(short.height).toBeLessThan(535);
      expect(short.height).toBe(short.content);
      expect(short.height).toBe(short.table);
      expect(short.scrollbar).toBe(0);

      if (width === 1280) await shot('lease-schedule-ready');
      await openSchedule(12);
      const height = await page.evaluate(() => document.documentElement.scrollHeight);

      await openSchedule(240);
      await expect(panel.locator('table')).toHaveCount(1);
      await expect(panel.locator('nz-spin > div')).toHaveClass(['ant-spin-container']);
      const top = await header.evaluate((el) => el.getBoundingClientRect().top);
      const offset = await panel.evaluate((el) => {
        el.scrollTop = (el.scrollHeight - el.clientHeight) / 2;
        return el.scrollTop;
      });
      expect(offset).toBeGreaterThan(0);
      const size = await page.evaluate(() => ({
        height: document.documentElement.scrollHeight,
        width: document.documentElement.scrollWidth,
        available: document.documentElement.clientWidth,
      }));
      console.log({ width, short, height, top, offset, size });
      expect(size.height).toBe(height);
      expect(size.width).toBe(size.available);
      if (!visible) expect(size.width).toBe(width);

      const checkLayout = async (periodWidth: number) => {
        await expect(rows.nth(119)).toBeInViewport();
        expect(await header.evaluate((el) => el.getBoundingClientRect().top)).toBe(top);
        const uncovered = await columns.evaluateAll((cells) =>
          cells.every((cell) => {
            const rect = cell.getBoundingClientRect();
            return cell.contains(
              document.elementFromPoint(rect.x + rect.width / 2, rect.y + rect.height / 2),
            );
          }),
        );
        expect(uncovered).toBe(true);
        const box = await panel.evaluate((el: HTMLElement) => ({
          height: el.clientHeight,
          width: el.clientWidth,
          table: el.querySelector('table')!.getBoundingClientRect().width,
          content: el.scrollWidth,
          scrollbar: el.offsetWidth - el.clientWidth,
          scroll: el.scrollTop,
        }));
        expect(box.height).toBe(535);
        expect(box.scroll).toBe(offset);
        expect(box.content).toBe(box.width);
        expect(Math.round(box.table)).toBe(box.width);
        if (visible) expect(box.scrollbar).toBeGreaterThan(0);
        const headings = await columns.evaluateAll(widths);
        const cells = await middle.evaluateAll(widths);
        console.log({ box, headings, cells });
        const expected = [periodWidth, 120, 120, box.table - periodWidth - 240];
        expect(headings).toHaveLength(expected.length);
        expect(cells).toHaveLength(expected.length);
        expected.forEach((value, i) => {
          expect(Math.abs(headings[i] - cells[i])).toBeLessThanOrEqual(1);
          expect(Math.abs(headings[i] - value)).toBeLessThanOrEqual(1);
          expect(Math.abs(cells[i] - value)).toBeLessThanOrEqual(1);
        });
        return expected;
      };

      await checkLayout(224);
      if (width === 1280) await shot('lease-schedule-middle');
      if (visible) {
        await page.setViewportSize({ width: 1280, height: 720 });
        await checkLayout(224);
      }

      const { right, y } = await columns.first().evaluate((cell) => {
        const rect = cell.getBoundingClientRect();
        return { right: rect.right, y: rect.top + rect.height / 2 };
      });
      await page.mouse.move(right - 1, y);
      await page.mouse.down();
      await page.mouse.move(right + 40, y, { steps: 5 });
      await page.mouse.up();
      await expect.poll(() => columns.first().evaluate((cell) => cell.clientWidth)).toBe(264);
      const resized = await checkLayout(264);
      await expect.poll(() => columns.evaluateAll(widths)).toEqual(resized);
      await expect.poll(() => middle.evaluateAll(widths)).toEqual(resized);
      if (visible) await shot('lease-schedule-resized');
    }
  });
}
