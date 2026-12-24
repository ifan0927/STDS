import { adminMe, loggedIn } from './fixtures';
import { expect, test } from './harness';

const url = '/properties?walkthrough=1';
const reason = '此物業仍有房間，無法刪除。';
const admin = {
  ...loggedIn,
  'GET /api/v1/me': {
    json: {
      ...adminMe,
      allowedActions: [...adminMe.allowedActions, 'leasing.property.list', 'leasing.party.delete'],
    },
  },
};

for (const width of [1280, 1440]) {
  test(`leasing staff at ${width}`, async ({ page, api, shot }) => {
    await page.setViewportSize({ width, height: 720 });
    api({
      ...loggedIn,
      'GET /api/v1/me': {
        json: {
          ...adminMe,
          roles: ['leasing_staff'],
          displayName: '陳租賃',
          allowedActions: ['leasing.property.list'],
        },
      },
    });
    await page.goto(url);
    await expect(page.locator('tr').filter({ hasText: '光明透天' }).locator('button')).toHaveText([
      '編輯',
      '結束代管',
    ]);
    await expect(page.getByText('刪除', { exact: true })).toHaveCount(0);
    await expect(page.getByText(reason)).toHaveCount(0);
    await shot(`property-staff-${width}`);
  });

  test(`property walkthrough at ${width}`, async ({ page, api, shot }) => {
    await page.setViewportSize({ width, height: 720 });
    api(admin);
    await page.goto(url);
    const row = (name: string) => page.locator('tbody tr').filter({ hasText: name });
    const target = row('幸福大樓');
    await expect(target.locator('button')).toHaveText(['編輯', '結束代管', '刪除']);
    await expect(page.locator('.ant-spin-spinning, .ant-spin-blur')).toHaveCount(0);
    const widths = await page
      .locator('th')
      .evaluateAll((headers) => headers.map((h) => h.getBoundingClientRect().width));
    expect(widths).toEqual([320, width - 1106, 176, 112, 200]);
    const fits = await page.locator('app-row-actions').evaluateAll((groups) =>
      groups.every((group) => {
        const buttons = Array.from(group.querySelectorAll('button'));
        const first = buttons[0].getBoundingClientRect();
        return (
          buttons.length === 3 &&
          buttons.every((button) => {
            const box = button.getBoundingClientRect();
            return (
              box.top === first.top &&
              box.right <= group.getBoundingClientRect().right &&
              button.scrollWidth <= button.clientWidth
            );
          })
        );
      }),
    );
    expect(fits).toBe(true);
    await shot(`property-admin-${width}`);
    const dialog = page.getByRole('dialog');
    for (const [verb, consequence, state] of [
      ['結束代管', '結束後不能再新增房間，之後可以恢復代管。', 'end'],
      ['恢復代管', '恢復後可以再新增房間。', 'resume'],
      ['刪除', '刪除後無法復原。', 'delete'],
    ]) {
      await target.getByText(verb, { exact: true }).click();
      await expect(dialog).toHaveAccessibleName(`確定要${verb} 幸福大樓 嗎？`);
      await expect(dialog.getByText(consequence)).toBeVisible();
      await shot(`property-confirm-${state}-${width}`);
      await dialog.getByText(verb, { exact: true }).click();
      await expect(dialog).toBeHidden();
      await expect(page.getByText(`已${verb} 幸福大樓`, { exact: true })).toBeVisible();
      if (state === 'delete') await expect(target).toHaveCount(0);
      else {
        await expect(target.locator('nz-tag')).toHaveText(
          state === 'end' ? '已結束代管' : '代管中',
        );
        await expect(target.locator('button')).toHaveText([
          '編輯',
          state === 'end' ? '恢復代管' : '結束代管',
          '刪除',
        ]);
      }
      await expect(page.locator('.ant-message-notice')).toHaveCount(0);
    }
    const blocked = row('光明透天');
    const button = blocked.getByRole('button', { name: '刪除' });
    await expect(button).toBeDisabled();
    await button.hover();
    const tip = page.locator('.ant-tooltip-inner');
    await expect(tip).toHaveText(reason);
    await shot(`property-blocked-${width}`);
    await page.mouse.move(0, 0);
    await expect(tip).toBeHidden();
    await blocked.getByRole('button', { name: '結束代管' }).focus();
    await page.keyboard.press('Tab');
    await expect(button).toBeFocused();
    await expect(tip).toHaveText(reason);
    await page.keyboard.press('Escape');
    await expect(tip).toBeHidden();
    await page.reload();
    await expect(target).toBeVisible();
    const before = await page.locator('tbody').innerText();
    await row('山景大樓').getByText('結束代管').click();
    await dialog.getByText('結束代管', { exact: true }).click();
    await expect(dialog).toBeHidden();
    await expect(page.getByText('無法結束代管，請稍後再試。')).toBeVisible();
    expect(await page.locator('tbody').innerText()).toBe(before);
    await shot(`property-failure-${width}`);
  });
}

test('keeps filter and sort when deleting the last row on page two', async ({ page, api }) => {
  api(admin);
  await page.goto(url + '&status=managed&page=2');
  const rows = page.locator('tbody tr');
  await expect(rows).toHaveCount(1);
  await rows.getByText('刪除').click();
  await page.getByRole('dialog').getByText('刪除', { exact: true }).click();
  await expect(page).toHaveURL(url + '&status=managed');
  await expect(rows).toHaveCount(20);
  await expect(page.locator('tbody nz-tag')).toHaveText(Array(20).fill('代管中'));
});
