import { Component } from '@angular/core';
import { TestBed } from '@angular/core/testing';

import { RowActions } from './row-actions';

@Component({
  imports: [RowActions],
  template: `
    <app-row-actions>
      <a href="/users/a/edit">編輯</a>
      <button type="button">重設密碼</button>
      <button type="button">停用</button>
    </app-row-actions>
  `,
})
class Host {}

describe('RowActions', () => {
  async function render(): Promise<HTMLElement> {
    const fixture = TestBed.createComponent(Host);
    await fixture.whenStable();
    return (fixture.nativeElement as HTMLElement).querySelector('app-row-actions')!;
  }

  it('shows the actions in the order the page gives them', async () => {
    const actions = await render();
    expect([...actions.children].map((action) => action.textContent)).toEqual([
      '編輯',
      '重設密碼',
      '停用',
    ]);
  });

  // jsdom computes no layout, but it does apply the template's styles:
  // a flex row that never wraps keeps every action on the row's one line.
  // jsdom reports only what the styles declare, not CSS defaults.
  it('keeps the actions side by side on one line', async () => {
    const style = getComputedStyle(await render());
    expect(style.display).toBe('flex');
    expect(style.flexDirection).toBe('row');
    expect(style.flexWrap).toBe('nowrap');
    expect(style.whiteSpace).toBe('nowrap');
  });
});
