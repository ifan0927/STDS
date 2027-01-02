import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { By } from '@angular/platform-browser';
import { provideRouter, Router, withComponentInputBinding } from '@angular/router';
import { RouterTestingHarness } from '@angular/router/testing';
import { NzMessageService } from 'ng-zorro-antd/message';
import type { Room } from '../../../api/generated/client/model';
import { CurrentUser } from '../../../core/current-user';
import { routes } from '../../../app.routes';
import { of } from 'rxjs';
import { RoomForm } from './room-form';

const id = '0193f0b0-0000-7000-8000-000000000001';
const propertyId = '0193f0a0-0000-7000-8000-000000000002';
const air = { id: '0193f0c0-0000-7000-8000-000000000003', name: '冷氣', status: 'active' } as const;
const washer = {
  id: '0193f0c0-0000-7000-8000-000000000004',
  name: '洗衣機',
  status: 'inactive',
} as const;
const annual = { cycle: 'annual', monthlyRent: 8000, billingHalfMonths: 23 } as const;
const monthly = { cycle: 'monthly', monthlyRent: 8500, billingHalfMonths: 2 } as const;
const fields = {
  number: '203',
  type: 'suite',
  hasMeter: true,
  floor: '2 樓',
  areaHundredths: 825,
  note: ' 前段\r\n\n後段　',
} as const;
const room: Room = {
  ...fields,
  id,
  propertyId,
  propertyDisplayName: '山景大樓',
  status: 'inactive',
  rents: [
    { ...annual, amountDue: 92000 },
    { ...monthly, amountDue: 8500 },
  ],
  voidedLeases: [],
  facilities: [air, washer],
  allowedActions: ['leasing.room.update'],
  blockedActions: [],
};
const endpoint = '/api/v1/rooms/' + id;
const edit = '/workbench/rooms/' + id + '/edit';
const page = (items: unknown[]) => ({ items, page: 1, pageSize: 100, total: items.length });

