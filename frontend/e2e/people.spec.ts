import { Role } from '../src/app/api/generated/client/model';
import {
  expect,
  meOf,
  meStatusWithToken,
  pageAs,
  peopleListOf,
  rowOf,
  sessionTokenOf,
  test,
  uniqueEmail,
} from './fixtures';

// The main paths of people management, as the people involved see them.
// Errors and rules are covered by the backend and component tests.

test('an administrator creates a person, who is listed as pending activation', async ({ page }) => {
  const email = uniqueEmail('created');

  await page.goto('/users');
  await page.getByRole('link', { name: '新增人員' }).click();
  await page.getByLabel('Email', { exact: true }).fill(email);
  await page.getByLabel('顯示名稱', { exact: true }).fill('新進同仁');
  await page.getByRole('button', { name: '儲存' }).click();
  await expect(page).toHaveURL(/\/users$/);

  await page.goto(peopleListOf(email));
  const row = rowOf(page, email);
  await expect(row.getByRole('cell', { name: '新進同仁', exact: true })).toBeVisible();
  await expect(row.getByRole('cell', { name: '待開通', exact: true })).toBeVisible();
});

test('an administrator assigns a role in the roles dialog', async ({ page, people }) => {
  const email = uniqueEmail('roles');
  await people.create({ email, displayName: '指派角色' });

  await page.goto(peopleListOf(email));
  await rowOf(page, email).getByRole('button', { name: '角色' }).click();
  const dialog = page.getByRole('dialog', { name: '指派角色：指派角色' });
  await expect(dialog.getByText('指派角色：指派角色', { exact: true })).toBeVisible();
  await dialog.getByRole('checkbox', { name: '租賃員工' }).check();
  await dialog.getByRole('button', { name: '儲存' }).click();
  await expect(dialog).toBeHidden();

  // Still on the same filtered list, which reloaded in place.
  await expect(page).toHaveURL(
    (url) => url.pathname === '/users' && url.searchParams.get('q') === email,
  );
  await expect(
    rowOf(page, email).getByRole('cell', { name: '租賃員工', exact: true }),
  ).toBeVisible();
});

test('a person assigned the leasing staff role sees the facility list on first login', async ({
  page,
  people,
  browser,
  appURL,
}) => {
  const email = uniqueEmail('first-login');
  const person = await people.create({ email, displayName: '第一次登入' });
  await people.assignRoles(person.id, [Role.leasing_staff]);

  // The assigned leasing staff role grants access to 設施清單 on first login.
  const personPage = await pageAs(browser, appURL, { email, name: '第一次登入', roles: [] });
  await personPage.goto('/');
  await expect(personPage).toHaveURL(/\/facilities$/);
  await expect(personPage.getByRole('heading', { name: '設施清單', exact: true })).toBeVisible();
  // The table also renders while loading. Wait for a facility category or the empty result.
  const table = personPage.getByRole('table');
  const category = table.getByRole('cell', { name: /^(房間設備|公共設施)$/ });
  const empty = table.getByText('沒有符合條件的設施', { exact: true });
  await expect(category.or(empty).first()).toBeVisible();
  // The list renders all load failures, including 403, through app-view-state.
  await expect(personPage.locator('app-list app-view-state')).toHaveCount(0);
  // The session carries the role the administrator assigned before.
  const me = await meOf(personPage);
  expect(me.email).toBe(email);
  expect(me.roles).toEqual([Role.leasing_staff]);
  await personPage.context().close();

  await page.goto(peopleListOf(email));
  await expect(rowOf(page, email).getByRole('cell', { name: '有效', exact: true })).toBeVisible();
});

test('an administrator deactivates a person, whose open session ends', async ({
  page,
  people,
  browser,
  appURL,
  playwright,
}) => {
  const email = uniqueEmail('deactivated');
  await people.create({ email, displayName: '即將停用' });
  const personPage = await pageAs(browser, appURL, { email, name: '即將停用', roles: [] });
  await personPage.goto('/');
  await expect(personPage).toHaveURL(/\/pending$/);
  const token = await sessionTokenOf(personPage);
  expect(await meStatusWithToken(playwright, appURL, token)).toBe(200);

  await page.goto(peopleListOf(email));
  await rowOf(page, email).getByRole('button', { name: '停用' }).click();
  const dialog = page.getByRole('dialog');
  await expect(dialog).toContainText('確定要停用 即將停用 嗎？');
  await dialog.getByRole('button', { name: '停用' }).click();
  await expect(rowOf(page, email).getByRole('cell', { name: '已停用', exact: true })).toBeVisible();

  // The server refuses the session, not just the browser's copy of it.
  expect(await meStatusWithToken(playwright, appURL, token)).toBe(401);
  // The person's next page load finds the session gone.
  await personPage.reload();
  await expect(personPage).toHaveURL(/\/login$/);
  await personPage.context().close();
});

test('logging out from the shell leads to the login page', async ({
  browser,
  appURL,
  playwright,
}) => {
  // Its own administrator session: logging out ends the session.
  const adminPage = await pageAs(browser, appURL, {
    email: uniqueEmail('logout'),
    name: '登出測試',
    roles: [Role.admin],
  });
  await adminPage.goto('/users');
  await expect(adminPage.getByRole('heading', { name: '人員管理' })).toBeVisible();
  const token = await sessionTokenOf(adminPage);
  expect(await meStatusWithToken(playwright, appURL, token)).toBe(200);

  await adminPage.getByRole('button', { name: '登出' }).click();
  await expect(adminPage).toHaveURL(/\/login$/);
  await expect(adminPage.getByRole('link', { name: '以 Google 登入' })).toBeVisible();

  // The session is gone, not just the page.
  await adminPage.goto('/users');
  await expect(adminPage).toHaveURL(/\/login$/);
  // The server ended it: the cookie kept from before no longer works.
  expect(await meStatusWithToken(playwright, appURL, token)).toBe(401);
  await adminPage.context().close();
});
