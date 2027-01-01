import { addDeposit, collectionLease } from './collection-data';
import { activeLeasePath, adminMe, loggedIn, problem, tabReplies } from './fixtures';
import { expect, test } from './harness';

const me = {
  ...adminMe,
  allowedActions: ['leasing.room.list', 'leasing.lease.view', 'leasing.lease.create'],
};
const cases = [
  ['three', '今日到期'],
  ['partial', '已收 $5,000'],
  ['before-start', '押金'],
  ['deposit', '押金'],
  ['errors', '今日到期'],
  ['paid', '此租約沒有未收款項'],
  ['vacant', '此房間目前沒有租約'],
] as const;

for (const width of [1280, 1920]) {
  for (const [name, waitFor] of cases) {
    test(`collection ${name} at ${width}`, async ({ page, api, shot }) => {
      const lease = collectionLease();
      if (name === 'deposit' || name === 'before-start') {
        lease.charges.forEach((item, i) => {
          item.status = name === 'deposit' && i === 0 ? 'due_today' : 'upcoming';
          item.overdueDays = 0;
        });
        addDeposit(lease);
      }
      if (name === 'partial') {
        lease.charges[0].receivedAmount = 5000;
        lease.charges[0].outstandingAmount = 800;
      }
      if (name === 'paid') {
        for (const item of lease.charges) {
          item.status = 'paid';
          item.overdueDays = 0;
          item.receivedAmount = item.amountDue;
          item.outstandingAmount = 0;
        }
      }
      api({
        ...loggedIn,
        ...tabReplies,
        'GET /api/v1/me': { json: me },
        [activeLeasePath]: { json: lease },
      });
      await page.clock.setFixedTime(
        name === 'before-start'
          ? new Date('2026-01-09T04:00:00Z')
          : new Date((name === 'deposit' ? lease.startDate : '2026-03-10') + 'T04:00:00Z'),
      );
      await page.setViewportSize({ width, height: 960 });
      await page.goto('/workbench');
      const room = name === 'vacant' ? 'A10' : 'A05';
      await page.getByRole('option').filter({ hasText: room }).click();
      const panel = page.locator('app-grid-item:last-child > app-panel').first();
      await expect(panel.getByText(waitFor)).toBeVisible();
      if (name === 'partial') {
        await panel.locator('#amount-0').fill('700');
        await panel.getByLabel('以此金額結清').check();
        await expect(panel.getByText('尚差 $100')).toBeVisible();
      }
      if (name === 'errors') {
        const errors = [
          ['#amount-0', '', '請填寫金額'],
          ['#amount-1', '0', '金額須為大於 0 的整數'],
          ['#amount-2', '6000', '最多可收 $5,800，超出的 $200 請另記於下一期'],
          ['#received', '2099-01-01', '收款日期不可晚於今天'],
        ];
        for (const [selector, value] of errors) await panel.locator(selector).fill(value);
        await panel.getByRole('button', { name: /確認收款/ }).click();
        for (const [, , message] of errors) {
          await expect(panel.getByText(message)).toBeVisible();
        }
      }
      await expect(page.locator('.ant-spin-spinning')).toHaveCount(0);
      if (name !== 'paid' && name !== 'vacant') {
        const metrics = await panel.locator('app-collection-fields').evaluate((fields) => {
          const box = (selector: string) => fields.querySelector(selector)!.getBoundingClientRect();
          const mid = (rect: DOMRect) => rect.top + rect.height / 2;
          const label = document.createRange();
          label.selectNodeContents(fields.querySelector('label[for="received"]')!);
          const gap = (selector: string) => {
            const input = fields.querySelector(selector)!;
            const text = input.nextSibling!;
            const range = document.createRange();
            range.setStart(text, text.textContent!.search(/\S/));
            range.setEndAfter(text);
            return range.getBoundingClientRect().left - input.getBoundingClientRect().right;
          };
          return {
            offset: mid(label.getBoundingClientRect()) - mid(box('#received')),
            tableWidth: box('table').width,
            panelWidth: fields.closest('.ant-card-body')!.getBoundingClientRect().width,
            itemGap: gap('#select-charge'),
            settleGap: fields.querySelector('app-collection-amount [type=checkbox]')
              ? gap('app-collection-amount [type=checkbox]')
              : null,
          };
        });
        console.log(name, width, metrics);
        expect(Math.abs(metrics.offset)).toBeLessThanOrEqual(1);
        expect(metrics.tableWidth).toBeCloseTo(metrics.panelWidth - 48, 0);
        if (name === 'partial') {
          expect(metrics.itemGap).toBeGreaterThan(0);
          expect(metrics.settleGap).toBe(metrics.itemGap);
        }
      }
      await shot(`collection-${name}-${width}`, { fullPage: true });
    });
  }
}

