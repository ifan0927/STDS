import { adminMe, loggedIn, problem, tabReplies } from './fixtures';
import { expect, test, type ApiMap } from './harness';
import { action, adjustmentData, outdated, today, withoutPeriods } from './adjust-rent-data';
import { id, action as renew } from './renewal-data';
import type { LeaseDetails } from '../../src/app/api/generated/client/model';

const session = {
  ...loggedIn,
  'GET /api/v1/me': {
    json: {
      ...adminMe,
      allowedActions: ['leasing.room.list', 'leasing.lease.view', action, renew],
    },
  },
};
const path = '/workbench/leases/' + id + '/adjust-rent';
const url = '/api/v1/leases/' + id;
function answers(state: string): ApiMap {
  const { lease, preview } = adjustmentData(state === 'mixed');
  let blocked = false;
  return {
    ...session,
    ['GET ' + url]: () => {
      if (state === 'none') return { json: withoutPeriods('沒有未收款的期別可供調整') };
      if (state === 'missing') return problem(404, '找不到此租約', 'leasing.lease_not_found');
      if (state === 'error') return problem(500, '無法讀取租約', 'platform.internal');
      if (state === 'loading') return 'pending';
      if (blocked) lease.charges[6].allowedActions = [];
      return { json: lease };
    },
    ['GET ' + url + '/rent-adjustment-preview']: (query) => {
      if (state === 'pending') return 'pending';
      if (state === 'failure') return problem(500, '無法讀取對照', 'platform.internal');
      if (blocked) {
        const message = '此期別已有收款或已變更，請重新選擇';
        const code = 'leasing.rent_period_unavailable';
        return problem(409, message, code, [{ field: 'fromChargeId', message, code }]);
      }
      const rent = Number(query.get('monthlyRent'));
      if (rent === 5800) {
        const message = '月租金沒有變更';
        const code = 'leasing.lease_rent_unchanged';
        return problem(422, message, code, [{ field: 'monthlyRent', message, code }]);
      }
      return { json: preview(rent) };
    },
    ['POST ' + url + '/adjust-rent']: () => {
      if (state === 'unknown') return problem(500, '無法確認', 'platform.internal');
      blocked = true;
      return problem(409, outdated, 'leasing.lease_change_outdated');
    },
  };
}

for (const width of [1280, 1920]) {
  for (const state of ['normal', 'mixed']) {
    test('adjust rent ' + state + ' ' + width, async ({ page, api, shot }) => {
      api(answers(state));
      await page.clock.setFixedTime(new Date(today));
      await page.setViewportSize({ width, height: 720 });
      await page.goto(path);
      await page.locator('#monthlyRent').fill('6000');
      await expect(page.getByRole('button', { name: '儲存' })).toBeEnabled();
      await expect(page.getByText('2026-07-01 至 2026-07-31')).toBeVisible();
      const panel = page.locator('app-rent-comparison-panel');
      await expect(panel.getByText('變更後合計')).toBeInViewport({ ratio: 1 });
      if (state === 'mixed') {
        await expect(panel.getByText('手動調整過，予以保留')).toBeVisible();
        await expect(panel.getByText('其後有 2 期已收款，維持不變')).toBeInViewport({ ratio: 1 });
      }
      const layout = await page.evaluate(() => {
        const box = (selector: string) => document.querySelector(selector)!.getBoundingClientRect();
        const left = box('app-form-page app-panel');
        const right = box('app-rent-comparison-panel app-panel');
        const header = box('app-page-frame .header');
        return {
          gap: right.left - box('app-grid-item').right,
          formWidth: left.width,
          columnWidth: box('app-grid-item').width,
          offset: left.left - header.left,
          width: header.width,
          overflow: document.documentElement.scrollWidth - innerWidth,
          fits: box('#monthlyRent').width <= 640,
          aligned: [...document.querySelectorAll('tr > :nth-child(n+2)')].every(
            (cell) => getComputedStyle(cell).textAlign === 'right',
          ),
        };
      });
      expect(layout).toMatchObject({ gap: 24, offset: 0, overflow: 0, fits: true, aligned: true });
      expect(layout.formWidth).toBe(Math.min(690, layout.columnWidth));
      expect(layout.width).toBeLessThanOrEqual(1048);
      await shot('adjust-rent-' + state + '-' + width);
    });
  }
}

for (const [state, selector] of [
  ['loading', '.ant-spin-spinning'],
  ['error', 'text=無法讀取租約'],
  ['missing', 'text=找不到此租約'],
  ['forbidden', 'text=您沒有檢視此頁的權限'],
  ['failure', 'text=無法讀取對照'],
  ['pending', 'app-rent-comparison-panel [role=status]'],
  ['empty', 'text=填妥後顯示'],
  ['unchanged', 'app-rent-comparison-panel nz-alert:has-text("月租金沒有變更")'],
  ['none', 'form nz-alert:has-text("沒有未收款的期別可供調整")'],
  ['blocked', 'text=此期別已有收款或已變更，請重新選擇'],
  ['unknown', 'text=租約可能已變更'],
]) {
  test('adjust rent ' + state, async ({ page, api, shot }) => {
    api(
      state === 'forbidden'
        ? { ...loggedIn, 'GET /api/v1/me': { json: { ...adminMe, allowedActions: [] } } }
        : answers(state),
    );
    await page.clock.setFixedTime(new Date(today));
    await page.goto(path);
    if (state === 'empty') await page.locator('#monthlyRent').clear();
    if (['blocked', 'unknown'].includes(state)) {
      await page.locator('#monthlyRent').fill('6000');
      await page.getByRole('button', { name: '儲存' }).click();
    }
    await expect(page.locator(selector).first()).toBeVisible();
    await shot('adjust-rent-' + state);
  });
}

for (const blocked of [false, true]) {
  test('adjust rent menu blocked=' + blocked, async ({ page, api, shot }) => {
    const key = 'GET /api/v1/leases/0193f0a0-0000-7000-8000-000000001027';
    const replies: ApiMap = tabReplies;
    const original = replies[key] as { json: LeaseDetails };
    const reason = '沒有未收款的期別可供調整';
    const lease = {
      ...original.json,
      allowedActions: blocked ? [renew] : [renew, action],
      blockedActions: blocked ? [{ action, reason }] : [],
    };
    api({ ...session, ...tabReplies, [key]: { json: lease } });
    await page.goto('/workbench?view=all');
    await page.getByRole('option').filter({ hasText: 'B01' }).click();
    await page.getByRole('button', { name: '租約操作' }).click();
    const items = page.locator('.ant-dropdown [role=menuitem]');
    await expect(items.first()).toHaveText('續約');
    await expect(items.nth(1)).toContainText('調整租金');
    await shot(blocked ? 'adjust-rent-menu-blocked' : 'adjust-rent-menu');
    if (blocked) {
      await expect(items.nth(1)).toContainText(reason);
      await expect(items.nth(1)).toHaveAttribute('aria-disabled', 'true');
    } else {
      await items.nth(1).click();
      await expect(page).toHaveURL(/\/workbench\/leases\/.+\/adjust-rent/);
      await expect(page.getByRole('link', { name: '返回工作台' })).toHaveAttribute(
        'href',
        /view=all/,
      );
    }
  });
}
