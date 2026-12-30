import { expect, test } from './harness';

for (const [state, selector] of [
  ['ready', '#note'],
  ['saving', '.ant-btn-loading'],
  ['field', '[role="alert"]'],
  ['form', '.ant-alert-error'],
  ['reloading', '.ant-btn-loading'],
  ['reload-error', 'text=重新讀取失敗，請再試一次。'],
  ['unknown', '.ant-alert-warning'],
]) {
  test(`panel form ${state}`, async ({ page, api, shot }) => {
    api({});
    await page.goto('/panel-form-test?failure=' + state);
    const input = page.locator('#note');
    const save = page.getByRole('button', { name: '確認新增 $17,250' });
    await input.fill('週三下午聯絡');
    if (state !== 'ready') await save.click();
    if (state.startsWith('reload')) await page.getByText('重新讀取確認').click();
    await expect(page.locator(selector)).toBeVisible();
    const field = await input.boundingBox();
    expect(field?.width).toBe(640);
    if (state === 'unknown' || state === 'form' || state.startsWith('reload')) {
      const alert = await page.locator('nz-alert').boundingBox();
      const form = await page.locator('form').boundingBox();
      expect(form!.y - alert!.y - alert!.height).toBe(16);
    } else {
      expect((await save.boundingBox())?.x).toBe(field?.x);
    }
    await shot(`panel-form-${state}`);
  });
}
