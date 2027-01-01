import type { Locator } from '@playwright/test';
import { addDeposit, allowUnpaidAdjustments, collectionLease } from './collection-data';
import {
  activeLeasePath,
  adminMe,
  loggedIn,
  problem,
  scheduleReplies,
  tabReplies,
} from './fixtures';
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

async function checkScheduleCells(table: Locator) {
  const failures = await table.locator('tbody tr').evaluateAll((rows) => {
    const problems: string[] = [];
    function inside(cell: Element, box: DOMRect) {
      const rect = cell.getBoundingClientRect();
      const padding = getComputedStyle(cell);
      return (
        box.left >= rect.left + parseFloat(padding.paddingLeft) &&
        box.right <= rect.right - parseFloat(padding.paddingRight) &&
        box.top >= rect.top &&
        box.bottom <= rect.bottom
      );
    }
    function singleLine(cell: Element, text: Element) {
      const range = document.createRange();
      range.selectNodeContents(text);
      return (
        cell.scrollWidth <= cell.clientWidth &&
        range.getClientRects().length === 1 &&
        inside(cell, range.getBoundingClientRect())
      );
    }
    rows.forEach((row, index) => {
      const [item, date, amount, status, actions] = row.querySelectorAll('td');
      if (!singleLine(date, date)) problems.push(index + ' due date');
      if (!singleLine(amount, amount)) problems.push(index + ' amount');
      for (const value of item.querySelectorAll('div span, div time')) {
        if (!singleLine(item, value)) problems.push(index + ' adjustment ' + value.textContent);
      }
      const tag = status.querySelector('nz-tag')!;
      if (!inside(status, tag.getBoundingClientRect())) problems.push(index + ' status');
      const button = actions.querySelector('button');
      if (button && !inside(actions, button.getBoundingClientRect()))
        problems.push(index + ' action');
    });
    return problems;
  });
  expect(failures).toEqual([]);
}

for (const width of [1280, 1920]) {
  test(`seven charge statuses at ${width}`, async ({ page, api, shot }) => {
    await page.setViewportSize({ width, height: 720 });
    await page.clock.setFixedTime(new Date('2026-03-10T04:00:00Z'));
    const lease = collectionLease();
    addDeposit(lease);
    const charges = lease.charges;
    Object.assign(charges[0], {
      amountDue: 1000008,
      outstandingAmount: 1000008,
      adjustedByName: '林雅琪',
      adjustedAt: '2026-03-01T01:00:00Z',
    });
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
    allowUnpaidAdjustments(lease);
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
    await expect(table.locator('tbody tr').first().locator('time')).toHaveText('2026-03-01');
    await expect(table.locator('tbody tr').nth(1).locator('td').nth(2)).toHaveText('$1,000,008');
    await checkScheduleCells(table);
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
        await checkScheduleCells(table);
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
      await expect(columns).toHaveCount(5);
      await expect(panel.getByRole('button', { name: '調整' })).toHaveCount(count + 1);
      await expect(page.locator('.ant-spin-spinning, .ant-spin-blur')).toHaveCount(0);
      await panel.evaluate((el) => el.scrollIntoView({ block: 'center' }));
    }

    for (const width of visible ? [1600] : [1280, 1920]) {
      await page.setViewportSize({ width, height: 720 });
      await openSchedule(3);
      await expect(rows.first()).toBeVisible();
      await checkScheduleCells(panel);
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
        const expected = [periodWidth, 100, 100, box.table - periodWidth - 272, 72];
        expect(headings).toHaveLength(expected.length);
        expect(cells).toHaveLength(expected.length);
        expected.forEach((value, i) => {
          expect(Math.abs(headings[i] - cells[i])).toBeLessThanOrEqual(1);
          expect(Math.abs(headings[i] - value)).toBeLessThanOrEqual(1);
          expect(Math.abs(cells[i] - value)).toBeLessThanOrEqual(1);
        });
        await checkScheduleCells(panel);
        return expected;
      };

      await checkLayout(190);
      if (width === 1280) await shot('lease-schedule-middle');
      if (visible) {
        await page.setViewportSize({ width: 1280, height: 720 });
        await checkLayout(190);
      }

      const { right, y } = await columns.first().evaluate((cell) => {
        const rect = cell.getBoundingClientRect();
        return { right: rect.right, y: rect.top + rect.height / 2 };
      });
      await page.mouse.move(right - 1, y);
      await page.mouse.down();
      await page.mouse.move(right + 40, y, { steps: 5 });
      await page.mouse.up();
      await expect.poll(() => columns.first().evaluate((cell) => cell.clientWidth)).toBe(230);
      const resized = await checkLayout(230);
      await expect.poll(() => columns.evaluateAll(widths)).toEqual(resized);
      await expect.poll(() => middle.evaluateAll(widths)).toEqual(resized);
      if (visible) await shot('lease-schedule-resized');
    }
  });
}

