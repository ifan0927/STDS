import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { provideRouter, Router, withComponentInputBinding } from '@angular/router';
import { RouterTestingHarness } from '@angular/router/testing';

import {
  HomeOutline,
  LogoutOutline,
  MenuFoldOutline,
  PlusOutline,
  TeamOutline,
  UserOutline,
} from '@ant-design/icons-angular/icons';
import { provideNzIcons } from 'ng-zorro-antd/icon';

import { routes } from '../../../app.routes';

const list = 'leasing.facility.list';
const create = 'leasing.facility.create';

describe('PartyListPage', () => {
  let harness: RouterTestingHarness;
  let root: HTMLElement;
  let http: HttpTestingController;

  beforeEach(async () => {
    TestBed.configureTestingModule({
      providers: [
        provideRouter(routes, withComponentInputBinding()),
        provideHttpClient(),
        provideHttpClientTesting(),
        provideNzIcons([
          HomeOutline,
          LogoutOutline,
          MenuFoldOutline,
          PlusOutline,
          TeamOutline,
          UserOutline,
        ]),
      ],
    });
    http = TestBed.inject(HttpTestingController);
    harness = await RouterTestingHarness.create();
  });

  afterEach(() => http.verify());

  async function open(allowedActions = [list]) {
    const navigation = harness.navigateByUrl('/parties');
    (await vi.waitFor(() => http.expectOne('/api/v1/me'))).flush({ allowedActions });
    await navigation;
    await harness.fixture.whenStable();
    root = harness.routeNativeElement!;
  }

  function rows() {
    return Array.from(root.querySelectorAll('tbody tr'), (row) =>
      Array.from(row.querySelectorAll('td'), (cell) =>
        cell.textContent.trim().replace(/\s+/g, ' '),
      ),
    );
  }

  async function click(selector: string, text = '') {
    const target = Array.from(root.querySelectorAll<HTMLElement>(selector)).find((element) =>
      element.textContent.includes(text),
    );
    target!.click();
    await harness.fixture.whenStable();
  }

  async function search(q: string) {
    root.querySelector<HTMLInputElement>('input[type=search]')!.value = q;
    await click('button', '搜尋');
  }

  it('hides the menu link and shows the forbidden screen even with create access', async () => {
    await open([create, 'platform.user.list']);
    expect(root.querySelector('nav a[href="/parties"]')).toBeNull();
    expect(root.textContent).toContain('您沒有檢視此頁的權限');
    expect(root.textContent).not.toContain('新增客戶');
    expect(root.querySelector('app-list')).toBeNull();
  });

  it.each([true, false])('shows a standalone link and gates create (%s)', async (allowed) => {
    await open(allowed ? [list, create] : [list]);
    const link = root.querySelector('nav a[href="/parties"]');
    expect(link?.textContent.trim()).toBe('客戶');
    expect(link?.closest('[nz-submenu]')).toBeNull();
    expect(root.querySelector('[pageActions]')?.textContent.trim()).toBe(
      allowed ? '新增客戶' : undefined,
    );
  });

  it('keeps the full 50-character name in the cell title', async () => {
    await open();
    const cells = Array.from(root.querySelectorAll<HTMLTableCellElement>('tbody td:first-child'));
    const cell = cells.find((item) => item.textContent.trim().length === 50);
    expect(cell).toBeDefined();
    expect(cell!.title).toBe(cell!.textContent.trim());
  });

  it('shows the first phone, count, missing value and only row-granted edits', async () => {
    await open();
    expect(rows()).toContainEqual(['李小華', '個人', '—', '編輯']);
    expect(rows()).toContainEqual(['王小明', '個人', '0912-345-678 等 2 筆', '編輯']);
    expect(rows()).toContainEqual(['王小明', '個人', '0933-111-222', '']);
    expect(rows().find(([name]) => name.length === 50)).toEqual([
      expect.stringContaining('三和'),
      '公司',
      '02-2765-1101 等 5 筆',
      '編輯',
    ]);
  });

  it('finds both namesakes and matches any phone with or without dashes', async () => {
    await open();
    await search('王小明');
    expect(rows().map(([name]) => name)).toEqual(['王小明', '王小明']);
    for (const q of ['0912-345-678', '0912345678', '0223456789']) {
      await search(q);
      expect(rows()).toEqual([['王小明', '個人', '0912-345-678 等 2 筆', '編輯']]);
    }
  });

  it('combines category and search and clears both after an empty result', async () => {
    await open();
    const initial = rows();
    await click('label', '個人');
    expect(rows().map((row) => row[1])).toEqual(Array(20).fill('個人'));
    await click('label', '公司');
    expect(rows().map((row) => row[1])).toEqual(['公司', '公司']);
    await search('王小明');
    expect(root.textContent).toContain('沒有符合條件的客戶');
    await click('button', '清除');
    expect(root.querySelector<HTMLInputElement>('input[type=search]')!.value).toBe('');
    expect(TestBed.inject(Router).url).toBe('/parties');
    expect(rows()).toEqual(initial);
  });

  it('pages through all names in order and returns to the first twenty', async () => {
    await open();
    const first = rows();
    expect(first).toHaveLength(20);
    await click('.ant-pagination-next button');
    expect(rows()).toHaveLength(6);
    const names = [...first, ...rows()].map(([name]) => name);
    expect(names).toEqual([...names].sort((a, b) => a.localeCompare(b, 'zh-TW')));
    await click('.ant-pagination-prev button');
    expect(rows()).toEqual(first);
  });
});