for (const width of [1280, 1920]) {
  for (const [state, selector] of [
    ['success', 'text=已收 A05 陳小華 $11,600，尚有租金 $5,800 未收'],
    ['saving', '.ant-btn-loading'],
    ['refused', '.ant-alert-error'],
    ['refused-error', 'text="畫面更新失敗。"'],
    ['refreshing', '.ant-alert-success'],
    ['reloading', '.ant-btn-loading'],
    ['unknown', '.ant-alert-warning'],
    ['reload-error', 'text=已收款，但畫面更新失敗。'],
    ['verify-error', 'text=重新讀取失敗，請再試一次。'],
  ]) {
    test(`collection ${state} at ${width}`, async ({ page, api, shot }) => {
      const lease = collectionLease();
      const message = '金額超過未收金額，請重新確認';
      const code = 'leasing.receipt_exceeds_outstanding';
      let submitted = false;
      const paid = lease.charges.slice(0, 2);
      api({
        ...loggedIn,
        ...tabReplies,
        'GET /api/v1/me': { json: me },
        [activeLeasePath]: () => {
          if (submitted && (state === 'reloading' || state === 'refreshing')) return 'pending';
          if (submitted && state.endsWith('-error'))
            return problem(500, '無法讀取租約', 'internal');
          return { json: lease };
        },
        ['POST /api/v1/leases/' + lease.id + '/receipts']: () => {
          submitted = true;
          if (state === 'saving') return 'pending';
          if (state.startsWith('refused')) {
            const charge = lease.charges[0];
            charge.receivedAmount = 2000;
            charge.outstandingAmount = 3800;
            return problem(409, message, code, [{ field: 'items[0].amount', code, message }]);
          }
          if (state === 'unknown' || state === 'verify-error' || state === 'reloading')
            return problem(500, '系統暫時無法處理您的要求，請稍後再試。', 'internal');
          const receipts = paid.map((charge, index) => {
            charge.status = 'paid';
            charge.overdueDays = 0;
            charge.receivedAmount = charge.amountDue;
            charge.outstandingAmount = 0;
            return { id: String(index), chargeId: charge.id, amount: charge.amountDue };
          });
          return { status: 201, json: { receipts, allowedActions: [] } };
        },
      });
      await page.clock.setFixedTime(new Date('2026-03-10T04:00:00Z'));
      await page.setViewportSize({ width, height: 960 });
      await page.goto('/workbench');
      await page.getByRole('option').filter({ hasText: 'A05' }).click();
      const panel = page.locator('app-collection-panel');
      await panel.locator('#charge-2').uncheck();
      await panel.getByRole('button', { name: '確認收款 $11,600' }).click();
      if (state === 'verify-error' || state === 'reloading')
        await panel.getByText('重新讀取確認').click();
      await expect(panel.locator(selector)).toBeVisible();
      await expect(page.locator('.ant-spin-spinning')).toHaveCount(0);
      if (state.startsWith('refused')) {
        await expect(panel.getByText(message, { exact: true })).toHaveCount(1);
        await expect(panel.locator('nz-alert:has(+ form)')).toHaveText(message);
        if (state === 'refused') {
          await expect(panel.locator('#amount-0')).toHaveValue('5800');
          await expect(panel.getByText(/最多可收 \$3,800/)).toBeVisible();
        }
      }
      if (state === 'refreshing') {
        await expect(panel.locator('nz-alert')).toHaveText('已收 A05 陳小華 $11,600');
        await expect(panel.locator('[type=submit]')).toBeDisabled();
      }
      const form = await panel.locator('form').boundingBox();
      if (state !== 'saving') {
        const alert = await panel.locator('nz-alert').last().boundingBox();
        if (state === 'refused-error') {
          const warning = await panel.locator('nz-alert').first().boundingBox();
          expect(alert!.y - warning!.y - warning!.height).toBe(16);
        }
        expect(form!.y - alert!.y - alert!.height).toBe(16);
      } else {
        expect((await panel.locator('[type=submit]').boundingBox())!.x).toBe(form!.x);
      }
      await shot(`collection-${state}-${width}`, { fullPage: true });
      if (state === 'unknown' || state === 'saving') {
        await page.getByRole('option').filter({ hasText: 'A06' }).click();
        const warning = state === 'unknown' ? '請先確認這筆是否已儲存' : '正在儲存，請稍候';
        await expect(page.getByText(warning, { exact: true })).toBeVisible();
        await shot(`collection-blocked-${state}-${width}`);
      }
    });
  }
}

test('collection duplicate at 1280', async ({ page, api, shot }) => {
  const lease = collectionLease();
  const code = 'leasing.receipt_possible_duplicate';
  const message = '已有相同日期、金額與方式的收款，請確認是否重複';
  api({
    ...loggedIn,
    ...tabReplies,
    'GET /api/v1/me': { json: me },
    [activeLeasePath]: { json: lease },
    ['POST /api/v1/leases/' + lease.id + '/receipts']: () => {
      const charge = lease.charges[3];
      charge.receivedAmount = 5800;
      charge.outstandingAmount = 0;
      charge.status = 'paid';
      lease.receipts.push({
        id: '0193f0a0-0000-7000-8000-000000000125',
        chargeId: charge.id,
        kind: charge.kind,
        cycle: charge.cycle,
        startDate: charge.startDate,
        endDate: charge.endDate,
        amount: 5800,
        method: 'transfer',
        receivedDate: '2026-03-10',
        handlerName: '林雅琪',
        recordedAt: '2026-03-10T01:00:00Z',
        isSettlement: false,
        allowedActions: [],
      });
      return problem(409, message, code, [{ field: 'items[0].amount', code, message }]);
    },
  });
  await page.clock.setFixedTime(new Date('2026-03-10T04:00:00Z'));
  await page.setViewportSize({ width: 1280, height: 720 });
  await page.goto('/workbench');
  await page.getByRole('option').filter({ hasText: 'A05' }).click();
  await page.getByRole('button', { name: '確認收款 $17,400' }).click();
  const dialog = page.getByRole('dialog', { name: '可能重複收款，仍要記錄嗎？' });
  await expect(dialog).toContainText('匯款 $5,800（林雅琪 登記）');
  await expect(page.locator('.ant-spin-spinning')).toHaveCount(0);
  const modal = dialog.locator('.ant-modal-content');
  await expect(modal).toHaveCSS('width', '416px');
  await expect.poll(async () => (await modal.boundingBox())!.x).toBe(432);
  const cancel = await dialog.getByRole('button', { name: '取消' }).boundingBox();
  const save = await dialog.getByRole('button', { name: '仍要記錄' }).boundingBox();
  expect(cancel!.y).toBe(save!.y);
  await shot('collection-duplicate-1280');
});