for (const state of ['ready', 'refused', 'unknown']) {
  test(`charge adjustment ${state} at 1280`, async ({ page, api, shot }) => {
    await page.setViewportSize({ width: 1280, height: 720 });
    await page.clock.setFixedTime(new Date('2026-03-10T04:00:00Z'));
    const lease = collectionLease();
    allowUnpaidAdjustments(lease);
    Object.assign(lease.charges[1], {
      status: 'paid',
      receivedAmount: 5800,
      outstandingAmount: 0,
      overdueDays: 0,
      allowedActions: [],
    });
    api({
      ...loggedIn,
      ...tabReplies,
      [activeLeasePath]: { json: lease },
      'GET /api/v1/me': { json: me },
      [`POST /api/v1/leases/${lease.id}/charges/${lease.charges[0].id}/adjust`]:
        state === 'refused'
          ? problem(409, '此款項已有收款，請先作廢收款紀錄', 'leasing.charge_has_receipts')
          : problem(500, '系統暫時無法處理您的要求，請稍後再試。', 'internal'),
    });
    await page.goto('/workbench');
    await page.getByRole('option').filter({ hasText: 'A05' }).click();
    await page.getByRole('button', { name: /顯示各期明細/ }).click();
    const table = page.locator('app-lease-data app-panel-table');
    await table.evaluate((el) => el.scrollIntoView({ block: 'center' }));
    const button = table.getByRole('button', { name: '調整' }).first();
    await expect(button).toBeInViewport({ ratio: 1 });
    await expect(page.locator('.ant-spin-spinning, .ant-spin-blur')).toHaveCount(0);
    if (state === 'ready') {
      await expect(table.locator('th')).toHaveCount(5);
      expect(await table.evaluate((el) => el.scrollWidth - el.clientWidth)).toBe(0);
      expect(
        await button.evaluate((el) => {
          const header = el.closest('table')!.querySelector('th:last-child')!;
          const text = document.createRange();
          text.selectNodeContents(header);
          const rect = el.getBoundingClientRect();
          return (
            Math.abs(text.getBoundingClientRect().left - rect.left) <= 1 &&
            rect.right <= header.getBoundingClientRect().right &&
            header.clientWidth === 72
          );
        }),
      ).toBe(true);
      await shot('lease-adjust-actions-1280');
    }
    await button.click();
    const dialog = page.getByRole('dialog');
    const amount = dialog.getByLabel('應繳金額');
    await expect(amount).toHaveValue('5800');
    await amount.fill('5500');
    await expect(page.locator('.ant-modal')).toHaveCSS('width', '520px');
    const save = dialog.getByRole('button', { name: '儲存' });
    if (state === 'ready') {
      await shot('lease-adjust-dialog-1280');
      await amount.fill('-1');
      await save.click();
      await expect(dialog.getByText('應繳金額不可小於 0')).toBeVisible();
      await shot('lease-adjust-field-error-1280');
    } else {
      await save.click();
      await expect(
        dialog.getByText(state === 'refused' ? /此款項已有收款/ : /無法確認是否已調整/),
      ).toBeVisible();
      await shot(`lease-adjust-${state}-1280`);
    }
  });
}
