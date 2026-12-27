import { HttpErrorResponse } from '@angular/common/http';
import { Component, signal } from '@angular/core';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { By } from '@angular/platform-browser';
import { NzTableComponent, NzTableModule } from 'ng-zorro-antd/table';
import { NzTagModule } from 'ng-zorro-antd/tag';

import { ListTable } from '../list/list-table';
import { RowActions } from '../list/row-actions';
import { Panel } from '../panel/panel';
import { PanelActions } from '../panel/panel-actions';
import { PanelTable } from './panel-table';

const rooms = Array.from({ length: 12 }, (_, index) => ({
  name: 'Room ' + index,
  floor: index + 1,
}));

@Component({
  imports: [Panel, PanelActions, PanelTable, ListTable, RowActions, NzTableModule, NzTagModule],
  template: `
    <app-panel title="房間">
      @if (canAdd()) {
        <button *appPanelActions type="button" (click)="add()">新增房間</button>
      }
      <app-panel-table [rows]="rows()" [loading]="loading()" [error]="error()" emptyText="尚無房間">
        <ng-container *appListTable>
          <thead>
            <tr>
              <th>名稱</th>
              <th nzWidth="120px" nzAlign="right">樓層</th>
              <th nzWidth="96px">狀態</th>
              <th nzWidth="160px">操作</th>
            </tr>
          </thead>
          <tbody>
            @for (room of rows(); track room.name) {
              <tr>
                <td>{{ room.name.toUpperCase() }}</td>
                <td nzAlign="right">{{ room.floor }}</td>
                <td><nz-tag nzColor="success">有效</nz-tag></td>
                <td>
                  <app-row-actions>
                    <button type="button" (click)="edit(room.name)">編輯</button>
                    <button type="button">複製</button>
                    <button type="button">刪除</button>
                  </app-row-actions>
                </td>
              </tr>
            }
          </tbody>
        </ng-container>
      </app-panel-table>
    </app-panel>
  `,
})
class Host {
  readonly rows = signal(rooms);
  readonly loading = signal(false);
  readonly error = signal<unknown>(undefined);
  readonly canAdd = signal(true);
  readonly add = vi.fn();
  readonly edit = vi.fn();
}

describe('PanelTable', () => {
  let fixture: ComponentFixture<Host>;
  let element: HTMLElement;

  beforeEach(async () => {
    fixture = TestBed.createComponent(Host);
    await fixture.whenStable();
    element = fixture.nativeElement;
  });

  it('shows every row beyond the default page size without a pager', () => {
    const table = fixture.debugElement.query(By.directive(NzTableComponent))
      .componentInstance as NzTableComponent<unknown>;
    expect(table.nzSize).toBe('middle');
    expect(table.nzTableLayout).toBe('fixed');
    expect(table.nzData).toEqual(rooms);
    expect(table.nzFrontPagination).toBe(false);
    expect(table.nzShowPagination).toBe(false);
    expect(element.querySelector('nz-pagination')).toBeNull();
    const rows = element.querySelectorAll('tbody tr.ant-table-row');
    expect(rows).toHaveLength(12);
    expect(rows[11].querySelector('td')?.textContent).toBe('ROOM 11');
  });

  it('limits scrolling to 480px only when rows are present', async () => {
    const host = fixture.componentInstance;
    const table = fixture.debugElement.query(By.directive(NzTableComponent))
      .componentInstance as NzTableComponent<unknown>;
    expect(table.nzScroll.y).toBe('480px');
    host.rows.set([]);
    await fixture.whenStable();
    expect(table.nzScroll.y).toBeUndefined();
    host.loading.set(true);
    await fixture.whenStable();
    expect(table.nzScroll.y).toBeUndefined();
    host.rows.set(rooms);
    await fixture.whenStable();
    expect(table.nzScroll.y).toBe('480px');
  });

  it('keeps list density, fixed layout, numeric alignment and status tags', () => {
    expect(element.querySelector('.ant-table-middle table')?.getAttribute('style')).toContain(
      'table-layout: fixed',
    );
    for (const cell of ['th', 'tr.ant-table-row td']) {
      expect(element.querySelector<HTMLElement>(cell + ':nth-child(2)')?.style.textAlign).toBe(
        'right',
      );
    }
    expect(
      element.querySelector('tr.ant-table-row td nz-tag.ant-tag-success')?.textContent,
    ).toContain('有效');
  });

  it('keeps three row actions bound to their row', () => {
    const lastCell = element.querySelector(
      'nz-table tbody tr.ant-table-row:last-child td.ant-table-cell:last-child',
    );
    expect(lastCell?.querySelector(':scope > app-row-actions')).toBeTruthy();
    const actions = element.querySelectorAll('tbody tr:last-child app-row-actions button');
    expect([...actions].map((action) => action.textContent)).toEqual(['編輯', '複製', '刪除']);
    (actions[0] as HTMLButtonElement).click();
    expect(fixture.componentInstance.edit).toHaveBeenCalledWith('Room 11');
  });

  it('distinguishes an initial load from an empty result', async () => {
    const host = fixture.componentInstance;
    host.rows.set([]);
    host.loading.set(true);
    await fixture.whenStable();
    expect(element.querySelector('tbody')?.textContent).toContain('載入中');
    expect(element.textContent).not.toContain('尚無房間');

    host.loading.set(false);
    await fixture.whenStable();
    expect(element.querySelector('tbody')?.textContent).toContain('尚無房間');
  });

  it('keeps existing rows under the loading overlay', async () => {
    fixture.componentInstance.loading.set(true);
    await fixture.whenStable();
    expect(element.querySelector('nz-table .ant-spin-spinning')).not.toBeNull();
    expect(element.querySelectorAll('tbody tr.ant-table-row')).toHaveLength(12);
  });

  it('shows the forbidden state for a denied request', async () => {
    fixture.componentInstance.error.set(new HttpErrorResponse({ status: 403 }));
    await fixture.whenStable();
    expect(element.querySelector('app-view-state nz-result')?.textContent).toContain(
      '您沒有檢視此頁的權限',
    );
    expect(element.querySelector('nz-table')).toBeNull();
  });

  it('replaces the table on failure and restores it on recovery', async () => {
    fixture.componentInstance.error.set(new Error());
    await fixture.whenStable();
    expect(element.querySelector('app-view-state nz-alert')?.textContent).toContain('系統發生錯誤');
    expect(element.querySelector('nz-table')).toBeNull();

    fixture.componentInstance.error.set(undefined);
    await fixture.whenStable();
    expect(element.querySelector('app-view-state')).toBeNull();
    expect(element.querySelectorAll('tbody tr.ant-table-row')).toHaveLength(12);
  });

  it('shows the empty text and keeps the optional panel action usable', async () => {
    const host = fixture.componentInstance;
    host.rows.set([]);
    await fixture.whenStable();
    expect(element.querySelector('tbody')?.textContent).toContain('尚無房間');
    expect(element.querySelectorAll('app-panel')).toHaveLength(1);
    const buttons = element.querySelectorAll<HTMLButtonElement>('.ant-card-head button');
    expect(buttons).toHaveLength(1);
    buttons[0].click();
    expect(host.add).toHaveBeenCalledOnce();

    host.canAdd.set(false);
    host.rows.set(rooms);
    await fixture.whenStable();
    expect(element.querySelector('.ant-card-extra')).toBeNull();
    expect(element.querySelector('tbody')?.textContent).not.toContain('尚無房間');
    expect(element.querySelectorAll('tbody tr.ant-table-row')).toHaveLength(12);
  });
});
