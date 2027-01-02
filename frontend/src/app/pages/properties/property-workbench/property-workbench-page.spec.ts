import { leaseDetails } from '../../../../../e2e/ui-shots/fixtures';
import { Location } from '@angular/common';
import {
  HttpErrorResponse,
  HttpEvent,
  HttpHeaders,
  HttpInterceptorFn,
  HttpRequest,
  HttpResponse,
  provideHttpClient,
  withInterceptors,
} from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { provideRouter, Router, withComponentInputBinding } from '@angular/router';
import { provideLocationMocks } from '@angular/common/testing';
import { RouterTestingHarness } from '@angular/router/testing';
import {
  HomeOutline,
  LogoutOutline,
  MenuFoldOutline,
  TeamOutline,
  UserOutline,
} from '@ant-design/icons-angular/icons';
import { provideNzIcons } from 'ng-zorro-antd/icon';
import { Observable, of, Subject, throwError } from 'rxjs';

import type {
  PropertyListItem,
  PropertyStatus,
  Room,
  RoomList,
  WorkbenchList,
  WorkbenchRow,
  RoomListItem,
  RoomRent,
  RoomType,
} from '../../../api/generated/client/model';
import { routes } from '../../../app.routes';

const list = 'leasing.room.list';
const problemHeaders = new HttpHeaders({ 'Content-Type': 'application/problem+json' });

function problem(title: string) {
  return { type: 'about:blank', title, status: 500, code: 'internal' };
}

function property(n: number, displayName: string, status: PropertyStatus = 'managed') {
  const id = `0193f0a0-0000-7000-8000-${String(n).padStart(12, '0')}`;
  return {
    ...{ id, landlordId: id, displayName, address: '示範路 1 號', landlordName: '春和置業' },
    ...{ status, allowedActions: [], blockedActions: [] },
  } satisfies PropertyListItem;
}

const hill = property(1, '山景大樓');
const park = property(2, '大安花園');
const sky = property(3, '天晴大廈', 'ended');
const tower = property(4, '中庭一期');
// Not in the property list: only its room shows when every property is listed.
const bay = property(5, '海灣大樓');

function room(
  owner: PropertyListItem,
  n: number,
  number: string,
  fields: Partial<RoomListItem> = {},
) {
  return {
    ...{ id: `0193f0b0-0000-7000-8000-${owner.id.slice(-4)}${String(n).padStart(8, '0')}` },
    ...{ propertyId: owner.id, propertyDisplayName: owner.displayName, number, type: 'suite' },
    ...{ floor: '2 樓', areaHundredths: 825, status: 'rentable', allowedActions: [] },
    ...{ blockedActions: [], ...fields },
  } satisfies RoomListItem;
}

const a2 = room(hill, 1, 'A2');
const a10 = room(hill, 2, 'A10', { status: 'inactive', type: 'shared' });
const space = room(hill, 3, '車位2', { type: 'parking', floor: '', areaHundredths: undefined });
const skyRoom = room(sky, 1, '301');
const bayA2 = room(bay, 1, 'A2');
const types: RoomType[] = ['suite', 'shared', 'apartment', 'house', 'parking'];
// More than the largest page (100), in the backend's order, every type.
const towerRooms = Array.from({ length: 120 }, (_, i) =>
  room(tower, i + 1, String(i + 1), { type: types[i % types.length] }),
);
const rent = (cycle: RoomRent['cycle'], monthlyRent: number, halves: number, amountDue: number) =>
  ({ cycle, monthlyRent, billingHalfMonths: halves, amountDue }) satisfies RoomRent;
const facility = (n: number, name: string, status: 'active' | 'inactive' = 'active') => ({
  ...{ id: `0193f0c0-0000-7000-8000-${String(n).padStart(12, '0')}`, name, status },
});
// What GET /rooms/{id} adds to a list item; rooms not named here have nothing.
const extras: Record<string, Pick<Room, 'rents' | 'facilities' | 'note'>> = {
  [a2.id]: {
    rents: [
      rent('annual', 8000, 23, 92000),
      rent('semiannual', 8200, 12, 49200),
      rent('quarterly', 8300, 6, 24900),
      rent('monthly', 8500, 2, 8500),
    ],
    facilities: [facility(1, '冷氣'), facility(2, '第四台', 'inactive'), facility(3, '書桌')],
    note: '靠電梯，窗戶朝東。\n陽台不得加裝鐵窗。\r\n押金兩個月。',
  },
  [a10.id]: { rents: [rent('monthly', 12800, 2, 12800)], facilities: [], note: '' },
  [skyRoom.id]: {
    rents: [rent('quarterly', 8300, 6, 24900), rent('monthly', 8500, 2, 8500)],
    facilities: [],
    note: '',
  },
};
const detail = (item: RoomListItem): Room => ({
  ...item,
  hasMeter: true,
  voidedLeases: [],
  ...(extras[item.id] ?? { rents: [], facilities: [], note: '' }),
});

