import { Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { NzResizeObserver } from 'ng-zorro-antd/cdk/resize-observer';
import { NzTableModule } from 'ng-zorro-antd/table';
import { Subject } from 'rxjs';

import { PanelTable } from '../panel-table/panel-table';
import { List } from './list';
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
            <th appColumn="twoActions">Actions</th>
          </tr>
        </thead>
      </ng-container>
    </app-panel-table>
  `,
})
class PanelTableHost {}

@Component({
  imports: [PanelTable, ListTable, ListColumn, ListColumns, NzTableModule],
  template: `
    <app-panel-table [rows]="[1]" [loading]="false" [error]="undefined" emptyText="No records">
      <ng-container *appListTable>
        <thead>
          <tr appListColumns>
            <th appColumn="name">Name</th>
            <th appColumn="code" [appColumnWidth]="200" appColumnReason="Includes site prefix">
              Code
            </th>
            <th appColumn="freeText">Notes</th>
          </tr>
        </thead>
        <tbody>
          <tr>
            <td>Office</td>
            <td>HQ-1</td>
            <td>Open</td>
          </tr>
        </tbody>
      </ng-container>
    </app-panel-table>
  `,
})
class PopulatedPanelTableHost {}

@Component({
  imports: [List, ListTable, ListColumns, ListColumn, NzTableModule],
  template: `
    <app-list
      [rows]="[1]"
      [total]="1"
      [page]="1"
      [pageSize]="10"
      [loading]="false"
      [error]="undefined"
      emptyText="No records"
    >
      <ng-container *appListTable>
        <thead>
          <tr appListColumns>
            <th appColumn="name">Name</th>
          </tr>
        </thead>
        <tbody>
          <tr>
            <td>Office</td>
          </tr>
        </tbody>
      </ng-container>
    </app-list>
  `,
})
class ListHost {}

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
            <th appColumn="threeActions" [appColumnWidth]="150" appColumnReason="Compact actions">
              Actions
            </th>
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

  it('leaves the app-list header in normal flow without sticky styles', async () => {
    const fixture = TestBed.createComponent(ListHost);
    await fixture.whenStable();
    const root = fixture.nativeElement as HTMLElement;
    const header = root.querySelector<HTMLElement>('app-list thead tr[appListColumns]')!;
    expect(header.style.position).toBe('');
    expect(header.style.top).toBe('');
    expect(header.style.zIndex).toBe('');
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

  async function resizedTable(email = true) {
    const sizes = new Subject<{ contentRect: DOMRect }[]>();
    TestBed.configureTestingModule({
      providers: [{ provide: NzResizeObserver, useValue: { observe: () => sizes } }],
    });
    const fixture = TestBed.createComponent(Host);
    fixture.componentInstance.email.set(email);
    await fixture.whenStable();
    const root = fixture.nativeElement as HTMLElement;
    const widths = () => Array.from(root.querySelectorAll('th'), (th) => th.style.width);
    if (email) {
      drag(root, [320, 160, 96, 120], 0, 100);
      await fixture.whenStable();
      expect(widths()).toEqual(['408px', '72px', '96px', '120px']);
      drag(root, [408, 72, 96, 120], 1, 50);
      await fixture.whenStable();
      expect(widths()).toEqual(['408px', '96px', '72px', '120px']);
    } else {
      drag(root, [320, 96, 184], 0, 50);
      await fixture.whenStable();
      expect(widths()).toEqual(['370px', '96px', '134px']);
    }
    return {
      async observe(width: number, height = 200) {
        sizes.next([{ contentRect: new DOMRect(0, 0, width, height) }]);
        await fixture.whenStable();
        return widths();
      },
      widths,
      fixture,
    };
  }

  it('absorbs scrollbar changes in free text even if the first notification is a resize', async () => {
    const { observe } = await resizedTable();
    const narrower = await observe(681);
    expect(narrower).toEqual(['408px', '81px', '72px', '120px']);
    expect(narrower.reduce((sum, width) => sum + parseFloat(width), 0)).toBe(681);
    expect(await observe(681, 400)).toEqual(narrower);
    const wider = await observe(696);
    expect(wider).toEqual(['408px', '96px', '72px', '120px']);
    expect(wider.reduce((sum, width) => sum + parseFloat(width), 0)).toBe(696);
  });

  it('resets only when the remaining width would be below the minimum', async () => {
    const { observe } = await resizedTable();
    expect(await observe(696)).toEqual(['408px', '96px', '72px', '120px']);
    expect(await observe(672)).toEqual(['408px', '72px', '72px', '120px']);
    expect(await observe(671)).toEqual(['320px', '', '96px', '120px']);
  });

  it('resets when the last action column cannot absorb the scrollbar', async () => {
    const { observe } = await resizedTable(false);
    expect(await observe(586)).toEqual(['370px', '96px', '120px']);
    expect(await observe(585)).toEqual(['320px', '96px', '']);
  });

  it('resets when the window width changes even if the fill column could absorb it', async () => {
    const { fixture, widths } = await resizedTable();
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

  it('uses the overridden action width as the lower bound even below the type default', async () => {
    const fixture = TestBed.createComponent(OverrideHost);
    await fixture.whenStable();
    const root = fixture.nativeElement as HTMLElement;
    drag(root, [200, 240, 160], 0, 60);
    await fixture.whenStable();
    expect(Array.from(root.querySelectorAll('th'), (th) => th.style.width)).toEqual([
      '210px',
      '240px',
      '150px',
    ]);
  });

  it('keeps a sticky header with default, overridden and resized widths in a populated panel', async () => {
    const fixture = TestBed.createComponent(PopulatedPanelTableHost);
    await fixture.whenStable();
    const root = fixture.nativeElement as HTMLElement;
    const header = root.querySelector<HTMLElement>('thead tr')!;
    expect(header.style.position).toBe('sticky');
    expect(header.style.top).toBe('0px');
    expect(header.style.zIndex).toBe('1');
    const widths = () => Array.from(header.querySelectorAll('th'), (th) => th.style.width);
    expect(widths()).toEqual(['320px', '200px', '']);
    drag(root, [320, 200, 180], 0, 40);
    await fixture.whenStable();
    expect(widths()).toEqual(['360px', '200px', '140px']);
  });

  it('resizes the projected panel table and protects the action button', async () => {
    const fixture = TestBed.createComponent(PanelTableHost);
    await fixture.whenStable();
    const root = fixture.nativeElement as HTMLElement;
    drag(root, [320, 96, 184], 0, 150);
    await fixture.whenStable();
    expect(Array.from(root.querySelectorAll('th'), (th) => th.style.width)).toEqual([
      '384px',
      '96px',
      '120px',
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
