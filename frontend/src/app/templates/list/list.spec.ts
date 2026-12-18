import { HttpErrorResponse, HttpHeaders } from '@angular/common/http';
import { Component, signal } from '@angular/core';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { NzTableModule, NzTableSortOrder } from 'ng-zorro-antd/table';

import { List } from './list';
import { ListTable } from './list-table';

interface Room {
  id: string;
  name: string;
  floor: number;
}

const rooms: Room[] = [
  { id: 'r1', name: 'Rose', floor: 3 },
  { id: 'r2', name: 'Iris', floor: 12 },
];

@Component({
  imports: [List, ListTable, NzTableModule],
  // The cells call Room's own methods: with strict templates, they compile
  // only because `room` is a Room.
  template: `
    <app-list
      [rows]="rows()"
      [total]="total()"
      [page]="1"
      [pageSize]="10"
      [loading]="loading()"
      [error]="error()"
      emptyText="沒有符合條件的房間"
      (pageChange)="pages.push($event)"
    >
      <input listFilters aria-label="搜尋" />
      <ng-container *appListTable>
        <thead>
          <tr>
            <th
              [nzSortFn]="true"
              [nzSortDirections]="['ascend', 'descend']"
              [nzSortOrder]="sortOrder()"
              (nzSortOrderChange)="sorts.push($event)"
            >
              名稱
            </th>
            <th>樓層</th>
          </tr>
        </thead>
        <tbody>
          @for (room of rows(); track room.id) {
            <tr>
              <td>{{ room.name.toUpperCase() }}</td>
              <td>{{ room.floor.toFixed(1) }}</td>
            </tr>
          }
        </tbody>
      </ng-container>
    </app-list>
  `,
})
class Host {
  readonly rows = signal<Room[]>(rooms);
  readonly total = signal(2);
  readonly loading = signal(false);
  readonly error = signal<unknown>(undefined);
  readonly sortOrder = signal<NzTableSortOrder>(null);
  readonly pages: number[] = [];
  readonly sorts: (string | null)[] = [];
}

// A list whose page switches between two tables, e.g. two views of the same rows.
@Component({
  imports: [List, ListTable, NzTableModule],
  template: `
    <app-list
      [rows]="rows"
      [total]="2"
      [page]="1"
      [pageSize]="10"
      [loading]="false"
      [error]="undefined"
      emptyText="沒有符合條件的房間"
    >
      @if (byFloor()) {
        <ng-container *appListTable>
          <thead>
            <tr>
              <th>樓層</th>
            </tr>
          </thead>
          <tbody>
            @for (room of rows; track room.id) {
              <tr>
                <td>{{ room.floor }}</td>
              </tr>
            }
          </tbody>
        </ng-container>
      } @else {
        <ng-container *appListTable>
          <thead>
            <tr>
              <th>名稱</th>
            </tr>
          </thead>
          <tbody>
            @for (room of rows; track room.id) {
              <tr>
                <td>{{ room.name }}</td>
              </tr>
            }
          </tbody>
        </ng-container>
      }
    </app-list>
  `,
})
class SwitchingHost {
  readonly rows = rooms;
  readonly byFloor = signal(false);
}

function problem(status: number, title: string): HttpErrorResponse {
  return new HttpErrorResponse({
    status,
    headers: new HttpHeaders({ 'Content-Type': 'application/problem+json' }),
    error: { type: 'about:blank', title, status, code: 'platform.test' },
  });
}