describe('PropertyWorkbenchPage', () => {
  let harness: RouterTestingHarness;
  let root: HTMLElement;
  let http: HttpTestingController;
  let roomRequests: Record<string, string | null>[];
  let roomUrls: string[];
  let roomReply: ((request: HttpRequest<unknown>) => Observable<HttpEvent<unknown>>) | undefined;
  let detailRequests: string[];
  let detailReply: ((id: string) => Observable<HttpEvent<unknown>>) | undefined;
  const rooms: Record<string, RoomListItem[]> = {
    [hill.id]: [a2, a10, space],
    [park.id]: [],
    [sky.id]: [skyRoom],
    [tower.id]: towerRooms,
    [bay.id]: [bayA2],
  };
  // The backend's order for every property.
  const everyRoom = [hill, park, sky, bay, tower].flatMap(({ id }) => rooms[id]);

  function workbenchRow({
    id,
    number,
    propertyId,
    propertyDisplayName,
    status,
  }: RoomListItem): WorkbenchRow {
    return { room: { id, number, propertyId, propertyDisplayName, status }, allowedActions: [] };
  }

  // Only room-number searches use the rooms collection.
  const backend: HttpInterceptorFn = (request, next) => {
    const leaseId = /^\/api\/v1\/leases\/(.+)$/.exec(request.url)?.[1];
    if (request.method === 'GET' && leaseId) {
      const row = leaseId === second.lease!.id ? second : first;
      return of(new HttpResponse({ body: leaseDetails(row.lease!, row.room) }));
    }
    const one = /^\/api\/v1\/rooms\/(.+)$/.exec(request.url)?.[1];
    if (one !== undefined) {
      detailRequests.push(one);
      if (detailReply) return detailReply(one);
      const item = everyRoom.find(({ id }) => id === one)!;
      return of(new HttpResponse({ status: 200, body: detail(item) }));
    }
    const rows = request.url === '/api/v1/workbench-rows';
    if (!rows && (request.url !== '/api/v1/rooms' || !request.params.has('q')))
      return next(request);
    const params = request.params;
    roomRequests.push(Object.fromEntries(params.keys().map((key) => [key, params.get(key)])));
    roomUrls.push(request.urlWithParams);
    if (roomReply) return roomReply(request);
    const [page, pageSize] = [Number(params.get('page')), Number(params.get('pageSize'))];
    const propertyId = params.get('propertyId');
    const q = (params.get('q') ?? '').toLowerCase();
    const all = (propertyId === null ? everyRoom : (rooms[propertyId] ?? [])).filter(({ number }) =>
      number.toLowerCase().includes(q),
    );
    const items = all.slice((page - 1) * pageSize, page * pageSize);
    const body: RoomList | WorkbenchList = rows
      ? { items: items.map(workbenchRow), page, pageSize, total: all.length }
      : { items, page, pageSize, total: all.length };
    return of(new HttpResponse({ status: 200, body }));
  };

  beforeEach(async () => {
    // jsdom cannot scroll the dropdown, which now always shows a chosen value.
    if (!HTMLElement.prototype.scrollTo) {
      Object.defineProperty(HTMLElement.prototype, 'scrollTo', {
        configurable: true,
        value: vi.fn(),
      });
      onTestFinished(() => {
        Reflect.deleteProperty(HTMLElement.prototype, 'scrollTo');
      });
    }
    roomRequests = [];
    roomUrls = [];
    roomReply = undefined;
    detailRequests = [];
    detailReply = undefined;
    TestBed.configureTestingModule({
      providers: [
        provideRouter(routes, withComponentInputBinding()),
        provideLocationMocks(),
        provideHttpClient(withInterceptors([backend])),
        provideHttpClientTesting(),
        provideNzIcons([HomeOutline, LogoutOutline, MenuFoldOutline, TeamOutline, UserOutline]),
      ],
    });
    http = TestBed.inject(HttpTestingController);
    harness = await RouterTestingHarness.create();
  });

  afterEach(() => http.verify());

  async function open(url: string, allowedActions = [list], answer = true) {
    const navigation = harness.navigateByUrl(url);
    (await vi.waitFor(() => http.expectOne('/api/v1/me'))).flush({ allowedActions });
    await navigation;
    root = harness.routeNativeElement!;
    // Stability waits for loads in flight, so only once they are answered.
    if (answer) {
      await properties([hill, park, sky, tower]);
      await stable();
    }
  }

  async function properties(items: PropertyListItem[], page = 1, total = items.length) {
    const request = await vi.waitFor(() => http.expectOne((r) => r.url === '/api/v1/properties'));
    expect(request.request.params.get('page')).toBe(String(page));
    expect(request.request.params.get('pageSize')).toBe('100');
    request.flush({ items, page, pageSize: 100, total });
  }

  async function stable() {
    await harness.fixture.whenStable();
    root = harness.routeNativeElement!;
  }

  const left = () => root.querySelector('app-grid-item:first-child')!.textContent.trim();
  const right = () => root.querySelector('app-grid-item:last-child')!.textContent.trim();
  const url = () => TestBed.inject(Router).url;
  const options = () =>
    Array.from(root.querySelectorAll('app-selectable-list [role=option]'), (o) =>
      Array.from(o.children, (part) => part.textContent.trim()).join(' '),
    );
  // The room's details; its ways to pay are the second block (cycles below).
  const details = () =>
    Array.from(
      root.querySelectorAll('nz-descriptions:first-of-type .ant-descriptions-item'),
      (item) => item.textContent.trim().replace(/\s+/g, ' '),
    );
  const at = (p: PropertyListItem, r?: RoomListItem) =>
    `/workbench?property=${p.id}` + (r ? `&room=${r.id}` : '');

  async function pickProperty(name: string) {
    root.querySelector<HTMLElement>('nz-select .ant-select-selector')!.click();
    await stable();
    const choice = Array.from(document.querySelectorAll<HTMLElement>('nz-option-item')).find(
      (item) => item.textContent.trim() === name,
    );
    choice!.click();
    await stable();
  }

  const everyPage = [
    { page: '1', pageSize: '100' },
    { page: '2', pageSize: '100' },
  ];
  const headings = () =>
    Array.from(root.querySelectorAll('app-selectable-list .heading'), (h) => h.textContent.trim());
  const searchBox = () => root.querySelector<HTMLInputElement>('app-selectable-list input')!;
  const chosenProperty = () =>
    root.querySelector('nz-select .ant-select-selection-item')?.textContent.trim();

  // Types like a person: the list waits for a pause, then asks the backend.
  // Clearing the text asks nothing: the whole scope is already loaded.
  async function type(text: string) {
    searchBox().value = text;
    searchBox().dispatchEvent(new InputEvent('input'));
    if (text.trim()) {
      await vi.waitFor(() => expect(roomRequests.at(-1)?.['q']).toBe(text.trim()));
    } else {
      await new Promise((resolve) => setTimeout(resolve, 400));
    }
    await stable();
  }

  async function pickRoom(number: string, text = `${number} 空房`) {
    const rows = root.querySelectorAll<HTMLElement>('app-selectable-list [role=option]');
    Array.from(rows)
      .find((row) => row.firstElementChild!.textContent.trim() === text)!
      .click();
    await stable();
  }

  const workbenchLink = () =>
    Array.from(root.querySelectorAll('nav a')).find(
      (link) => link.textContent.trim() === '物業工作台',
    ) ?? null;

  it('keeps the workbench menu item selected for expiring and unfiltered URLs', async () => {
    await open('/workbench?view=expiring', [list, 'leasing.property.list']);
    const selectedMenu = () =>
      root.querySelector('nav .ant-menu-item-selected a')?.textContent.trim();
    expect(selectedMenu()).toBe('物業工作台');
    await harness.navigateByUrl('/workbench');
    await stable();
    expect(url()).toBe('/workbench');
    expect(selectedMenu()).toBe('物業工作台');
  });

  it('puts 物業工作台 before 物業 in 租賃', async () => {
    await open('/workbench', [list, 'leasing.property.list', 'leasing.facility.list']);
    const group = workbenchLink()?.closest('[nz-submenu]');
    expect(Array.from(group!.querySelectorAll('a'), (a) => a.textContent.trim())).toEqual([
      '物業工作台',
      '物業',
      '設施清單',
    ]);
  });

  it('starts on 全部物業 with every room grouped by property and asks for a room', async () => {
    await open('/workbench');
    expect(chosenProperty()).toBe('全部物業');
    expect(left()).not.toContain('請先選擇物業');
    expect(roomRequests).toEqual(everyPage);
    expect(headings()).toEqual(['山景大樓', '天晴大廈', '海灣大樓', '中庭一期']);
    expect(options()).toEqual(
      everyRoom.map(({ number, status }) =>
        status === 'inactive' ? `${number} 空房 已停用` : `${number} 空房`,
      ),
    );
    expect(right()).toContain('請從左側選擇房間');
    expect(root.querySelector('h1')?.textContent).toBe('物業工作台');
    root.querySelector<HTMLElement>('nz-select .ant-select-selector')!.click();
    await stable();
    expect(document.querySelector('nz-option-item')?.textContent.trim()).toBe('全部物業');
  });

  it('lists every property page in backend order, marking ended management', async () => {
    const navigation = harness.navigateByUrl('/workbench');
    (await vi.waitFor(() => http.expectOne('/api/v1/me'))).flush({ allowedActions: [list] });
    await navigation;
    const many = Array.from({ length: 100 }, (_, i) => property(i + 10, `社區${i + 1}`));
    await properties(many, 1, 103);
    await properties([sky, park, hill], 2, 103);
    await stable();
    root.querySelector<HTMLElement>('nz-select .ant-select-selector')!.click();
    await stable();
    const shown = document.querySelectorAll('nz-option-item');
    expect(shown[0].textContent.trim()).toBe('全部物業');
    expect(shown[1].textContent.trim()).toBe('社區1');
    const input = root.querySelector<HTMLInputElement>('nz-select input')!;
    input.value = '天晴';
    input.dispatchEvent(new Event('input'));
    await stable();
    expect(
      Array.from(document.querySelectorAll('nz-option-item'), (o) => o.textContent.trim()),
    ).toEqual(['天晴大廈（已結束代管）']);
  });

  it('lists all rooms of the chosen property and tags only disabled ones', async () => {
    await open('/workbench');
    await pickProperty('山景大樓');
    expect(url()).toBe(at(hill));
    expect(roomRequests).toEqual([
      ...everyPage,
      { propertyId: hill.id, page: '1', pageSize: '100' },
    ]);
    expect(options()).toEqual(['A2 空房', 'A10 空房 已停用', '車位2 空房']);
    expect(headings()).toEqual([]);
    expect(right()).toContain('請從左側選擇房間');
  });

  it('loads every page of rooms in backend order and names all five types', async () => {
    await open(at(tower));
    expect(roomRequests).toEqual([
      { propertyId: tower.id, page: '1', pageSize: '100' },
      { propertyId: tower.id, page: '2', pageSize: '100' },
    ]);
    expect(options()).toEqual(towerRooms.map(({ number }) => `${number} 空房`));
    const named = [];
    // The last one comes from the second page.
    for (const number of ['1', '2', '3', '4', '5', '120']) {
      await pickRoom(number);
      named.push(details()[1]);
    }
    expect(named).toEqual([
      '房型 套房',
      '房型 雅房',
      '房型 公寓',
      '房型 透天',
      '房型 車位',
      '房型 車位',
    ]);
  });

  it('LEASE-051 shows the meter row only for rooms without a meter', async () => {
    detailReply = (id) => {
      const item = id === a2.id ? a2 : space;
      return of(new HttpResponse({ body: { ...detail(item), hasMeter: item === space } }));
    };
    await open(at(hill, a2));
    expect(details()).toContain('房型 套房');
    expect(details().filter((row) => row.startsWith('電表'))).toEqual(['電表 未設電表']);
    await pickRoom('車位2');
    expect(details()).toContain('房型 車位');
    expect(details().join(' ')).not.toContain('電表');
  });

  it('shows the chosen room, with — for a missing floor and area', async () => {
    await open(at(hill));
    await pickRoom('A10');
    expect(url()).toBe(at(hill, a10));
    expect(root.querySelector('[role=option][aria-selected=true]')?.textContent).toContain('A10');
    expect(root.querySelector('.ant-card-head-title')?.textContent.trim()).toBe('山景大樓 A10');
    expect(details()).toEqual([
      '狀態 已停用',
      '房型 雅房',
      '樓層 2 樓',
      '坪數 8.25 坪',
      '設備 —',
      '備註 —',
    ]);
    await pickRoom('車位2');
    expect(details()).toEqual(['狀態 啟用中', '房型 車位', '樓層 —', '坪數 —', '設備 —', '備註 —']);
  });

  it('clears the room when the property changes', async () => {
    await open(at(hill, a2));
    await pickProperty('天晴大廈（已結束代管）');
    expect(url()).toBe(at(sky));
    expect(options()).toEqual(['301 空房']);
    expect(right()).toContain('請從左側選擇房間');
  });

  it('keeps each choice in the history and reopens the room from its address', async () => {
    // The app's first navigation starts this; the test harness skips it.
    TestBed.inject(Router).setUpLocationChangeListener();
    await open('/workbench');
    await pickProperty('山景大樓');
    await pickRoom('A2');
    await pickRoom('A10');
    TestBed.inject(Location).back();
    await vi.waitFor(() => expect(url()).toBe(at(hill, a2)));
    await stable();
    expect(right()).toContain('山景大樓 A2');
    TestBed.inject(Location).back();
    await vi.waitFor(() => expect(url()).toBe(at(hill)));
    await stable();
    expect(right()).toContain('請從左側選擇房間');
    expect(chosenProperty()).toBe('山景大樓');
    TestBed.inject(Location).back();
    await vi.waitFor(() => expect(url()).toBe('/workbench'));
    await stable();
    expect(chosenProperty()).toBe('全部物業');
    expect(headings()).toEqual(['山景大樓', '天晴大廈', '海灣大樓', '中庭一期']);
    expect(right()).toContain('請從左側選擇房間');
  });

  it('keeps the address to one room under 全部物業 and reopens it after leaving', async () => {
    await open('/workbench');
    const before = options();
    await pickRoom('301');
    expect(url()).toBe(`/workbench?room=${skyRoom.id}`);
    expect(chosenProperty()).toBe('全部物業');
    expect(options()).toEqual(before);
    expect(root.querySelector('[role=option][aria-selected=true]')?.textContent).toContain('301');
    expect(right()).toContain('天晴大廈 301');
    // Leaving drops the page; opening the address again reads everything anew.
    await harness.navigateByUrl('/properties');
    roomRequests = [];
    const reopened = harness.navigateByUrl(`/workbench?room=${skyRoom.id}`);
    await properties([hill, park, sky, tower]);
    await reopened;
    await stable();
    expect(roomRequests).toEqual(everyPage);
    expect(chosenProperty()).toBe('全部物業');
    expect(root.querySelector('[role=option][aria-selected=true]')?.textContent).toContain('301');
    expect(right()).toContain('天晴大廈 301');
  });

  it('shows a room after typing its number and one click on the result', async () => {
    await open('/workbench');
    expect(searchBox().placeholder).toBe('房號、房客或電話');
    await type('301');
    expect(roomRequests.at(-1)).toEqual({ q: '301', page: '1', pageSize: '100' });
    expect(options()).toEqual(['301 空房 天晴大廈']);
    await pickRoom('301');
    expect(right()).toContain('天晴大廈 301');
    expect(details()).toEqual([
      '狀態 啟用中',
      '房型 套房',
      '樓層 2 樓',
      '坪數 8.25 坪',
      '設備 —',
      '備註 —',
    ]);
    // The amount per period shows without another click.
    expect(cycles()).toEqual(['季繳 $24,900 $8,300 × 3', '月繳 $8,500 $8,500 × 1']);
  });

  it('searches globally and keeps the text and matching room across properties', async () => {
    await open(at(hill, a2));
    await pickProperty('全部物業');
    expect(url()).toBe('/workbench?room=' + a2.id);
    await type(' a2 ');
    expect(roomRequests.at(-1)).toEqual({ q: 'a2', page: '1', pageSize: '100' });
    expect(headings()).toEqual([]);
    expect(options()).toEqual(['A2 空房 山景大樓', 'A2 空房 海灣大樓']);
    root.querySelectorAll<HTMLElement>('[role=option]')[1].click();
    await stable();
    expect(url()).toBe(`/workbench?room=${bayA2.id}`);
    expect(right()).toContain('海灣大樓 A2');
    await pickProperty('山景大樓');
    expect(url()).toBe(at(hill, bayA2));
    expect(searchBox().value).toBe(' a2 ');
    expect(roomRequests.filter((r) => r['q'])).toEqual([{ q: 'a2', page: '1', pageSize: '100' }]);
    expect(headings()).toEqual([]);
    expect(options()).toEqual(['A2 空房 山景大樓', 'A2 空房 海灣大樓']);
    expect(right()).toContain('海灣大樓 A2');
  });

  it('clears the chosen room on the right when the search leaves it out', async () => {
    await open(at(hill));
    await pickRoom('A10');
    await type('車位');
    expect(options()).toEqual(['車位2 空房 山景大樓']);
    expect(root.querySelector('[role=option][aria-selected=true]')).toBeNull();
    expect(url()).toBe(at(hill));
    expect(right()).toContain('請從左側選擇房間');
    expect(details()).toEqual([]);
  });

  it('tells no match from no rooms at all', async () => {
    await open('/workbench');
    await type('B9');
    expect(left()).toContain('沒有符合條件的房間');
    expect(left()).not.toContain('尚無房間');
    await pickProperty('大安花園');
    expect(left()).toContain('沒有符合條件的房間');
    await type('');
    expect(left()).toContain('尚無房間');
    expect(left()).not.toContain('沒有符合條件的房間');
  });

  it('clears the room from the address when a search starts before every room has loaded', async () => {
    const answers: { q: string | null; reply: Subject<HttpEvent<unknown>> }[] = [];
    roomReply = (request) => {
      answers.push({ q: request.params.get('q'), reply: new Subject() });
      return answers.at(-1)!.reply;
    };
    const answer = (items: RoomListItem[] | WorkbenchRow[]) =>
      new HttpResponse({
        status: 200,
        body: { items, page: 1, pageSize: 100, total: items.length },
      });
    // Nothing waits for stability while rooms are loading: it would wait for them.
    await open(`/workbench?room=${skyRoom.id}`, [list], false);
    await properties([hill, park, sky, tower]);
    await vi.waitFor(() => expect(answers).toHaveLength(1));
    searchBox().value = '120';
    searchBox().dispatchEvent(new InputEvent('input'));
    await vi.waitFor(() => expect(answers).toHaveLength(2));
    const [whole, search] = answers;
    expect([whole.q, search.q]).toEqual([null, '120']);
    expect(whole.reply.observed).toBe(true);
    search.reply.next(answer([workbenchRow(towerRooms[119])]));
    search.reply.complete();
    await vi.waitFor(() => {
      harness.fixture.detectChanges();
      expect(options()).toEqual(['120 空房 中庭一期']);
    });
    expect(right()).not.toContain('找不到此房間');
    whole.reply.next(answer([a2, a10, space, skyRoom, bayA2].map(workbenchRow)));
    whole.reply.complete();
    await stable();
    expect(options()).toEqual(['120 空房 中庭一期']);
    expect(right()).toContain('請從左側選擇房間');
  });

  it('shows a room picked from the search even when every room failed to load', async () => {
    const error = problem('無法載入房間清單。');
    const found: Record<string, RoomListItem[]> = { '301': [skyRoom], a2: [a2, bayA2] };
    roomReply = (request) => {
      const q = request.params.get('q');
      if (q === null || request.params.get('page') === '2') {
        return throwError(
          () => new HttpErrorResponse({ status: 500, error, headers: problemHeaders }),
        );
      }
      const items = found[q].map(workbenchRow);
      return of(
        new HttpResponse({
          status: 200,
          body: { items, page: 1, pageSize: 100, total: items.length },
        }),
      );
    };
    await open('/workbench');
    expect(left()).toContain('無法載入房間清單。');
    await type('301');
    await pickRoom('301');
    expect(url()).toBe(`/workbench?room=${skyRoom.id}`);
    expect(right()).toContain('天晴大廈 301');
    await type('a2');
    expect(options()).toEqual(['A2 空房 山景大樓', 'A2 空房 海灣大樓']);
    expect(right()).toContain('請從左側選擇房間');
  });

  it('cuts search text to the 100 characters the backend accepts', async () => {
    await open('/workbench');
    // Characters outside the BMP take two UTF-16 units; the cut counts characters.
    searchBox().value = '𠀀'.repeat(101);
    searchBox().dispatchEvent(new InputEvent('input'));
    await vi.waitFor(() => expect(roomRequests.at(-1)?.['q']).toBe('𠀀'.repeat(100)));
    await stable();
    expect(roomUrls.at(-1)).toContain(`q=${encodeURIComponent('𠀀'.repeat(100))}&`);
    expect(left()).toContain('沒有符合條件的房間');
  });

  it('shows only the answer to the last search typed', async () => {
    await open('/workbench');
    const answers = new Map<string, Subject<HttpEvent<unknown>>>();
    roomReply = (request) => {
      answers.set(request.params.get('q')!, new Subject());
      return answers.get(request.params.get('q')!)!;
    };
    const answer = (items: RoomListItem[]) =>
      new HttpResponse({
        status: 200,
        body: { items: items.map(workbenchRow), page: 1, pageSize: 100, total: items.length },
      });
    searchBox().value = '1';
    searchBox().dispatchEvent(new InputEvent('input'));
    await vi.waitFor(() => expect(answers.has('1')).toBe(true));
    searchBox().value = '10';
    searchBox().dispatchEvent(new InputEvent('input'));
    await vi.waitFor(() => expect(answers.has('10')).toBe(true));
    expect(answers.get('1')!.observed).toBe(false);
    answers.get('10')!.next(answer([a10]));
    answers.get('10')!.complete();
    answers.get('1')!.next(answer([a2, a10, skyRoom]));
    await stable();
    expect(options()).toEqual(['A10 空房 山景大樓 已停用']);
  });

  it('opens an address with a property and a room on that room', async () => {
    await open(at(hill, space));
    expect(root.querySelector('[role=option][aria-selected=true]')?.textContent).toContain('車位2');
    expect(right()).toContain('山景大樓 車位2');
    expect(root.querySelector('nz-select')?.textContent).toContain('山景大樓');
  });

  it('matches IDs in upper case and sends only the listed ID', async () => {
    await open(`/workbench?property=${hill.id.toUpperCase()}&room=${a10.id.toUpperCase()}`);
    expect(roomRequests).toEqual([{ propertyId: hill.id, page: '1', pageSize: '100' }]);
    expect(right()).toContain('山景大樓 A10');
    await pickRoom('A2');
    expect(url()).toBe(at(hill, a2));
  });

  it.each([
    ['a malformed', 'x%2F..%2F1'],
    ['an unknown', '0193f0a0-0000-7000-8000-00000000ffff'],
  ])('shows 找不到此物業 for %s property without asking for rooms', async (_, id) => {
    await open(`/workbench?property=${id}&room=${a2.id}`);
    expect(left()).toContain('找不到此物業');
    expect(right()).toContain('找不到此房間');
    expect(roomRequests).toEqual([]);
    await pickProperty('大安花園');
    expect(url()).toBe(at(park));
    expect(left()).toContain('尚無房間');
  });

  it.each([
    ['a malformed', 'not-an-id'],
    ['an unknown', '0193f0b0-0000-7000-8000-00000000ffff'],
  ])('shows 找不到此房間 for %s room and keeps the list usable', async (_, id) => {
    await open(`/workbench?property=${hill.id}&room=${id}`);
    expect(right()).toContain('找不到此房間');
    expect(options()).toEqual(['A2 空房', 'A10 空房 已停用', '車位2 空房']);
    expect(root.querySelector('[role=option][aria-selected=true]')).toBeNull();
    expect(detailRequests).toEqual([]);
    await pickRoom('A2');
    expect(right()).toContain('山景大樓 A2');
  });

  it("shows another property's room on the right and keeps the list usable", async () => {
    await open(at(hill, skyRoom));
    expect(roomRequests).toContainEqual({ roomId: skyRoom.id, page: '1', pageSize: '100' });
    expect(right()).toContain('天晴大廈 301');
    expect(options()).toEqual(['A2 空房', 'A10 空房 已停用', '車位2 空房']);
    expect(root.querySelector('[role=option][aria-selected=true]')).toBeNull();
    expect(detailRequests).toEqual([skyRoom.id]);
    await pickRoom('A2');
    expect(right()).toContain('山景大樓 A2');
  });

  it("reopens another property's vacant room selected from search after rebuilding the page", async () => {
    await open(at(hill));
    await type('301');
    expect(options()).toEqual(['301 空房 天晴大廈']);
    await pickRoom('301');
    const address = url();
    expect(address).toBe(at(hill, skyRoom));
    expect(right()).toContain('天晴大廈 301');

    await harness.navigateByUrl('/properties');
    roomRequests = [];
    detailRequests = [];
    roomReply = (request) => {
      const items = request.params.get('roomId') === skyRoom.id ? [skyRoom] : rooms[hill.id];
      return response(items.map(workbenchRow));
    };
    const reopened = harness.navigateByUrl(address);
    await properties([hill, park, sky, tower]);
    await reopened;
    await stable();
    expect(roomRequests).toEqual([
      { propertyId: hill.id, page: '1', pageSize: '100' },
      { roomId: skyRoom.id, page: '1', pageSize: '100' },
    ]);
    expect(chosenProperty()).toBe('山景大樓');
    expect(searchBox().value).toBe('');
    expect(selectedText()).toBeUndefined();
    expect(detailRequests).toEqual([skyRoom.id]);
    expect(right()).toContain('天晴大廈 301');
    expect(details()[0]).toBe('狀態 啟用中');
  });

  it('shows the property list failure on the left and keeps the page', async () => {
    await open(at(hill), [list], false);
    (await vi.waitFor(() => http.expectOne((r) => r.url === '/api/v1/properties'))).flush(
      problem('無法載入物業清單。'),
      { status: 500, statusText: 'Error', headers: problemHeaders },
    );
    await stable();
    expect(left()).toContain('無法載入物業清單。');
    expect(right()).toContain('請從左側選擇房間');
    expect(root.querySelector('nz-select')).not.toBeNull();
  });

  it('shows the room list failure on the left and the dropdown still works', async () => {
    const error = problem('無法載入房間清單。');
    roomReply = () =>
      throwError(() => new HttpErrorResponse({ status: 500, error, headers: problemHeaders }));
    await open(at(hill, a2));
    expect(left()).toContain('無法載入房間清單。');
    expect(right()).toContain('請從左側選擇房間');
    roomReply = undefined;
    await pickProperty('天晴大廈（已結束代管）');
    expect(options()).toEqual(['301 空房']);
  });

  it.each([
    ['快到期', 'expiring'],
    ['空房', 'vacant'],
  ])('requests %s after a list failure', async (label, view) => {
    const error = problem('無法載入房間清單。');
    roomReply = () =>
      throwError(() => new HttpErrorResponse({ status: 500, error, headers: problemHeaders }));
    await open(at(hill));
    expect(left()).toContain(error.title);
    expect(right()).not.toContain(error.title);
    roomReply = undefined;
    const buttons = Array.from(root.querySelectorAll<HTMLElement>('nz-segmented label'));
    buttons.find((button) => button.textContent.trim() === label)!.click();
    await stable();
    expect(roomUrls.at(-1)?.split('?')[0]).toBe('/api/v1/workbench-rows');
    expect(roomRequests.at(-1)).toEqual({ propertyId: hill.id, view, page: '1', pageSize: '100' });
  });

  function leased(room: RoomListItem, daysToEnd: number): WorkbenchRow {
    return {
      ...workbenchRow(room),
      lease: {
        id: room.id,
        tenantName: '陳小華',
        status: 'expired',
        daysToEnd,
        hasNext: false,
        startDate: '2025-01-01',
        endDate: '2026-01-01',
      },
    };
  }

  const response = (items: WorkbenchRow[]) =>
    of(new HttpResponse({ body: { items, page: 1, pageSize: 100, total: items.length } }));
  const selectedText = () => root.querySelector('[role=option][aria-selected=true]')?.textContent;
  async function filter(label: string) {
    [...root.querySelectorAll<HTMLElement>('nz-segmented label')]
      .find((button) => button.textContent.trim() === label)!
      .click();
    await stable();
  }

  it('trims both widths of spaces and restores the property and view without q', async () => {
    await open(at(hill) + '&view=vacant');
    const requests = roomRequests.length;
    await type(' 　 ');
    expect(roomRequests).toHaveLength(requests);
    await type('　 301 　');
    expect(roomUrls.at(-1)?.split('?')[0]).toBe('/api/v1/workbench-rows');
    expect(roomRequests.at(-1)).toEqual({ q: '301', page: '1', pageSize: '100' });
    expect(left()).toContain('搜尋結果 1 筆');
    expect(options()).toEqual(['301 空房 天晴大廈']);
    expect(root.querySelector('nz-segmented .ant-segmented-item-selected')).toBeNull();
    await type('　 ');
    expect(roomRequests).toHaveLength(requests + 1);
    expect(chosenProperty()).toBe('山景大樓');
    expect(left()).toContain('空房 3 筆');
    expect(options()).toEqual(['A2 空房', 'A10 空房 已停用', '車位2 空房']);
  });

  it('puts the chosen property first without reordering other phone matches', async () => {
    await open(at(sky) + '&view=expiring');
    roomReply = () => response([leased(bayA2, -3), leased(skyRoom, -2), leased(a2, -1)]);
    await type('0928');
    expect(roomRequests.at(-1)).toEqual({ q: '0928', page: '1', pageSize: '100' });
    expect(left()).toContain('搜尋結果 3 筆');
    expect(options()).toEqual([
      '301 陳小華 天晴大廈 已到期 2 天',
      'A2 陳小華 海灣大樓 已到期 3 天',
      'A2 陳小華 山景大樓 已到期 1 天',
    ]);
    roomReply = undefined;
    await filter('空房');
    expect(searchBox().value).toBe('');
    expect(url()).toBe(at(sky) + '&view=vacant');
    expect(left()).toContain('空房 1 筆');
    expect(options()).toEqual(['301 空房']);
  });

  const first = leased(a2, -3);
  const second = leased(a2, -1);
  second.lease = {
    ...second.lease!,
    id: space.id,
    tenantName: '陳小明',
    startDate: '2026-01-02',
    endDate: '2026-12-01',
  };
  const address = at(hill) + '&view=all';
  const selectedAddress = address + '&lease=' + space.id + '&room=' + a2.id;
  function twoLeases(req: HttpRequest<unknown>) {
    if (req.params.has('roomId') || req.params.get('q') === '陳') return response([first, second]);
    if (req.params.has('view') || req.params.get('propertyId') === park.id) return response([]);
    return response([first]);
  }

  it('selects each lease separately and restores the prior search and lease on Back', async () => {
    TestBed.inject(Router).setUpLocationChangeListener();
    roomReply = twoLeases;
    await open(address + '&room=' + a2.id);
    expect(selectedText()).toContain('陳小華');
    await type('陳');
    expect(selectedText()).toContain('陳小華');
    await pickRoom('A2', 'A2 陳小明');
    expect(url()).toBe(selectedAddress);
    expect(selectedText()).toContain('陳小明');
    await pickRoom('A2', 'A2 陳小華');
    expect(url()).toBe(address + '&lease=' + a2.id + '&room=' + a2.id);
    expect(selectedText()).toContain('陳小華');
    await pickRoom('A2', 'A2 陳小明');
    await type('小華');
    expect(url()).toBe(address);
    expect(right()).toContain('請從左側選擇房間');
    expect(selectedText()).toBeUndefined();
    TestBed.inject(Location).back();
    await vi.waitFor(() => expect(url()).toBe(selectedAddress));
    await stable();
    expect(searchBox().value).toBe('陳');
    expect(selectedText()).toContain('陳小明');
    expect(right()).toContain('山景大樓 A2');
  });

  it.each(['filter', 'property'])(
    'clears both IDs with the %s in one history step',
    async (condition) => {
      TestBed.inject(Router).setUpLocationChangeListener();
      roomReply = twoLeases;
      const original = address + '&lease=' + a2.id + '&room=' + a2.id;
      await open(original);
      expect(right()).toContain('山景大樓 A2');
      if (condition === 'filter') await filter('空房');
      else await pickProperty('大安花園');
      expect(url()).toBe(
        condition === 'filter' ? at(hill) + '&view=vacant' : at(park) + '&view=all',
      );
      expect(right()).toContain('請從左側選擇房間');
      TestBed.inject(Location).back();
      await vi.waitFor(() => expect(url()).toBe(original));
      await stable();
      expect(selectedText()).toContain('陳小華');
      expect(right()).toContain('山景大樓 A2');
    },
  );

  it('opens a later lease outside the filter until the user changes conditions', async () => {
    roomReply = twoLeases;
    await open(selectedAddress.replace('view=all', 'view=vacant'));
    expect(roomRequests.some((r) => r['roomId'] === a2.id)).toBe(true);
    expect(selectedText()).toBeUndefined();
    expect(right()).toContain('山景大樓 A2');
    await filter('全部');
    expect(options()).toEqual(['A2 陳小華 已到期 3 天']);
    expect(url()).toBe(address);
    expect(right()).toContain('請從左側選擇房間');
  });

  it('shows loading while switching to a different filter', async () => {
    await open(at(hill));
    const pending = new Subject<HttpEvent<unknown>>();
    roomReply = () => pending;
    Array.from(root.querySelectorAll<HTMLElement>('nz-segmented label'))
      .find((button) => button.textContent.trim() === '空房')!
      .click();
    await vi.waitFor(() => expect(pending.observed).toBe(true));
    harness.fixture.detectChanges();
    expect(left()).toContain('正在讀取房間');
    pending.next(new HttpResponse({ body: { items: [], total: 0, page: 1, pageSize: 100 } }));
    pending.complete();
    await stable();
    expect(left()).toContain('沒有空房');
  });

  it('keeps the selection while loading and after a failed property change', async () => {
    await open(at(hill, a2));
    const pending = new Subject<HttpEvent<unknown>>();
    roomReply = () => pending;
    root.querySelector<HTMLElement>('nz-select .ant-select-selector')!.click();
    await stable();
    Array.from(document.querySelectorAll<HTMLElement>('nz-option-item'))
      .find((item) => item.textContent.trim() === '大安花園')!
      .click();
    await vi.waitFor(() => expect(pending.observed).toBe(true));
    harness.fixture.detectChanges();
    expect(left()).toContain('正在讀取房間');
    expect(url()).toBe(at(park, a2));
    expect(right()).toContain('山景大樓 A2');
    pending.error(failure(500, '無法載入房間清單。', 'internal'));
    await stable();
    expect(left()).toContain('無法載入房間清單。');
    expect(url()).toBe(at(park, a2));
    expect(right()).toContain('山景大樓 A2');
  });

  it('shows tenant and lease status from search before the scope arrives', async () => {
    const pending = new Subject<HttpEvent<unknown>>();
    const reply = (items: unknown[]) =>
      new HttpResponse({ body: { items, page: 1, pageSize: 100, total: 1 } });
    roomReply = (req) => (req.params.has('q') ? of(reply([leased(a2, -3)])) : pending);
    await open(at(hill), [list], false);
    await properties([hill]);
    searchBox().value = 'A2';
    searchBox().dispatchEvent(new InputEvent('input'));
    await vi.waitFor(() => {
      harness.fixture.detectChanges();
      expect(options()).toEqual(['A2 陳小華 山景大樓 已到期 3 天']);
    });
    pending.next(reply([leased(a2, -3)]));
    pending.complete();
    await stable();
    expect(options()).toEqual(['A2 陳小華 山景大樓 已到期 3 天']);
  });

  it('keeps the filtered view on back and reload and defaults unknown views to all', async () => {
    TestBed.inject(Router).setUpLocationChangeListener();
    await open(at(park) + '&view=unknown');
    expect(left()).toContain('全部 0 筆');
    expect(left()).toContain('尚無房間');
    await filter('快到期');
    const address = at(park) + '&view=expiring';
    expect(url()).toBe(address);
    await filter('空房');
    expect(left()).toContain('空房 0 筆');
    expect(left()).toContain('沒有空房');
    TestBed.inject(Location).back();
    await vi.waitFor(() => expect(url()).toBe(address));
    await stable();
    expect(left()).toContain('快到期 0 筆');
    await harness.navigateByUrl('/properties');
    await harness.navigateByUrl(address);
    await properties([park]);
    await stable();
    expect(left()).toContain('快到期 0 筆');
    expect(left()).toContain('沒有符合條件的房間或房客');
  });

  it.each(['vacant', 'expiring'])('shows no number match in %s', async (view) => {
    await open(at(hill) + '&view=' + view);
    await type('Z99');
    expect(left()).toContain('沒有符合條件的房間或房客');
    expect(left()).not.toContain('沒有空房');
    expect(left()).not.toContain(view === 'vacant' ? '空房 0 筆' : '快到期 0 筆');
    expect(left()).toContain('搜尋結果 0 筆');
  });

  it('keeps view on the next page and groups expiring leases in backend order', async () => {
    roomReply = (req) => {
      const page = Number(req.params.get('page'));
      const items = [towerRooms[1], towerRooms[0], ...towerRooms.slice(2)]
        .slice((page - 1) * 100, page * 100)
        .map((room) => leased(room, page === 1 ? -90 : -91));
      return of(new HttpResponse({ body: { items, page, pageSize: 100, total: 120 } }));
    };
    await open(at(tower) + '&view=expiring');
    expect(roomRequests.filter((req) => req['view'])).toEqual(
      everyPage.map((params) => ({ ...params, view: 'expiring', propertyId: tower.id })),
    );
    expect(left()).toContain('快到期 120 筆');
    expect(options().slice(0, 3)).toEqual([2, 1, 3].map((n) => `${n} 陳小華 已到期 90 天`));
    expect(headings()).toEqual(['已到期或 60 天內到期', '到期超過 90 天，尚未處理']);
  });

  it('shows only the rooms of the last property chosen', async () => {
    const answers = new Map<string, Subject<HttpEvent<unknown>>>();
    roomReply = (request) => {
      answers.set(request.params.get('propertyId')!, new Subject());
      return answers.get(request.params.get('propertyId')!)!;
    };
    const answer = (items: RoomListItem[]) =>
      new HttpResponse({
        status: 200,
        body: { items: items.map(workbenchRow), page: 1, pageSize: 100, total: 1 },
      });
    // Nothing waits for stability while rooms are loading: it would wait for them.
    await open(at(hill), [list], false);
    await properties([hill, park, sky, tower]);
    await vi.waitFor(() => expect(answers.has(hill.id)).toBe(true));
    harness.fixture.detectChanges();
    expect(left()).toContain('正在讀取房間');
    void TestBed.inject(Router).navigateByUrl(at(sky));
    await vi.waitFor(() => expect(answers.has(sky.id)).toBe(true));
    expect(answers.get(hill.id)!.observed).toBe(false);
    answers.get(sky.id)!.next(answer([skyRoom]));
    answers.get(sky.id)!.complete();
    answers.get(hill.id)!.next(answer([a2]));
    await stable();
    expect(options()).toEqual(['301 空房']);
  });

  it('keeps the address, hides the entry and shows the forbidden screen', async () => {
    await open(at(hill, a2), ['leasing.facility.list'], false);
    expect(url()).toBe(at(hill, a2));
    expect(workbenchLink()).toBeNull();
    expect(root.textContent).toContain('您沒有檢視此頁的權限');
    expect(root.querySelector('app-selectable-list')).toBeNull();
    expect(roomRequests).toEqual([]);
  });
  const cycles = () =>
    Array.from(
      root.querySelectorAll('nz-descriptions:nth-of-type(2) .ant-descriptions-item'),
      (i) => i.textContent.trim().replace(/\s+/g, ' '),
    );
  const colSpans = (block: number) =>
    Array.from(root.querySelectorAll(`nz-descriptions:nth-of-type(${block}) tr`), (row) =>
      Array.from(row.querySelectorAll('td'), (cell) => cell.colSpan),
    );
  const failure = (status: number, title: string, code: string) =>
    new HttpErrorResponse({
      ...{ status, headers: problemHeaders },
      error: { type: 'about:blank', title, status, code },
    });
  const answer = (item: RoomListItem) => new HttpResponse({ status: 200, body: detail(item) });

  // Clicks a room while its record may still be loading, so nothing waits for stability.
  async function select(number: string, item: RoomListItem) {
    Array.from(root.querySelectorAll<HTMLElement>('app-selectable-list [role=option]'))
      .find((row) => row.firstElementChild!.textContent.trim() === `${number} 空房`)!
      .click();
    await vi.waitFor(() => {
      harness.fixture.detectChanges();
      expect(detailRequests.at(-1)).toBe(item.id);
    });
  }

  function holdDetails() {
    const answers = new Map<string, Subject<HttpEvent<unknown>>>();
    detailReply = (id) => {
      answers.set(id, new Subject());
      return answers.get(id)!;
    };
    return answers;
  }

  it('shows every way to pay in the order given: the amount due over rent × months', async () => {
    await open(at(hill, a2));
    expect(detailRequests).toEqual([a2.id]);
    const title = root.querySelector('nz-descriptions:nth-of-type(2) .ant-descriptions-title');
    expect(title?.textContent.trim()).toBe('每期應繳（月租金 × 計費月數）');
    expect(cycles()).toEqual([
      '年繳 $92,000 $8,000 × 11.5',
      '半年繳 $49,200 $8,200 × 6',
      '季繳 $24,900 $8,300 × 3',
      '月繳 $8,500 $8,500 × 1',
    ]);
    const contents = root.querySelectorAll(
      'nz-descriptions:nth-of-type(2) .ant-descriptions-item-content',
    );
    for (const content of Array.from(contents)) {
      const amount = content.querySelector('strong')!;
      const formula = content.querySelector('.ant-typography-secondary')!;
      // Both lines in one element, so they stack instead of sitting side by side.
      expect(amount.parentElement).toBe(formula.parentElement);
      expect(amount.parentElement!.parentElement).toBe(content);
    }
    // Four cells a row in both blocks, so the ways to pay line up under the details.
    expect(colSpans(1)).toEqual([
      [1, 1, 1, 1],
      [2, 2],
    ]);
    expect(colSpans(2)).toEqual([[1, 1, 1, 1]]);
  });

  it('lists facilities in the given order, marks inactive ones and keeps the note on its lines', async () => {
    await open(at(hill, a2));
    expect(details()).toEqual([
      ...['狀態 啟用中', '房型 套房', '樓層 2 樓', '坪數 8.25 坪'],
      '設備 冷氣、第四台（已停用）、書桌',
      '備註 靠電梯，窗戶朝東。 陽台不得加裝鐵窗。 押金兩個月。',
    ]);
    const note = root.querySelectorAll('.ant-descriptions-item-content')[5];
    expect(note.querySelectorAll('br')).toHaveLength(2);
    expect(note.textContent).not.toContain('\r');
  });

  it('shows 尚無繳法 for a room without rents and a single way to pay on its own', async () => {
    await open(at(hill, space));
    expect(cycles()).toEqual(['繳法 尚無繳法']);
    await pickRoom('A10');
    expect(cycles()).toEqual(['月繳 $12,800 $12,800 × 1']);
  });

  it('shows 找不到此房間 for a room that is gone and keeps the list usable', async () => {
    detailReply = (id) =>
      id === a10.id
        ? throwError(() => failure(404, '找不到此房間', 'leasing.room_not_found'))
        : of(answer(a2));
    await open(at(hill, a10));
    expect(right()).toContain('山景大樓 A10');
    expect(right()).toContain('找不到此房間');
    expect(cycles()).toEqual([]);
    await pickRoom('A2');
    expect(cycles()).toHaveLength(4);
  });

  it("shows the backend's amount due and order as they come, computing and sorting nothing", async () => {
    // Neither amount is rent × months, and monthly comes before annual.
    const odd: Room = {
      ...detail(a2),
      rents: [rent('monthly', 8500, 2, 9999), rent('annual', 8000, 23, 12345)],
    };
    detailReply = () => of(new HttpResponse({ status: 200, body: odd }));
    await open(at(hill, a2));
    expect(cycles()).toEqual(['月繳 $9,999 $8,500 × 1', '年繳 $12,345 $8,000 × 11.5']);
  });

  it('shows no permission inside the panel when the room may not be viewed', async () => {
    // Only leasing.room.list: the backend refuses GET /rooms/{id}.
    detailReply = (id) =>
      id === a2.id ? throwError(() => failure(403, '沒有權限', 'forbidden')) : of(answer(a10));
    await open(at(hill, a2));
    expect(right()).toContain('山景大樓 A2');
    expect(right()).toContain('您沒有檢視此頁的權限');
    expect(cycles()).toEqual([]);
    expect(root.querySelector('app-selectable-list')).not.toBeNull();
    expect(options()).toEqual(['A2 空房', 'A10 空房 已停用', '車位2 空房']);
    await pickRoom('A10');
    expect(url()).toBe(at(hill, a10));
    expect(cycles()).toEqual(['月繳 $12,800 $12,800 × 1']);
  });

  it('keeps the list usable while the room loads and after it failed', async () => {
    const answers = holdDetails();
    await open(at(hill));
    await select('A2', a2);
    expect(right()).toContain('山景大樓 A2');
    expect(right()).toContain('載入中');
    expect(options()).toEqual(['A2 空房', 'A10 空房 已停用', '車位2 空房']);
    await select('A10', a10);
    answers.get(a10.id)!.error(failure(500, '無法載入房間資料。', 'internal'));
    await stable();
    expect(right()).toContain('無法載入房間資料。');
    expect(cycles()).toEqual([]);
    detailReply = undefined;
    await pickRoom('A2');
    expect(cycles()).toHaveLength(4);
  });

  it('shows only the room clicked last, never the rents of another', async () => {
    const answers = holdDetails();
    await open(at(hill));
    await select('A2', a2);
    await select('A10', a10);
    expect(answers.get(a2.id)!.observed).toBe(false);
    answers.get(a10.id)!.next(answer(a10));
    answers.get(a10.id)!.complete();
    answers.get(a2.id)!.next(answer(a2));
    await stable();
    expect(right()).toContain('山景大樓 A10');
    expect(cycles()).toEqual(['月繳 $12,800 $12,800 × 1']);
    await select('A2', a2);
    expect(right()).toContain('山景大樓 A2');
    expect(right()).toContain('載入中');
    expect(cycles()).toEqual([]);
    answers.get(a2.id)!.next(answer(a2));
    answers.get(a2.id)!.complete();
    await stable();
    expect(cycles()).toHaveLength(4);
  });

  it('clears the omitted room and shows it again after reloading its address', async () => {
    await open(at(hill, a2));
    await type('車位');
    expect(options()).toEqual(['車位2 空房 山景大樓']);
    expect(cycles()).toHaveLength(0);
    await harness.navigateByUrl('/properties');
    detailRequests = [];
    const reopened = harness.navigateByUrl(at(hill, a2));
    await properties([hill, park, sky, tower]);
    await reopened;
    await stable();
    expect(detailRequests).toEqual([a2.id]);
    expect(right()).toContain('山景大樓 A2');
    expect(cycles()).toHaveLength(4);
  });
});
