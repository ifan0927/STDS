import { Component, signal } from '@angular/core';
import { ComponentFixture, TestBed } from '@angular/core/testing';

import { FilterWidth } from './filter-width';

@Component({
  imports: [FilterWidth],
  template: '<input [appFilterWidth]="size()" aria-label="狀態" />',
})
class Host {
  readonly size = signal<'sm' | 'md' | 'lg'>('sm');
}

describe('FilterWidth', () => {
  let fixture: ComponentFixture<Host>;

  async function render(): Promise<HTMLElement> {
    fixture = TestBed.createComponent(Host);
    await fixture.whenStable();
    return (fixture.nativeElement as HTMLElement).querySelector('input')!;
  }

  // The widths the filters row is built from (layout-spec.md, Filters).
  it.each([
    ['sm', '160px'],
    ['md', '240px'],
    ['lg', '320px'],
  ] as const)('gives %s a width of %s', async (size, width) => {
    const control = await render();
    fixture.componentInstance.size.set(size);
    await fixture.whenStable();
    expect(control.style.width).toBe(width);
  });

  // In the filters' nz-flex row a control would otherwise grow or shrink
  // with the row and lose its width; a basis other than auto would take
  // the width's place.
  it('keeps the width in a flex row', async () => {
    const control = await render();
    expect(control.style.flexGrow).toBe('0');
    expect(control.style.flexShrink).toBe('0');
    expect(control.style.flexBasis).toBe('auto');
  });
});
