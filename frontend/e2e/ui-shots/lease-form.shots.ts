import { adminMe, loggedIn, problem } from './fixtures';
import { customer, beforeStart, leaseData, roomId, result } from './lease-data';
import { expect, test, type ApiMap } from './harness';

const me = { ...adminMe, allowedActions: ['leasing.lease.create'] };
const session = { ...loggedIn, 'GET /api/v1/me': { json: me } };
function answers(key: string): ApiMap {
  const { room, property, rows } = leaseData(key);
  const url = 'GET /api/v1/rooms/' + roomId;
  return {
    ...session,
    [url]: key === 'unknown' ? problem(404, '找不到此房間', 'not_found') : { json: room },
    ['GET /api/v1/properties/' + room.propertyId]: { json: property },
    'GET /api/v1/workbench-rows': (query) => {
      expect(query.get('roomId')).toBe(roomId);
      return { json: rows };
    },
    [url + '/rent-periods']: (query) => {
      if (key === 'loading') return 'pending';
      if (key === 'failure') return problem(500, '系統發生錯誤', 'internal');
      const start = query.get('startDate')!;
      if (query.get('cycle') === 'annual') return { json: result(1, 60500, start, false, true) };
      switch (query.get('endDate')) {
        case '2026-12-26':
          return problem(422, beforeStart.message, beforeStart.code, [beforeStart]);
        case '2027-01-27':
          return { json: result(2, 5993, start, true) };
        case '2029-12-26':
          return { json: result(36, 208800, start) };
        default:
          return { json: result(12, 69600, start) };
      }
    },
  };
}
const path = '/workbench/leases/new';
test.use({ timezoneId: 'America/Los_Angeles' });

for (const width of [1200, 1280, 1920]) {
  for (const [state, room, end, expected] of [
    ['normal', '1', '', '共 12 期'],
    ['partial', '1', '2027-01-27', '不滿一期'],
    ['occupied', '3', '', '最後一份租約：王小明，至 2027-12-26'],
    ['invalid', '1', '2026-12-26', '到期日不可早於起租日'],
    ['long', '2', '2029-12-26', '共 36 期'],
    ['failure', 'failure', '', '系統發生錯誤'],
  ]) {
    if (width === 1200 && state !== 'normal') continue;
    test(`lease ${state} ${width}`, async ({ page, api, shot }) => {
      api(answers(room));
      await page.setViewportSize({ width, height: 720 });
      await page.clock.setFixedTime(new Date('2026-12-26T16:30:00Z'));
      await page.goto(path + '?room=' + roomId);
      const preview = page.locator('app-grid-item').last();
      if (end) {
        const input = page.locator('#endDate');
        await input.fill(end);
        await input.press('Enter');
        await page.locator('h1').click();
      }
      await expect(page.getByText(expected, { exact: false }).first()).toBeVisible();
      await expect(preview.getByRole('status')).toHaveCount(0);
      if (state === 'normal') {
        await expect(preview.locator('strong')).toHaveText(['共 12 期', '$69,600', '期別', '應繳']);
        await expect(page.locator('#startDate')).toHaveValue('2026-12-27');
        await expect(preview).toContainText('2026-12-27至 2027-01-26');
        await expect(preview).toContainText('$69,600');
      }
      const frame = await page.locator('app-page-frame').boundingBox();
      expect(frame?.width).toBe(Math.min(width - 248, 1048));
      expect(await preview.evaluate((el) => el.scrollWidth <= el.clientWidth)).toBe(true);
      await shot(`lease-${state}-${width}`);
    });
  }
}

for (const [room, reason] of [
  ['', '請先從工作台選擇房間'],
  ['unknown', '找不到此房間'],
  ['4', '此房間已停用，不能新增租約'],
  ['5', '此物業已結束代管，不能新增租約'],
  ['6', '此房間尚無繳法定價，請先編輯房間'],
  ['forbidden', '您沒有檢視此頁的權限'],
  ['loading', '載入中'],
]) {
  test('lease ' + reason, async ({ page, api, shot }) => {
    api(room === 'forbidden' ? loggedIn : answers(room));
    await page.goto(room ? path + '?room=' + roomId : path);
    if (room === 'loading')
      await expect(page.locator('app-grid-item [role="status"]')).toBeVisible();
    await expect(page.getByText(reason, { exact: true })).toBeVisible();
    if (room !== 'loading') await expect(page.locator('app-page-frame form')).toHaveCount(0);
    if (!['loading', 'forbidden'].includes(room))
      await expect(page.getByText('返回工作台')).toHaveAttribute(
        'href',
        room ? '/workbench?room=' + roomId : '/workbench',
      );
    if (room === '6')
      await expect(page.getByRole('link', { name: '編輯房間' })).toHaveAttribute(
        'href',
        '/workbench/rooms/' + roomId + '/edit',
      );
    await shot('lease-' + (room || 'missing'));
  });
}

