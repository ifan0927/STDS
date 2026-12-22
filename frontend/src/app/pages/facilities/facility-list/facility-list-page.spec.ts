import { TestBed } from '@angular/core/testing';
import { provideRouter, Router, withComponentInputBinding } from '@angular/router';
import { RouterTestingHarness } from '@angular/router/testing';

import { FacilityListPage } from './facility-list-page';
import { facilityWalkthrough } from './facility-walkthrough';

describe('FacilityListPage', () => {
  let harness: RouterTestingHarness;
  let root: HTMLElement;

  beforeEach(async () => {
    TestBed.configureTestingModule({
      providers: [
        provideRouter(
          [{ path: 'facilities', component: FacilityListPage }],
          withComponentInputBinding(),
        ),
      ],
    });
    harness = await RouterTestingHarness.create();
  });

  async function open(query = '') {
    await harness.navigateByUrl('/facilities' + query);
    await harness.fixture.whenStable();
    root = harness.routeNativeElement!;
  }

  function cells(selector: string) {
    return Array.from(root.querySelectorAll(selector), (cell) => cell.textContent.trim());
  }

  it('shows both lists in one table with no row actions', async () => {
    await open();
    expect(cells('th')).toEqual(['名稱', '清單', '狀態']);
    expect(cells('tbody td:nth-child(2)')).toEqual([
      ...Array(7).fill('房間設備'),
      ...Array(13).fill('公共設施'),
    ]);
    expect(cells('tbody nz-tag')).toEqual(Array(20).fill('使用中'));
    expect(root.querySelector('tbody button, tbody a')).toBeNull();

    root.querySelector<HTMLElement>('.ant-pagination-next button')!.click();
    await harness.fixture.whenStable();
    expect(TestBed.inject(Router).url).toBe('/facilities?page=2');
    expect(cells('td')).toEqual(['電梯', '公共設施', '使用中', '其他', '公共設施', '使用中']);
  });

  it.each([
    ['room', 7, '房間設備'],
    ['public', 15, '公共設施'],
  ] as const)('filters by %s and active status', async (category, count, label) => {
    await open('?category=' + category + '&status=active');
    expect(cells('td:nth-child(2)')).toEqual(Array(count).fill(label));
  });

  it('shows only matching statuses and includes both under 全部', async () => {
    const { listFacilities } = facilityWalkthrough;
    const mixed = [
      { name: '書桌', category: 'room', status: 'active' },
      { name: '舊書桌', category: 'room', status: 'inactive' },
    ] as const;
    const source = vi
      .spyOn(facilityWalkthrough, 'listFacilities')
      .mockImplementation((query, state) => listFacilities(query, state, mixed));
    try {
      await open('?status=active');
      expect(cells('td:first-child')).toEqual(['書桌']);
      await open('?status=inactive');
      expect(cells('td:first-child')).toEqual(['舊書桌']);
      expect(cells('tbody nz-tag')).toEqual(['已停用']);
      await open();
      expect(cells('td:first-child')).toEqual(['書桌', '舊書桌']);
      expect(cells('tbody nz-tag')).toEqual(['使用中', '已停用']);
    } finally {
      source.mockRestore();
    }
  });

  it('searches by part of the name within the selected list and clears all conditions', async () => {
    await open('?category=public');
    const input = root.querySelector<HTMLInputElement>('input[type="search"]')!;
    input.value = ' 冷氣 ';
    input.dispatchEvent(new KeyboardEvent('keyup', { key: 'Enter' }));
    await harness.fixture.whenStable();
    expect(cells('td')).toEqual(['冷氣機', '公共設施', '使用中']);

    root.querySelector<HTMLButtonElement>('[listFilters] > button:last-child')!.click();
    await harness.fixture.whenStable();
    expect(input.value).toBe('');
    expect(TestBed.inject(Router).url).toBe('/facilities');
    expect(cells('td:first-child')).toContain('冷氣');
  });

  it('returns to page one when selecting 已停用 and shows the empty state', async () => {
    await open('?page=2');
    const inactive = Array.from(root.querySelectorAll('label')).find((label) =>
      label.textContent.includes('已停用'),
    );
    inactive!.click();
    await harness.fixture.whenStable();
    expect(TestBed.inject(Router).url).toBe('/facilities?status=inactive');
    expect(root.textContent).toContain('沒有符合條件的設施');
  });

  it.each([
    ['error', '系統發生錯誤'],
    ['forbidden', '您沒有檢視此頁的權限'],
  ])('keeps filters and replaces the table on %s', async (state, message) => {
    await open('?walkthrough=' + state);
    expect(root.querySelector('[listFilters]')).not.toBeNull();
    expect(root.querySelector('nz-table')).toBeNull();
    expect(root.textContent).toContain(message);
  });
});
