import { TestBed } from '@angular/core/testing';
import { provideRouter, Router, withComponentInputBinding } from '@angular/router';
import { RouterTestingHarness } from '@angular/router/testing';
import { PlusOutline } from '@ant-design/icons-angular/icons';
import { zhTW } from 'date-fns/locale/zh-TW';
import { provideNzDateFnsAdapter } from 'ng-zorro-antd/core/time';
import { provideNzIcons } from 'ng-zorro-antd/icon';
import { of } from 'rxjs';
import { leaseDetails } from '../../../../../e2e/ui-shots/fixtures';
import { leaseData, roomId, result } from '../../../../../e2e/ui-shots/lease-data';
import { LeasingService } from '../../../api/generated/client';
import { CurrentUser } from '../../../core/current-user';
import { LeaseFormPage } from '../lease-form/lease-form-page';
import { PropertyWorkbenchPage } from './property-workbench-page';

const property = leaseData('1').room.propertyId;
const other = '0193f0a0-0000-7000-8000-000000000003';
const create = '/workbench/leases/new';
const link = 'a[href^="' + create + '"]';

async function open(key: string, filter = property, allowed = true) {
  const data = leaseData(key);
  const room = {
    ...data.room,
    type: 'suite',
    facilities: [],
    allowedActions: [],
    blockedActions: [],
  };
  const owner = {
    ...data.property,
    id: property,
    displayName: '和安',
    allowedActions: ['leasing.room.create'],
  };
  const properties = [
    owner,
    { ...owner, id: other, displayName: '山景', status: key === '5' ? 'managed' : 'ended' },
  ];
  const api = {
    listProperties: () => of({ items: properties, total: 2, page: 1, pageSize: 100 }),
    listWorkbenchRows: ({ propertyId }: { propertyId?: string }) =>
      of(propertyId === other ? { ...data.rows, items: [], total: 0 } : data.rows),
    getRoom: () => of(room),
    getLease: () => of(leaseDetails(data.rows.items[0].lease!, room)),
    getProperty: () => of(owner),
    previewRentPeriods: () => of(result(12, 69600)),
  };
  TestBed.configureTestingModule({
    providers: [
      provideRouter(
        [
          { path: 'workbench', component: PropertyWorkbenchPage },
          { path: 'workbench/leases/new', component: LeaseFormPage },
        ],
        withComponentInputBinding(),
      ),
      provideNzDateFnsAdapter({ locale: zhTW }),
      provideNzIcons([PlusOutline]),
      { provide: LeasingService, useValue: api },
      {
        provide: CurrentUser,
        useValue: { can: (action: string) => allowed && action === 'leasing.lease.create' },
      },
    ],
  });
  const view = key === '3' ? 'expiring' : 'vacant';
  const query = { room: roomId, ...(filter ? { property: filter } : {}), view };
  const harness = await RouterTestingHarness.create('/workbench?' + new URLSearchParams(query));
  await harness.fixture.whenStable();
  const root = harness.routeNativeElement!;
  expect(root.querySelector('.ant-card-head-title')?.textContent).toContain('A01');
  return { root, harness, query };
}

it('links to lease creation without a property filter in the all-properties view', async () => {
  const { root } = await open('1', '');
  const action = root.querySelector(link);
  expect(action?.textContent.trim()).toBe('新增租約');
  expect(action?.getAttribute('href')).toBe(`/workbench/leases/new?room=${roomId}&view=vacant`);
});

it.each(['1', '3'])('links from the panel title on both tabs for room %s', async (key) => {
  const { root, query, harness } = await open(key);
  const trigger = root.querySelector<HTMLButtonElement>('.ant-card-extra button');
  if (key === '3') {
    expect(trigger!.textContent.trim()).toBe('租約操作');
    trigger!.click();
    await vi.waitFor(() => expect(document.querySelector('[nz-menu-item] ' + link)).toBeTruthy());
  }
  const find = () =>
    key === '3'
      ? document.querySelector('[nz-menu-item] ' + link)
      : root.querySelector('.ant-card-extra ' + link);
  const action = find()!;
  expect(action.textContent.trim()).toBe('新增租約');
  if (key === '3') expect(trigger!.matches('.ant-btn-default.ant-btn-sm')).toBe(true);
  expect(action.matches('.ant-btn-link.ant-btn-sm')).toBe(true);
  expect(action.getAttribute('href')).toBe(create + '?' + new URLSearchParams(query));
  expect(root.querySelector('.header a[href^="/workbench/rooms/new"]')?.textContent).toContain(
    '新增房間',
  );
  const tab = root.querySelector<HTMLElement>('[role="tab"][aria-selected="false"]')!;
  tab.click();
  await harness.fixture.whenStable();
  expect(tab.getAttribute('aria-selected')).toBe('true');
  expect(find()).toBe(action);
});

it.each([
  ['1', property, false],
  ['4', property, true],
  ['5', '', true],
  ['5', other, true],
] as const)(
  'hides creation for room %s, filter %s and permission %s',
  async (key, filter, allowed) => {
    expect((await open(key, filter, allowed)).root.querySelector(link)).toBeNull();
  },
);

it.each([
  ['1', '返回清單'],
  ['6', '返回工作台'],
])('restores the cross-property selection via %s %s', async (key, label) => {
  const { root, harness, query } = await open(key, other);
  root.querySelector<HTMLAnchorElement>(link)!.click();
  await harness.fixture.whenStable();
  const back = [...harness.routeNativeElement!.querySelectorAll('a')].find(
    (a) => a.textContent.trim() === label,
  )!;
  back.click();
  await harness.fixture.whenStable();
  expect(TestBed.inject(Router).url).toBe('/workbench?' + new URLSearchParams(query));
  expect(harness.routeNativeElement!.querySelector('.ant-card-head-title')?.textContent).toContain(
    'A01',
  );
});