test('lease calendar dates survive edits outside Taipei and leaving needs no confirmation', async ({
  page,
  api,
  shot,
}) => {
  api(answers('1'));
  await page.goto(path + '?room=' + roomId);
  const start = page.locator('#startDate');
  await start.fill('2027-02-28');
  await start.press('Enter');
  await expect(page.locator('#endDate')).toHaveValue('2028-02-27');
  const preview = page.locator('app-grid-item').last();
  await expect(preview).toContainText('2027-02-28至 2027-03-27');
  await page.getByText('年繳', { exact: true }).click();
  await expect(preview).toContainText('共 1 期');
  await expect(preview).toContainText('$60,500');
  await page.locator('#monthlyRent').fill('');
  await expect(preview).toContainText('填妥租期與月租金後顯示');
  await shot('lease-incomplete');
  await page.getByText('返回清單').click();
  await expect(page).toHaveURL('https://stds.test/workbench?room=' + roomId);
});

for (const width of [1280, 1920]) {
  for (const state of ['received', 'zero']) {
    test(`lease deposit ${state} ${width}`, async ({ page, api, shot }) => {
      api(answers('1'));
      await page.setViewportSize({ width, height: 720 });
      await page.clock.setFixedTime(new Date('2026-12-26T16:30:00Z'));
      await page.goto(path + '?room=' + roomId);
      await expect(page.getByText('共 12 期')).toBeVisible();
      const amount = page.locator('[id="deposit.amount"]');
      await expect(amount).toHaveValue('11600');
      if (state === 'zero') {
        await amount.fill('0');
        await amount.blur();
        await expect(page.getByText('押金狀態')).toHaveCount(0);
      } else {
        await expect(page.locator('[id="deposit.receipt.receivedDate"]')).toHaveValue('2026-12-27');
        await expect(
          page.locator('[nz-radio]').filter({ hasText: '已收' }).locator('input'),
        ).toBeChecked();
      }
      await page.getByRole('button', { name: '儲存' }).scrollIntoViewIfNeeded();
      await shot(`lease-deposit-${state}-${width}`);
    });
  }
}

for (const width of [1280, 1920]) {
  for (const state of ['selected', 'missing']) {
    test(`lease customer ${state} ${width}`, async ({ page, api, shot }) => {
      const party =
        state === 'selected'
          ? customer
          : { ...customer, phones: [], identityType: undefined, identityDisplay: undefined };
      api({
        ...answers('1'),
        'GET /api/v1/parties': { json: { items: [party], total: 1, page: 1, pageSize: 20 } },
        ['GET /api/v1/parties/' + party.id]: { json: party },
      });
      await page.setViewportSize({ width, height: 720 });
      await page.clock.setFixedTime(new Date('2026-12-26T16:30:00Z'));
      await page.goto(path + '?room=' + roomId);
      await expect(page.getByText('共 12 期')).toBeVisible();
      await page.getByText('既有客戶', { exact: true }).click();
      await page.locator('#customerId').click();
      await page.locator('#customerId').fill('林');
      await page.getByText(customer.name, { exact: true }).click();
      const field = page.locator('app-customer-field');
      await expect(field).toContainText(
        state === 'selected' ? 'A12*****89' : '此客戶沒有電話與證號',
      );
      await page.getByRole('button', { name: '儲存' }).scrollIntoViewIfNeeded();
      await expect(page.locator('.ant-select-dropdown:visible')).toHaveCount(0);
      await shot(`lease-customer-${state}-${width}`);
    });
  }
}

