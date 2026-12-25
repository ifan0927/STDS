import { loggedIn } from './fixtures';
import { expect, test } from './harness';

test.use({ launchOptions: { ignoreDefaultArgs: ['--hide-scrollbars'] } });

test('a centred form stays in place when it needs to scroll', async ({ page, api }) => {
  api(loggedIn);
  await page.goto('/users/new');
  const frame = page.locator('app-page-frame');
  await expect(frame.locator('form')).toBeVisible();
  const left = () => frame.evaluate((element) => element.getBoundingClientRect().left);
  const before = await left();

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
  if (scroll.available < 1280) expect(scroll.gutter).toBe('stable');
  expect(await left()).toBe(before);
});
