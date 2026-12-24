import { Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { NzTableModule } from 'ng-zorro-antd/table';

import { ListColumn, ListColumns } from './list-columns';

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

describe('ListColumns', () => {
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
    ['amount', '120px'],
    ['code', '120px'],
    ['oneAction', '72px'],
    ['twoActions', '120px'],
    ['threeActions', '176px'],
    ['roles', '176px'],
    ['facilityList', '160px'],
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
