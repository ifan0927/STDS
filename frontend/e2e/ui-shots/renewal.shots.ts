import { adminMe, loggedIn, tabReplies, problem } from './fixtures';
import { expect, test, type ApiMap } from './harness';

import { renewalData, id as leaseId, action, overlap, blocked, failure } from './renewal-data';
import type { LeaseDetails } from '../../src/app/api/generated/client/model';

const session = {
  ...loggedIn,
  'GET /api/v1/me': {
    json: {
      ...adminMe,
      allowedActions: ['leasing.room.list', 'leasing.lease.view', 'leasing.lease.create', action],
    },
  },
};

const path = '/workbench/leases/' + leaseId + '/renew';
function answers(key: string): ApiMap {
  const data = renewalData(key);
  const url = '/api/v1/leases/' + leaseId;
  return {
    ...session,
    ['GET ' + url]:
      key === 'missing'
        ? problem(404, '找不到租約', 'leasing.lease_not_found')
        : key === 'error'
          ? problem(500, '無法讀取租約', 'platform.internal')
          : { json: data.lease },
    ['GET /api/v1/rooms/' + data.room.id]: { json: data.room },
    ['GET ' + url + '/renewal-preview']: (query) => {
      if (key === 'overlap') {
        const code = 'leasing.lease_period_overlap';
        return problem(409, overlap, code, [{ field: 'endDate', code, message: overlap }]);
      }
      if (key === 'failure') return problem(500, failure, 'platform.internal');
      return { json: data.preview(query.get('endDate')!, Number(query.get('monthlyRent'))) };
    },
    ['POST ' + url + '/renew']: () =>
      data.save() === 'blocked'
        ? problem(409, blocked, 'leasing.lease_change_outdated')
        : problem(500, '無法確認', 'platform.internal'),
  };
}

for (const width of [1280, 1920]) {
  for (const id of ['normal', 'paid', 'blocked', 'long']) {
    test(`renewal ${id} at ${width}`, async ({ page, api, shot }) => {
      api(answers(id));
      await page.setViewportSize({ width, height: 720 });
      await page.goto(path);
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
        : answers(id),
    );
    await page.goto(path);
    if (id === 'unknown') await page.getByRole('button', { name: '儲存' }).click();
    await expect(page.getByText(text, { exact: false }).first()).toBeVisible();
    if (id === 'overlap' || id === 'failure')
      await expect(page.getByRole('button', { name: '儲存' })).toBeDisabled();
    await shot('renewal-' + id);
  });
}

function workbench(reason?: string): ApiMap {
  const url = '/api/v1/leases/0193f0a0-0000-7000-8000-000000001027';
  const replies: ApiMap = tabReplies;
  const original = replies['GET ' + url] as { json: LeaseDetails };
  const lease = {
    ...original.json,
    allowedActions: reason ? [] : [action],
    blockedActions: reason ? [{ action, reason }] : [],
  };
  const data = renewalData('normal');
  return {
    ...session,
    ...tabReplies,
    ['GET ' + url]: { json: lease },
    ['GET ' + url + '/renewal-preview']: (query) => ({
      json: data.preview(query.get('endDate')!, 5800),
    }),
    ['POST ' + url + '/renew']: { json: data.preview('2027-12-31', 5800) },
  };
}

test('renewal is first and displays the lease block reason', async ({ page, api, shot }) => {
  const reason = '此物業已結束代管，不能續約，請先恢復代管';
  api(workbench(reason));
  await page.goto('/workbench');
  await page.getByRole('option').filter({ hasText: 'B01' }).click();
  await page.getByRole('button', { name: '租約操作' }).click();
  const first = page.getByRole('menuitem').filter({ hasText: '續約' }).first();
  await expect(first).toHaveAttribute('aria-disabled', 'true');
  await expect(first).toContainText(reason);
  await expect(page.getByRole('link', { name: '續約' })).toHaveCount(0);
  await shot('renewal-menu-blocked');
});

test('renewal from expired reminder returns to the same room', async ({ page, api, shot }) => {
  api(workbench());
  await page.goto('/workbench?view=all');
  await page.getByRole('option').filter({ hasText: 'B01' }).click();
  const link = page.getByRole('link', { name: '續約' });
  await expect(link).toBeVisible();
  await shot('renewal-reminder');
  const trigger = page.getByRole('button', { name: '租約操作' });
  await trigger.click();
  const first = page
    .locator('nz-dropdown-menu [role=menuitem], .ant-dropdown [role=menuitem]')
    .first();
  await expect(first).toHaveText('續約');
  expect(await first.getAttribute('href')).toBe(await link.getAttribute('href'));
  await shot('renewal-menu');
  await first.press('Escape');
  await link.click();
  await expect(page).toHaveURL(/\/workbench\/leases\/.+\/renew/);
  await expect(page.locator('app-page-frame .header')).toContainText('B01');
  await expect(page.getByRole('link', { name: '返回工作台' })).toHaveAttribute('href', /view=all/);
  const room = new URL(page.url()).searchParams.get('room');
  expect(room).toBeTruthy();
  await expect(page.locator('#endDate')).toHaveValue('2027-08-30');
  await page.locator('#endDate').fill('2027-12-31');
  await page.locator('#endDate').press('Enter');
  await page.locator('h1').click();
  await page.getByRole('button', { name: '儲存' }).click();
  await expect(page.getByText('已續約至 2027-12-31')).toBeVisible();
  await expect(page.getByRole('tab', { name: '租約', selected: true })).toBeVisible();
  expect(new URL(page.url()).searchParams.get('room')).toBe(room);
  expect(new URL(page.url()).searchParams.get('view')).toBe('all');
  await expect(page.getByText(/租約已於 2026-08-30 到期/)).toBeVisible();
});

test('renewal comparison pending and missing fields', async ({ page, api, shot }) => {
  api(answers('normal'));
  await page.goto(path);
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

test('dirty renewal redirects on 401 without a leave prompt', async ({ page, api }) => {
  api({
    ...answers('normal'),
    ['POST /api/v1/leases/' + leaseId + '/renew']: problem(
      401,
      '登入過期',
      'platform.unauthenticated',
    ),
  });
  await page.goto(path);
  await page.locator('#monthlyRent').fill('6000');
  page.on('dialog', (dialog) => dialog.dismiss());
  await page.getByRole('button', { name: '儲存' }).click();
  await expect(page).toHaveURL(/\/login$/);
});
