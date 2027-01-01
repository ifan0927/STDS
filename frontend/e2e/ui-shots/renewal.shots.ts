import { adminMe, loggedIn, tabReplies } from './fixtures';
import { expect, test } from './harness';

const session = {
  ...loggedIn,
  'GET /api/v1/me': {
    json: {
      ...adminMe,
      allowedActions: ['leasing.room.list', 'leasing.lease.view', 'leasing.lease.create'],
    },
  },
};

for (const width of [1280, 1920]) {
  for (const id of ['normal', 'paid', 'blocked', 'long']) {
    test(`renewal ${id} at ${width}`, async ({ page, api, shot }) => {
      api(session);
      await page.setViewportSize({ width, height: 720 });
      await page.goto('/workbench/leases/' + (id === 'long' ? 'normal' : id) + '/renew');
      const table = page.locator('app-rent-comparison-panel app-panel-table');
      const save = page.getByRole('button', { name: '儲存' });
      await expect(save).toBeEnabled();
      if (id === 'paid' || id === 'blocked') {
        await page.locator('#monthlyRent').fill('6000');
        await expect(table.getByText('$6,000').first()).toBeVisible();
        if (id === 'blocked') {
          await expect(table.getByText(/原手動調整為/)).toBeVisible();
          await save.click();
          await expect(page.getByText(/已有新的收款/)).toBeVisible();
        }
        await expect(table.getByText('補足本期，依原租金')).toBeVisible();
        await expect(table.getByText('$3,677')).toBeVisible();
        await expect(page.locator('#monthlyRent')).toHaveValue('6000');
      }
      if (id === 'long') {
        const frame = page.locator('app-page-frame');
        const height = await frame.evaluate((el) => el.scrollHeight);
        const end = page.locator('#endDate');
        await end.fill('2031-12-31');
        await end.press('Enter');
        await page.locator('h1').click();
        await expect(table.locator('tbody tr')).toHaveCount(60);
        await expect(page.getByText('$417,600')).toBeVisible();
        expect(await frame.evaluate((el) => el.scrollHeight)).toBe(height);
        const measurements = () =>
          table.evaluate((el) => {
            const headers = Array.from(el.querySelectorAll('th'), (th) =>
              th.getBoundingClientRect(),
            );
            const cells = Array.from(el.querySelectorAll<HTMLTableRowElement>('tbody tr'), (tr) =>
              Array.from(tr.cells),
            );
            const fits = cells.every((row) =>
              row.every((cell, index) => {
                const box = cell.getBoundingClientRect();
                const range = document.createRange();
                range.selectNodeContents(cell);
                const text = range.getBoundingClientRect();
                return (
                  text.left >= box.left &&
                  text.right <= box.right &&
                  Math.abs(box.left - headers[index].left) <= 1 &&
                  Math.abs(box.right - headers[index].right) <= 1
                );
              }),
            );
            return {
              fits,
              scroll: el.scrollTop,
              overflow: el.scrollWidth - el.clientWidth,
              top: headers[0].top,
              widths: headers.map((box) => box.width),
              pageOverflow: document.documentElement.scrollWidth - innerWidth,
            };
          });
        const before = await measurements();
        expect(before).toMatchObject({ fits: true, overflow: 0, pageOverflow: 0 });
        await table.evaluate((el) => (el.scrollTop = el.scrollHeight));
        const after = await measurements();
        expect(after.scroll).toBeGreaterThan(0);
        expect(after).toEqual({ ...before, scroll: after.scroll });
        console.log(width, after);
      }
      await expect(save).toBeEnabled();
      const layout = await table.evaluate((el) => {
        const rows = Array.from(el.querySelectorAll<HTMLTableRowElement>('tbody tr'));
        const datesFit = rows.every((row) => {
          const cell = row.cells[0];
          const dates = cell.querySelectorAll('time');
          if (dates.length !== 2) return false;
          const [start, end] = Array.from(dates, (date) => date.getBoundingClientRect());
          const line = parseFloat(getComputedStyle(cell).lineHeight);
          return start.height <= line && end.height <= line && start.bottom <= end.top;
        });
        const columnsFit = rows.every((row) =>
          Array.from(row.cells).every((cell) => {
            const range = document.createRange();
            range.selectNodeContents(cell);
            const text = range.getBoundingClientRect();
            const box = cell.getBoundingClientRect();
            return text.left >= box.left && text.right <= box.right;
          }),
        );
        return { datesFit, columnsFit, height: el.clientHeight };
      });
      expect(layout).toEqual({ datesFit: true, columnsFit: true, height: 420 });

      const panel = page.locator('app-rent-comparison-panel');
      const total = panel.getByText('變更後合計', { exact: true });
      const paid = panel.getByText('已收款的期別維持不變', { exact: true });
      for (const footer of [total, panel.locator('strong').last(), paid]) {
        await expect(footer).toBeInViewport({ ratio: 1 });
        const bottom = await footer.evaluate((el) => el.getBoundingClientRect().bottom);
        expect(bottom).toBeLessThanOrEqual(720);
        console.log(id, width, await footer.innerText(), bottom);
      }
      await shot(`renewal-${id}-${width}`);
    });
  }
}

