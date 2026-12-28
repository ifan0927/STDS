import { Room, RoomListItem, User, UserDetails } from '../src/app/api/generated/client/model';
import { expect, PeopleApi, peopleListOf, rowOf, test } from './fixtures';
import { properties } from './ui-shots/property-list-data';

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
const dateTime = /^\d{4}-\d{2}-\d{2} \d{2}:\d{2}$/;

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

test.describe('property workbench', () => {
  test.beforeEach(async ({ page }) => {
    const property = properties[2];
    await page.addInitScript(() => sessionStorage.setItem('roomFixtures', '1'));
    const rooms: RoomListItem[] = Array.from({ length: 10 }, (_, index) => ({
      id: `0193f0b0-0000-7000-8000-${String(index + 1).padStart(12, '0')}`,
      propertyId: property.id,
      propertyDisplayName: property.displayName,
      number: String(201 + index),
      type: 'suite',
      floor: '2 樓',
      areaHundredths: 825,
      status: index === 2 ? 'inactive' : 'rentable',
      allowedActions: ['leasing.room.update'],
      blockedActions: [],
    }));
    const selected: Room = {
      ...rooms[1],
      facilities: [],
      note: '窗戶朝東。',
      rents: [{ cycle: 'monthly', monthlyRent: 12800, billingHalfMonths: 2, amountDue: 12800 }],
    };
    await page.route('**/api/v1/properties?*', (route) =>
      route.fulfill({ json: { items: [property], total: 1, page: 1, pageSize: 100 } }),
    );
    await page.route('**/api/v1/rooms?*', (route) =>
      route.fulfill({ json: { items: rooms, total: rooms.length, page: 1, pageSize: 100 } }),
    );
    await page.route(`**/api/v1/rooms/${selected.id}`, (route) =>
      route.fulfill({ json: selected }),
    );
    await page.goto(`/workbench?property=${property.id}&room=${selected.id}`);
    await expect(page.getByRole('option', { selected: true, name: '202' })).toBeVisible();
    await expect(page.locator('strong', { hasText: '$12,800' })).toBeVisible();
  });

  test('layout with one full-height panel in each column', async ({ page }) => {
    const panels = page.locator('app-grid-item > app-panel');
    await expect(panels).toHaveCount(2);
    const bounds = await panels.evaluateAll((elements) =>
      elements.map((panel) => {
        const { top, bottom } = panel.getBoundingClientRect();
        return { top, bottom };
      }),
    );
    expect(bounds[0]).toEqual(bounds[1]);
    await expect(page).toHaveScreenshot('property-workbench.png');
  });

  test('stacked panels fit content first and fill the rest after a 24px gap', async ({ page }) => {
    // No page stacks panels yet. Reuse the rendered panel to exercise the grid in Chromium.
    const layout = await page
      .locator('app-grid-item')
      .last()
      .evaluate((item) => {
        const bottom = item.querySelector('app-panel')!;
        const top = bottom.cloneNode(false) as HTMLElement;
        const content = document.createElement('div');
        content.textContent = '租約資料';
        top.append(content);
        item.prepend(top);
        const measure = () => {
          const first = top.getBoundingClientRect();
          const second = bottom.getBoundingClientRect();
          const column = item.getBoundingClientRect();
          return {
            start: first.top - column.top,
            firstHeight: first.height,
            gap: second.top - first.bottom,
            end: column.bottom - second.bottom,
            secondHeight: second.height,
          };
        };
        const initial = measure();
        top.append(content.cloneNode(true));
        return { initial, expanded: measure(), lineHeight: content.getBoundingClientRect().height };
      });
    const { initial, expanded, lineHeight } = layout;
    for (const bounds of [initial, expanded]) {
      expect(bounds.start).toBe(0);
      expect(bounds.gap).toBe(24);
      expect(bounds.end).toBe(0);
    }
    expect(lineHeight).toBeGreaterThan(0);
    expect(expanded.firstHeight - initial.firstHeight).toBeCloseTo(lineHeight);
    expect(initial.secondHeight - expanded.secondHeight).toBeCloseTo(lineHeight);
  });
});
