import { User, UserDetails } from '../src/app/api/generated/client/model';
import { expect, PeopleApi, peopleListOf, rowOf, test } from './fixtures';

// One screenshot per page layout (docs/adr/0017), compared with the
// baselines in __screenshots__/. Baselines come only from the Playwright
// Docker image: `make e2e-update-snapshots`.
//
// Each page shows its own dedicated person, with a fixed email and name, on
// a database that is new for every run; the time of day is masked. The
// tests share nothing, so each runs and retries on its own.

const listSample = { email: 'layout-list@e2e.test', displayName: '版型範例' };
const formSample = { email: 'layout-form@e2e.test', displayName: '版型範例' };

// Dates and times as the screens format them (core/format.ts).
const dateTime = /^\d{4}\/\d{2}\/\d{2} \d{2}:\d{2}$/;

/** The sample person, created by the first attempt that needs it. */
async function samplePerson(people: PeopleApi, sample: UserDetails): Promise<User> {
  return (await people.find(sample.email)) ?? (await people.create(sample));
}

test('list page layout', async ({ page, people }) => {
  await samplePerson(people, listSample);
  await page.goto(peopleListOf(listSample.email));
  await expect(rowOf(page, listSample.email)).toBeVisible();

  await expect(page).toHaveScreenshot('user-list.png', {
    mask: [page.getByRole('cell', { name: dateTime })],
  });
});

test('form page layout', async ({ page, people }) => {
  const person = await samplePerson(people, formSample);
  await page.goto(`/users/${person.id}/edit`);
  await expect(page.getByLabel('Email', { exact: true })).toHaveValue(formSample.email);

  await expect(page).toHaveScreenshot('user-form.png');
});
