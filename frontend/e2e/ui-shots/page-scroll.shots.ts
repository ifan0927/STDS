import { loggedIn } from './fixtures';
import { expect, test } from './harness';

test.use({ launchOptions: { ignoreDefaultArgs: ['--hide-scrollbars'] } });

test('a centred form stays in place when it needs to scroll', async ({ page, api }) => {
  api(loggedIn);
  // Use classic scrollbars for both ng-zorro's probe and the document before Angular starts.
  await page.addInitScript(() => {
    const sheet = new CSSStyleSheet();
    sheet.replaceSync('::-webkit-scrollbar { width: 15px; }');
    document.adoptedStyleSheets.push(sheet);
  });
  await page.goto('/users/new');
  const frame = page.locator('app-page-frame');
  await expect(frame.locator('form')).toBeVisible();
  const left = () => frame.evaluate((element) => element.getBoundingClientRect().left);
  const before = await left();
  const initial = await page.evaluate(() => {
    const root = document.scrollingElement!;
    return { height: root.scrollHeight, available: root.clientHeight };
  });
  expect(initial.height).toBeLessThanOrEqual(initial.available);

  await page.setViewportSize({ width: 1280, height: 300 });
  const scroll = await page.evaluate(() => {
    const root = document.scrollingElement!;
    return {
      height: root.scrollHeight,
      width: root.scrollWidth,
      available: root.clientWidth,
      gutter: getComputedStyle(root).scrollbarGutter,
    };
  });
  expect(scroll.height).toBeGreaterThan(300);
  expect(scroll.width).toBeLessThanOrEqual(scroll.available);
  expect(scroll.available).toBeLessThan(1280);
  expect(scroll.gutter).toBe('stable');
  expect(await left()).toBe(before);
});
