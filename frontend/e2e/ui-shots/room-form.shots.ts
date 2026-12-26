import { adminMe, loggedIn, problem } from './fixtures';
import { expect, test } from './harness';
import { properties } from './property-list-data';

const hill = properties[2];
const list = { items: [hill, properties[3]], total: 2, page: 1, pageSize: 100 };
const me = {
  ...adminMe,
  allowedActions: [...adminMe.allowedActions, 'leasing.room.list', 'leasing.property.list'],
};
const path = '/workbench/rooms/new';
const selected = '?property=' + hill.id;

for (const width of [1280, 1920]) {
  for (const [state, selector] of [
    ['loading', '.ant-spin-spinning'],
    ['error', '.ant-alert-error'],
    ['forbidden', '.ant-result-403'],
    ['new', 'app-rent-input'],
  ]) {
    test(`room form ${state} at ${width}`, async ({ page, api, shot }) => {
      await page.setViewportSize({ width, height: 1000 });
      api(
        state === 'forbidden'
          ? loggedIn
          : {
              ...loggedIn,
              'GET /api/v1/me': { json: me },
              'GET /api/v1/properties':
                state === 'loading'
                  ? 'pending'
                  : state === 'error'
                    ? problem(500, '無法載入物業清單，請稍後再試。', 'internal')
                    : { json: list },
            },
      );
      await page.goto(path);
      await expect(page.locator(selector).first()).toBeVisible();
      await expect(page).toHaveURL(path);
      await shot(`room-form-${state}-${width}`);
    });
  }
  test(`room walkthrough at ${width}`, async ({ page, api, shot }) => {
    await page.setViewportSize({ width, height: 1000 });
    api({ ...loggedIn, 'GET /api/v1/me': { json: me }, 'GET /api/v1/properties': { json: list } });
    await page.goto('/workbench' + selected);
    const rows = page.locator('app-selectable-list [role=option]');
    await expect(rows).toHaveCount(50);
    const add = page.locator('[pageActions]');
    await add.click();
    await expect(page).toHaveURL(path + selected);
    await expect(page.locator('nz-select').first()).toContainText(hill.displayName);
    await expect(page.locator('.ant-menu-item-selected')).toContainText('物業工作台');
    const capture = async (state: string) => {
      await expect(page.locator('.ant-message-notice')).toHaveCount(0);
      await page.evaluate(() => window.scrollTo(0, 0));
      await shot(`room-form-${state}-${width}`, { fullPage: true });
    };
    const dimensions = await page.evaluate(() => {
      const box = (selector: string) => document.querySelector(selector)!.getBoundingClientRect();
      const panel = box('app-form-page app-panel');
      const header = box('app-page-frame > .header');
      const content = box('nz-content');
      return {
        width: panel.width,
        header: header.width,
        centered: panel.left - content.left === content.right - panel.right,
        gutter: box('nz-select[formControlName=type]').left - box('#number').right,
        overflow: document.documentElement.scrollWidth - innerWidth,
      };
    });
    expect(dimensions).toEqual({
      width: 690,
      header: 690,
      centered: true,
      gutter: 24,
      overflow: 0,
    });
    await capture('property');
    const number = page.locator('#number');
    const rent = page.getByLabel('年繳月租金', { exact: true });
    const months = page.getByLabel('年繳計費月數', { exact: true });
    const save = page.getByRole('button', { name: '儲存' });
    async function fill(value: string, type: string) {
      await number.fill(value);
      await page.locator('nz-select').last().click();
      await page.locator('nz-option-item').getByText(type, { exact: true }).click();
      await rent.fill('8000');
    }
    const chosen = page.locator('app-selectable-list [aria-selected=true]');
    await fill('601', '套房');
    await save.click();
    await expect(chosen).toHaveText('601');
    await expect(chosen).toBeInViewport({ ratio: 1 });
    await add.click();
    await fill('101', '車位');
    await months.fill('11.5');
    await rent.fill('8001');
    await save.click();
    await expect(page.getByText('每期應繳要是整數元')).toBeVisible();
    await capture('fractional');
    await rent.fill('8000');
    await expect(page.getByText('$92,000')).toBeVisible();
    await save.click();
    await expect(page.getByText('這個物業已有相同房號')).toBeVisible();
    await capture('field-errors');
    await number.fill('車位3');
    await save.click();
    await expect(chosen).toHaveText('車位3');
    await expect(page.getByText('$92,000')).toBeVisible();
    await page.locator('nz-select').click();
    await page.locator('nz-option-item').getByText('全部物業').click();
    await expect(page).toHaveURL('/workbench');
    await add.click();
    await page.locator('nz-select').first().click();
    await page.locator('nz-option-item').getByText(hill.displayName).click();
    await fill('失聯', '套房');
    await save.click();
    await expect(page.locator('.ant-alert-warning')).toBeVisible();
    await capture('outcome-unknown');
    await page.locator('.ant-alert button').click();
    await expect(chosen).toHaveText('失聯');
    await expect(page).toHaveURL(/\/workbench\?room=/);
    await expect(rows).toHaveCount(53);
    await page.reload();
    await expect(rows).toHaveCount(50);
  });
}
