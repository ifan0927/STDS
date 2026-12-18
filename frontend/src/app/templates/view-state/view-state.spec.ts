import { TestBed } from '@angular/core/testing';

import { ViewStateDisplay } from './view-state';

describe('ViewStateDisplay', () => {
  it('shows 載入中 as text beside the spinner while loading', async () => {
    const fixture = TestBed.createComponent(ViewStateDisplay);
    fixture.componentRef.setInput('state', { kind: 'loading' });
    await fixture.whenStable();
    const display = fixture.nativeElement as HTMLElement;

    expect(display.querySelector('[role="status"] nz-spin')).not.toBeNull();
    expect(display.querySelector('[role="status"]')?.textContent).toContain('載入中');
    // Not as nz-spin's tip: a spinner on its own (nzSimple) gives its tip
    // a font size of 0, so the page would show the icon alone.
    expect(display.querySelector('nz-spin')?.textContent).not.toContain('載入中');
  });
});
