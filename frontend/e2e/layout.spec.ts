import { User } from '../src/app/api/generated/client/model';
import { expect, peopleListOf, rowOf, test } from './fixtures';

// One screenshot per page layout (docs/adr/0017), compared with the
// baselines in __screenshots__/. Baselines come only from the Playwright
// Docker image: `make e2e-update-snapshots`.
//
// The pages show one dedicated person with a fixed email and name, on a
// database that is new for every run; the time of day is masked.

const sample = { email: 'layout-sample@e2e.test', displayName: '版型範例' };

// Dates and times as the screens format them (core/format.ts).
const dateTime = /^\d{4}\/\d{2}\/\d{2} \d{2}:\d{2}$/;

// Serial: both tests use the sample, which only one of them may create.
test.describe.configure({ mode: 'serial' });

let person: User;

test.beforeAll(async ({ people }) => {
  person = (await people.find(sample.email)) ?? (await people.create(sample));
});

test('list page layout', async ({ page }) => {
  await page.goto(peopleListOf(sample.email));
  await expect(rowOf(page, sample.email)).toBeVisible();

  await expect(page).toHaveScreenshot('user-list.png', {
    mask: [page.getByRole('cell', { name: dateTime })],
  });
});

test('form page layout', async ({ page }) => {
  await page.goto(`/users/${person.id}/edit`);
  await expect(page.getByLabel('Email', { exact: true })).toHaveValue(sample.email);

  await expect(page).toHaveScreenshot('user-form.png');
});