describe('editing a room', () => {
  let http: HttpTestingController;
  let harness: RouterTestingHarness;
  let router: Router;
  let actions: string[];
  beforeEach(async () => {
    actions = ['leasing.room.list', 'leasing.room.view'];
    TestBed.configureTestingModule({
      providers: [
        provideHttpClient(),
        provideHttpClientTesting(),
        provideRouter(
          routes
            .flatMap((route) => route.children ?? [])
            .filter((route) => route.path?.startsWith('workbench')),
          withComponentInputBinding(),
        ),
        {
          provide: CurrentUser,
          useValue: { load: () => of({}), can: (action: string) => actions.includes(action) },
        },
      ],
    });
    http = TestBed.inject(HttpTestingController);
    router = TestBed.inject(Router);
    harness = await RouterTestingHarness.create();
  });
  afterEach(() => http.verify());
  const root = () => harness.routeNativeElement!;
  const field = (selector: string) => root().querySelector<HTMLInputElement>(selector)!;
  const get = () => vi.waitFor(() => http.expectOne({ method: 'GET', url: endpoint }));
  async function fill(record = room) {
    (await get()).flush(record);
    const devices = http.expectOne(
      (req) =>
        req.url === '/api/v1/facilities' &&
        req.params.get('category') === 'room' &&
        !req.params.has('status'),
    );
    devices.flush(
      page([
        { ...air, category: 'room' },
        { ...washer, category: 'room' },
        { ...washer, category: 'room', id: 'old', name: '書桌' },
        { ...air, category: 'public', id: 'public', name: '電梯' },
        { ...air, category: 'room', id: 'other', name: '冰箱' },
      ]),
    );
    await harness.fixture.whenStable();
  }
  async function open(record = room) {
    await harness.navigateByUrl(edit);
    await fill(record);
  }
  function save() {
    field('button[type=submit]').click();
    const put = http.expectOne({ method: 'PUT', url: endpoint });
    expect(put.request.headers.has('Idempotency-Key')).toBe(false);
    return put;
  }
  function change(selector: string, value: string) {
    const input = field(selector);
    input.value = value;
    input.dispatchEvent(new Event('input'));
  }
  it('keeps the URL and shows forbidden without room view', async () => {
    actions = ['leasing.room.list', 'leasing.room.update'];
    await harness.navigateByUrl(edit);
    expect(router.url).toBe(edit);
    expect(root().textContent).toContain('您沒有檢視此頁的權限');
    expect(root().querySelector('form')).toBeNull();
  });
  it('rejects a malformed path without loading the room or options', async () => {
    await harness.navigateByUrl('/workbench/rooms/bad/edit?id=' + id);
    http.expectNone((req) => req.method === 'GET' && req.url.startsWith('/api/v1/rooms/'));
    http.expectNone((req) => req.method === 'GET' && req.url === '/api/v1/facilities');
    expect(root().textContent).toContain('找不到此房間');
    expect(root().querySelector('form')).toBeNull();
  });
  function noMeter() {
    const label = Array.from(root().querySelectorAll('label')).find(
      (item) => item.textContent.trim() === '未設電表',
    );
    const checkbox = label?.querySelector<HTMLInputElement>('input[type=checkbox]');
    expect(checkbox).toBeTruthy();
    return checkbox!;
  }

  for (const hasMeter of [true, false]) {
    it(`LEASE-051 keeps hasMeter=${hasMeter} when editing the room type`, async () => {
      const record = { ...room, hasMeter };
      await open(record);
      expect(root().textContent).toContain('不列入電表抄錄，不收取電費');
      expect(noMeter().checked).toBe(!hasMeter);
      const component = harness.routeDebugElement!.query(By.directive(RoomForm))
        .componentInstance as RoomForm;
      const type = hasMeter ? 'parking' : 'shared';
      component['form'].controls.type.setValue(type);
      await harness.fixture.whenStable();
      expect(noMeter().checked).toBe(!hasMeter);
      expect(save().request.body).toMatchObject({ type, hasMeter });
    });
  }

  it('LEASE-051 lets the user remove a meter on edit', async () => {
    await open();
    expect(noMeter().checked).toBe(false);
    noMeter().click();
    await harness.fixture.whenStable();
    expect(noMeter().checked).toBe(true);
    expect(save().request.body.hasMeter).toBe(false);
  });

  it('round trips unchanged fields without property, amount due or idempotency key', async () => {
    await open();
    expect(field('h1').textContent).toBe('編輯房間');
    expect(root().textContent).toContain('山景大樓');
    expect(root().querySelector('#propertyId')).toBeNull();
    expect(field('#number').value).toBe('203');
    expect(field('#areaHundredths').value).toBe('8.25');
    expect(field('[aria-label="年繳計費月數"]').value).toBe('11.5');
    expect(field('#note').value).toBe(' 前段\n\n後段　');
    const options = Array.from(root().querySelectorAll('nz-checkbox-group label'), (label) => [
      label.textContent.trim(),
      label.querySelector('input')!.checked,
    ]);
    expect(options).toEqual([
      ['冷氣', true],
      ['洗衣機（已停用）', true],
      ['冰箱', false],
    ]);
    expect(save().request.body).toStrictEqual({
      ...fields,
      rents: [annual, monthly],
      facilityIds: [air.id, washer.id],
    });
  });
  it('omits initially empty optional fields on unchanged save', async () => {
    const record = { ...room, floor: '', note: '' };
    delete record.areaHundredths;
    await open(record);
    expect(save().request.body).toStrictEqual({
      number: '203',
      type: 'suite',
      hasMeter: true,
      rents: [annual, monthly],
      facilityIds: [air.id, washer.id],
    });
  });
  it('removes cleared floor, area, note and annual rent', async () => {
    await open();
    for (const selector of ['#floor', '#areaHundredths', '#note', '[aria-label="年繳月租金"]'])
      change(selector, '');
    expect(save().request.body).toStrictEqual({
      number: '203',
      type: 'suite',
      hasMeter: true,
      rents: [monthly],
      facilityIds: [air.id, washer.id],
    });
  });
  it('shows the room read-only without the update action', async () => {
    await open({ ...room, allowedActions: [] });
    expect(field('#number').value).toBe('203');
    expect(field('#note').value).toContain('後段');
    expect(
      root().querySelector('form input:enabled,form textarea:enabled,button[type=submit]'),
    ).toBeNull();
    expect(field('form a').textContent).toContain('返回清單');
  });
  async function workbench(record: Room) {
    const list = (name: string) =>
      vi.waitFor(() => http.expectOne((req) => req.url === '/api/v1/' + name));
    (await list('properties')).flush(
      page([{ id: propertyId, displayName: room.propertyDisplayName, status: 'ended' }]),
    );
    const { id, number, propertyId: owner, propertyDisplayName, status } = record;
    (await list('workbench-rows')).flush(
      page([
        {
          room: { id, number, propertyId: owner, propertyDisplayName, status },
          allowedActions: [],
        },
      ]),
    );
    (await get()).flush(record);
    await harness.fixture.whenStable();
  }
  const link = 'a[href*="/edit"]';
  it('hides edit without the room update action', async () => {
    await harness.navigateByUrl('/workbench?room=' + id);
    await workbench({ ...room, allowedActions: [] });
    expect(root().textContent).toContain('山景大樓');
    expect(root().querySelector(link)).toBeNull();
  });
  for (const scope of ['', 'property=' + propertyId + '&']) {
    it('returns to the same selection with fresh details for ?' + scope, async () => {
      const query = '?' + scope + 'room=' + id;
      await harness.navigateByUrl('/workbench' + query);
      await workbench(room);
      expect(field(link).textContent?.trim()).toBe('編輯');
      field(link).click();
      await fill();
      expect(router.url).toBe(edit + query);
      expect(field('form a').getAttribute('href')).toBe('/workbench' + query);
      change('#number', '205');
      change('#note', '新備註');
      const success = vi.spyOn(TestBed.inject(NzMessageService), 'success');
      const put = save();
      expect(put.request.body).toMatchObject({ number: '205', note: '新備註' });
      const updated = { ...room, number: '205', note: '新備註' };
      put.flush(updated);
      expect(success).toHaveBeenCalledWith('已儲存');
      await workbench(updated);
      expect(router.url).toBe('/workbench' + query);
      expect(field('[role=option][aria-selected=true]').textContent).toContain('205');
      expect(field('app-grid-item:last-child').textContent).toContain('新備註');
    });
  }

  it('keeps the due filter and selected lease when editing a room', async () => {
    await harness.navigateByUrl(edit + '?view=due&lease=' + air.id + '&room=' + id);
    await fill();
    change('#number', '205');
    const navigate = vi.spyOn(router, 'navigate').mockResolvedValue(true);
    save().flush({ ...room, number: '205' });
    expect(navigate).toHaveBeenCalledWith(['/workbench'], {
      queryParams: { property: null, view: 'due', lease: air.id, room: id, tab: 'room' },
    });
  });

  it('returns from editing with the view and lease', async () => {
    const query = '?property=' + propertyId + '&view=expiring&lease=' + air.id + '&room=' + id;
    await harness.navigateByUrl(edit + query);
    await fill();
    change('#number', '205');
    const navigate = vi.spyOn(router, 'navigate').mockResolvedValue(true);
    save().flush({ ...room, number: '205' });
    expect(navigate).toHaveBeenCalledWith(['/workbench'], {
      queryParams: { property: propertyId, view: 'expiring', lease: air.id, room: id, tab: 'room' },
    });
  });
});