describe('List', () => {
  let fixture: ComponentFixture<Host>;
  let host: Host;

  async function render(changes: Partial<{ rows: Room[]; total: number; error: unknown }> = {}) {
    fixture = TestBed.createComponent(Host);
    host = fixture.componentInstance;
    if (changes.rows) host.rows.set(changes.rows);
    if (changes.total !== undefined) host.total.set(changes.total);
    if (changes.error !== undefined) host.error.set(changes.error);
    await fixture.whenStable();
    return fixture.nativeElement as HTMLElement;
  }

  function cells(list: HTMLElement): string[][] {
    return [...list.querySelectorAll('tbody tr.ant-table-row')].map((row) =>
      [...row.querySelectorAll('td')].map((td) => td.textContent?.trim() ?? ''),
    );
  }

  it('shows the page’s header and rows as the table’s', async () => {
    const list = await render();
    expect(list.querySelector('thead.ant-table-thead th.ant-table-cell')?.textContent?.trim()).toBe(
      '名稱',
    );
    expect(cells(list)).toEqual([
      ['ROSE', '3.0'],
      ['IRIS', '12.0'],
    ]);
  });

  it('shows the other table when the page switches to it', async () => {
    const switching = TestBed.createComponent(SwitchingHost);
    await switching.whenStable();
    const list = switching.nativeElement as HTMLElement;
    const headers = () =>
      [...list.querySelectorAll('thead.ant-table-thead th.ant-table-cell')].map((th) =>
        th.textContent?.trim(),
      );
    expect(headers()).toEqual(['名稱']);
    expect(cells(list)).toEqual([['Rose'], ['Iris']]);

    switching.componentInstance.byFloor.set(true);
    await switching.whenStable();
    expect(headers()).toEqual(['樓層']);
    expect(cells(list)).toEqual([['3'], ['12']]);
  });

  it('shows the filters above the table', async () => {
    const list = await render();
    const filters = list.querySelector('[listFilters]');
    const table = list.querySelector('nz-table');
    expect(filters).not.toBeNull();
    expect(!!(filters!.compareDocumentPosition(table!) & Node.DOCUMENT_POSITION_FOLLOWING)).toBe(
      true,
    );
  });

  it('says so when no record matches', async () => {
    const list = await render({ rows: [], total: 0 });
    expect(list.querySelector('tbody')?.textContent).toContain('沒有符合條件的房間');
  });

  it('keeps the current rows under the loading overlay', async () => {
    const list = await render();
    host.loading.set(true);
    await fixture.whenStable();
    expect(list.querySelector('nz-table .ant-spin-spinning')).not.toBeNull();
    expect(cells(list)).toEqual([
      ['ROSE', '3.0'],
      ['IRIS', '12.0'],
    ]);
  });

  it.each<[string, unknown, string, string]>([
    ['the failure', problem(503, '系統忙碌中'), 'nz-alert', '系統忙碌中'],
    ['no permission', problem(403, '沒有權限'), 'nz-result', '您沒有檢視此頁的權限'],
  ])('shows %s in place of the table and keeps the filters', async (_, error, selector, text) => {
    const list = await render({ error });
    expect(list.querySelector(`app-view-state ${selector}`)?.textContent).toContain(text);
    expect(list.querySelector('nz-table')).toBeNull();
    expect(list.querySelector('[listFilters]')).not.toBeNull();
  });

  it('shows the table again once loading succeeds', async () => {
    const list = await render({ error: problem(503, '系統忙碌中') });
    host.error.set(undefined);
    await fixture.whenStable();
    expect(list.querySelector('app-view-state')).toBeNull();
    expect(cells(list)).toEqual([
      ['ROSE', '3.0'],
      ['IRIS', '12.0'],
    ]);
  });

  it('reports the page the person picks', async () => {
    const list = await render({ total: 25 });
    list.querySelector<HTMLElement>('nz-pagination li[title="2"]')!.click();
    expect(host.pages).toEqual([2]);
  });

  it('reports the sort order of a clicked header', async () => {
    const list = await render();
    const header = list.querySelector<HTMLElement>('th.ant-table-column-has-sorters')!;
    expect(header.textContent?.trim()).toBe('名稱');

    header.click();
    expect(host.sorts).toEqual(['ascend']);
  });

  it('shows the sort order it is given, and the next one on a click', async () => {
    const list = await render();
    const header = list.querySelector<HTMLElement>('th.ant-table-column-has-sorters')!;
    expect(header.classList).not.toContain('ant-table-column-sort');

    host.sortOrder.set('descend');
    await fixture.whenStable();
    expect(header.classList).toContain('ant-table-column-sort');
    expect(header.querySelector('.ant-table-column-sorter-down.active')).not.toBeNull();

    header.click();
    expect(host.sorts).toEqual(['ascend']);
  });
});
