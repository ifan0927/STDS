import { Component, signal } from '@angular/core';
import { ComponentFixture, TestBed } from '@angular/core/testing';

import { Grid } from './grid';
import { GridItem, GridSpan } from './grid-item';

@Component({
  imports: [Grid, GridItem],
  template: `
    <app-grid>
      <app-grid-item [span]="span()"><p>房間</p></app-grid-item>
      <app-grid-item [span]="16"><p>租約 A-1024</p></app-grid-item>
      <app-grid-item [span]="24"><p>繳款紀錄</p></app-grid-item>
    </app-grid>
  `,
})
class Host {
  readonly span = signal<GridSpan>(8);
}

describe('Grid', () => {
  let fixture: ComponentFixture<Host>;

  async function render(): Promise<HTMLElement> {
    fixture = TestBed.createComponent(Host);
    await fixture.whenStable();
    return (fixture.nativeElement as HTMLElement).querySelector('app-grid')!;
  }

  it('shows each item with what it holds, in order', async () => {
    const grid = await render();
    expect([...grid.children].map((item) => [item.tagName, item.textContent])).toEqual([
      ['APP-GRID-ITEM', '房間'],
      ['APP-GRID-ITEM', '租約 A-1024'],
      ['APP-GRID-ITEM', '繳款紀錄'],
    ]);
  });

  // grid-item.css spans var(--span) of the grid's 24 columns; jsdom does not
  // resolve var(), so the variable is what can be checked here.
  it.each<GridSpan>([6, 8, 12, 16, 18, 24])('lets an item span %s columns', async (span) => {
    const grid = await render();
    fixture.componentInstance.span.set(span);
    await fixture.whenStable();
    const first = grid.querySelector<HTMLElement>('app-grid-item')!;
    expect(first.style.getPropertyValue('--span')).toBe(String(span));
  });

  // The span is guarded by its type only: a page with any other number
  // does not compile, so nothing checks it at run time.
  it('takes only the spans that divide a row in halves, thirds or quarters', () => {
    // Checked by the type checker (npm run typecheck).
    expectTypeOf<GridSpan>().toEqualTypeOf<6 | 8 | 12 | 16 | 18 | 24>();
  });
});