for (const width of [1280, 1920]) {
  for (const [state, field, code, message] of [
    ['overlap', 'startDate', 'leasing.lease_period_overlap', '此房間在這段期間已有租約'],
    [
      'repriced',
      'billingHalfMonths',
      'leasing.lease_billing_months_changed',
      '此房間的計費月數已變更，請重新確認租金',
    ],
  ]) {
    test(`lease save ${state} ${width}`, async ({ page, api, shot }) => {
      const { room } = leaseData('1');
      const url = 'GET /api/v1/rooms/' + roomId;
      let refreshed = false;
      api({
        ...answers('1'),
        [url]: () => ({
          json: {
            ...room,
            rents: [
              {
                ...room.rents[0],
                ...(refreshed ? { billingHalfMonths: 24, amountDue: 66000 } : {}),
              },
            ],
          },
        }),
        [url + '/rent-periods']: () => {
          const preview = result(1, refreshed ? 66000 : 60500, undefined, false, true);
          preview.periods[0].amountDue = preview.totalAmount;
          preview.billingHalfMonths = refreshed ? 24 : 22;
          return { json: preview };
        },
        'GET /api/v1/parties': { json: { items: [customer], total: 1, page: 1, pageSize: 20 } },
        ['GET /api/v1/parties/' + customer.id]: { json: customer },
        'POST /api/v1/leases': () => {
          refreshed = state === 'repriced';
          return problem(409, message, code, [{ field, code, message }]);
        },
      });
      await page.setViewportSize({ width, height: 720 });
      await page.clock.setFixedTime(new Date('2026-12-26T16:30:00Z'));
      await page.goto(path + '?room=' + roomId);
      await expect(page.getByText('共 1 期')).toBeVisible();
      await page.getByText('既有客戶', { exact: true }).click();
      await page.locator('#startDate').focus();
      const tenant = page.locator('#customerId');
      for (
        let i = 0;
        i < 15 && !(await tenant.evaluate((el) => el === document.activeElement));
        i++
      )
        await page.keyboard.press('Tab');
      await expect(tenant).toBeFocused();
      await page.keyboard.press('ArrowDown');
      await page.keyboard.insertText('林');
      await expect(page.getByText(customer.name, { exact: true })).toBeVisible();
      await page.keyboard.press('Enter');
      await expect(page.locator('app-customer-field')).toContainText('A12*****89');
      await page.keyboard.press('Tab');
      await expect(page.getByRole('button', { name: '儲存' })).toBeFocused();
      const submitted = page.waitForRequest('**/api/v1/leases');
      await page.keyboard.press('Enter');
      expect((await submitted).method()).toBe('POST');
      await expect(page.getByText(message, { exact: true })).toBeVisible();
      if (state === 'repriced') {
        await expect(page.getByText('每期收 12 個月租金')).toBeVisible();
        await expect(page.locator('app-rent-preview-panel')).toContainText('$66,000');
      } else await expect(page.locator('#startDate')).toBeFocused();
      await shot(`lease-${state}-${width}`);
    });
  }
}

for (const width of [1280, 1920]) {
  for (const state of ['person', 'company', 'errors']) {
    test(`lease new tenant ${state} ${width}`, async ({ page, api, shot }) => {
      api(answers('1'));
      await page.setViewportSize({ width, height: 1280 });
      await page.clock.setFixedTime(new Date('2026-12-26T16:30:00Z'));
      await page.goto(path + '?room=' + roomId);
      await expect(page.getByText('共 12 期')).toBeVisible();
      if (state === 'errors') {
        await page.locator('#phones-0').fill('---');
        await page.getByRole('button', { name: '儲存' }).click();
        await expect(page.getByText('請填寫證號')).toBeVisible();
        await expect(page.getByText('電話格式不正確')).toBeVisible();
      } else if (state === 'company') {
        await page.getByText('公司', { exact: true }).click();
        await page.locator('#name').fill('和安室內設計有限公司');
        await page.locator('#phones-0').fill('02-2345-6789#32');
        await expect(page.getByText('統一編號', { exact: true })).toBeVisible();
      } else {
        await page.locator('#name').fill('陳明文');
        await page.locator('#phones-0').fill('0912-345-678');
        await page.locator('#occupation').fill('工程師');
        await expect(page.locator('#birthDate')).toBeVisible();
      }
      await page.locator('app-tenant-fields').evaluate((el) => el.scrollIntoView());
      await shot(`lease-new-tenant-${state}-${width}`);
    });
  }
}

for (const width of [1280, 1920]) {
  test(`lease identity match ${width}`, async ({ page, api, shot }) => {
    api({
      ...answers('1'),
      'POST /api/v1/parties/find-by-identity': { json: customer },
    });
    await page.setViewportSize({ width, height: 1280 });
    await page.clock.setFixedTime(new Date('2026-12-26T16:30:00Z'));
    await page.goto(path + '?room=' + roomId);
    await expect(page.getByText('共 12 期')).toBeVisible();
    await page.locator('#name').fill(customer.name);
    await page.locator('#identityNumber').fill('A123456789');
    await page.keyboard.press('Tab');
    await expect(page.getByRole('button', { name: '選用此客戶' })).toBeVisible();
    await page.locator('app-tenant-fields').evaluate((el) => el.scrollIntoView());
    await shot(`lease-identity-match-${width}`);
  });
}
