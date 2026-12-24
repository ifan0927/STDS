import { Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { NzTableModule } from 'ng-zorro-antd/table';

import { PanelTable } from '../panel-table/panel-table';
import { ListColumn, ListColumns } from './list-columns';
import { ListTable } from './list-table';

@Component({
  imports: [ListColumn, ListColumns, NzTableModule],
  template: `
    <nz-table nzTableLayout="fixed" [nzData]="[]">
      <thead>
        <tr appListColumns>
          <th [appColumn]="type()">Value</th>
          @if (email()) {
            <th appColumn="freeText">Email</th>
          }
          <th appColumn="status">Status</th>
          @if (actions()) {
            <th appColumn="twoActions">Actions</th>
          }
        </tr>
      </thead>
    </nz-table>
  `,
})
class Host {
  readonly type = signal<ReturnType<ListColumn['type']>>('name');
  readonly email = signal(false);
  readonly actions = signal(true);
}

@Component({
  imports: [PanelTable, ListTable, ListColumn, ListColumns, NzTableModule],
  template: `
    <app-panel-table [rows]="[]" [loading]="false" [error]="undefined" emptyText="No records">
      <ng-container *appListTable>
        <thead>
          <tr appListColumns>
            <th appColumn="name">Name</th>
            <th appColumn="status">Status</th>
            <th appColumn="oneAction">Actions</th>
          </tr>
        </thead>
      </ng-container>
    </app-panel-table>
  `,
})
class PanelTableHost {}

@Component({
  imports: [ListColumn, ListColumns],
  template: `
    <table>
      <thead>
        <tr appListColumns>
          <th appColumn="code" [appColumnWidth]="200" appColumnReason="Includes site prefix">
            Code
          </th>
          <th appColumn [appColumnWidth]="240" appColumnReason="Two references per cell">
            References
          </th>
          @if (actions()) {
            <th appColumn="oneAction">Actions</th>
          }
        </tr>
      </thead>
    </table>
  `,
})
class OverrideHost {
  readonly actions = signal(true);
}

describe('ListColumns', () => {
  it('overrides typed and untyped widths until the last column needs the spare space', async () => {
    const fixture = TestBed.createComponent(OverrideHost);
    const root = fixture.nativeElement as HTMLElement;
    const widths = () => Array.from(root.querySelectorAll('th'), (th) => th.style.width);
    await fixture.whenStable();
    expect(widths()).toEqual(['200px', '240px', '']);
    fixture.componentInstance.actions.set(false);
    await fixture.whenStable();
    expect(widths()).toEqual(['200px', '']);
  });

  it('applies widths through app-panel-table and leaves the last projected column flexible', async () => {
    const fixture = TestBed.createComponent(PanelTableHost);
    await fixture.whenStable();
    const root = fixture.nativeElement as HTMLElement;
    const table = root.querySelector<HTMLTableElement>('app-panel-table table');
    expect(table?.style.tableLayout).toBe('fixed');
    const headers = root.querySelectorAll<HTMLElement>('app-panel-table table thead th');
    expect(Array.from(headers, (header) => header.style.width)).toEqual(['320px', '96px', '']);
  });

  function render() {
    const fixture = TestBed.createComponent(Host);
    const root = fixture.nativeElement as HTMLElement;
    return {
      host: fixture.componentInstance,
      async widths() {
        await fixture.whenStable();
        return Array.from(
          root.querySelectorAll('thead th'),
          (th) => (th as HTMLElement).style.width,
        );
      },
    };
  }

  it.each([
    ['person', '176px'],
    ['name', '320px'],
    ['phone', '224px'],
    ['status', '96px'],
    ['category', '96px'],
    ['date', '120px'],
    ['dateTime', '160px'],
    ['dateRange', '224px'],
    ['number', '96px'],
    ['amount', '120px'],
    ['code', '120px'],
    ['oneAction', '72px'],
    ['twoActions', '120px'],
    ['threeActions', '176px'],
    ['multipleTags', '176px'],
    ['shortText', '160px'],
  ] as const)('gives %s a width of %s', async (type, width) => {
    const { host, widths } = render();
    host.type.set(type);
    expect(await widths()).toEqual([width, '96px', '']);
  });

  it('moves spare width to the last visible header when actions disappear', async () => {
    const { host, widths } = render();
    expect(await widths()).toEqual(['320px', '96px', '']);
    host.actions.set(false);
    expect(await widths()).toEqual(['320px', '']);
    host.actions.set(true);
    expect(await widths()).toEqual(['320px', '96px', '']);
  });

  it('leaves free text flexible even when actions disappear', async () => {
    const { host, widths } = render();
    host.email.set(true);
    expect(await widths()).toEqual(['320px', '', '96px', '120px']);
    host.actions.set(false);
    expect(await widths()).toEqual(['320px', '', '96px']);
  });
});

describe('column dragging', () => {
  // jsdom has no layout. Supply the starting geometry and exercise the real handle.
  function drag(root: HTMLElement, widths: number[], index: number, delta: number) {
    const row = root.querySelector('thead tr')!;
    const headers = row.querySelectorAll('th');
    let left = 0;
    headers.forEach((header, i) => {
      const rect = new DOMRect(left, 0, widths[i], 48);
      header.getBoundingClientRect = () => rect;
      left += widths[i];
    });
    row.getBoundingClientRect = () => new DOMRect(0, 0, left, 48);
    const header = headers[index];
    const clientX = header.getBoundingClientRect().right;
    const handle = header.querySelector('nz-resize-handle')!;
    handle.dispatchEvent(new MouseEvent('mousedown', { clientX }));
    document.dispatchEvent(new MouseEvent('mousemove', { clientX: clientX + delta }));
    document.dispatchEvent(new MouseEvent('mouseup', { clientX: clientX + delta }));
  }

  it('uses spare width to the right, then the neighbour, until the window changes width', async () => {
    const fixture = TestBed.createComponent(Host);
    fixture.componentInstance.email.set(true);
    await fixture.whenStable();
    const root = fixture.nativeElement as HTMLElement;
    const widths = () => Array.from(root.querySelectorAll('th'), (th) => th.style.width);
    drag(root, [320, 160, 96, 120], 0, 100);
    await fixture.whenStable();
    expect(widths()).toEqual(['408px', '72px', '96px', '120px']);
    drag(root, [408, 72, 96, 120], 1, 50);
    await fixture.whenStable();
    expect(widths()).toEqual(['408px', '96px', '72px', '120px']);

    const original = window.innerWidth;
    try {
      Object.defineProperty(window, 'innerWidth', { value: original + 100, configurable: true });
      window.dispatchEvent(new Event('resize'));
      await fixture.whenStable();
      expect(widths()).toEqual(['320px', '', '96px', '120px']);
    } finally {
      Object.defineProperty(window, 'innerWidth', { value: original });
    }
  });

  it('resizes the projected panel table and protects the action button', async () => {
    const fixture = TestBed.createComponent(PanelTableHost);
    await fixture.whenStable();
    const root = fixture.nativeElement as HTMLElement;
    drag(root, [320, 96, 184], 0, 150);
    await fixture.whenStable();
    expect(Array.from(root.querySelectorAll('th'), (th) => th.style.width)).toEqual([
      '432px',
      '96px',
      '72px',
    ]);
  });

  it('returns to defaults and moves the last handle when permissions change', async () => {
    const fixture = TestBed.createComponent(Host);
    await fixture.whenStable();
    const root = fixture.nativeElement as HTMLElement;
    const widths = () => Array.from(root.querySelectorAll('th'), (th) => th.style.width);
    drag(root, [320, 96, 184], 0, 120);
    await fixture.whenStable();
    expect(widths()).toEqual(['384px', '96px', '120px']);
    fixture.componentInstance.actions.set(false);
    await fixture.whenStable();
    expect(widths()).toEqual(['320px', '']);
    expect(root.querySelectorAll('nz-resize-handle')).toHaveLength(1);
    expect(root.querySelector('th:last-child nz-resize-handle')).toBeNull();
    fixture.componentInstance.actions.set(true);
    await fixture.whenStable();
    expect(widths()).toEqual(['320px', '96px', '']);
    expect(root.querySelectorAll('nz-resize-handle')).toHaveLength(2);
  });
});