for (const [id, text] of [
  ['overlap', '與下一份租約重疊'],
  ['failure', '無法讀取對照'],
  ['missing', '找不到租約'],
  ['error', '無法讀取租約'],
  ['forbidden', '您沒有檢視此頁的權限'],
  ['unknown', '租約可能已變更'],
  ['merge', '原手動調整為'],
  ['waived', '免收'],
]) {
  test('renewal ' + id, async ({ page, api, shot }) => {
    api(
      id === 'forbidden'
        ? { ...loggedIn, 'GET /api/v1/me': { json: { ...adminMe, allowedActions: [] } } }
        : session,
    );
    await page.goto('/workbench/leases/' + id + '/renew');
    if (id === 'unknown') await page.getByRole('button', { name: '儲存' }).click();
    await expect(page.getByText(text, { exact: false }).first()).toBeVisible();
    if (id === 'overlap' || id === 'failure')
      await expect(page.getByRole('button', { name: '儲存' })).toBeDisabled();
    await shot('renewal-' + id);
  });
}

test('renewal from expired reminder returns to the same room', async ({ page, api, shot }) => {
  api({ ...session, ...tabReplies });
  await page.goto('/workbench');
  await page.getByRole('option').filter({ hasText: 'B01' }).click();
  const link = page.getByRole('link', { name: '續約' });
  await expect(link).toBeVisible();
  await shot('renewal-reminder');
  await link.click();
  await expect(page).toHaveURL(/\/workbench\/leases\/.+\/renew/);
  await expect(page.locator('app-page-frame .header')).toContainText('B01');
  const room = new URL(page.url()).searchParams.get('room');
  expect(room).toBeTruthy();
  await page.getByRole('button', { name: '儲存' }).click();
  await expect(page.getByText('已續約至 2027-12-31')).toBeVisible();
  await expect(page.getByRole('tab', { name: '租約', selected: true })).toBeVisible();
  expect(new URL(page.url()).searchParams.get('room')).toBe(room);
  await expect(page.getByText(/租約已於 2026-08-30 到期/)).toBeVisible();
});

test('renewal comparison pending and missing fields', async ({ page, api, shot }) => {
  api(session);
  await page.goto('/workbench/leases/normal/renew');
  const save = page.getByRole('button', { name: '儲存' });
  await expect(save).toBeEnabled();
  const rent = page.locator('#monthlyRent');
  await rent.clear();
  await expect(page.getByText('填妥後顯示')).toBeVisible();
  await expect(save).toBeDisabled();
  await shot('renewal-empty');
  await page.clock.install();
  await page.clock.pauseAt(new Date(Date.now() + 1000));
  await rent.fill('6000');
  await page.clock.runFor(50);
  await expect(page.locator('app-rent-comparison-panel [role=status]')).toBeVisible();
  await expect(save).toBeDisabled();
  await shot('renewal-loading');
});
