import { Component, signal } from '@angular/core';
import { ComponentFixture, TestBed } from '@angular/core/testing';

import { Panel, PanelWidth } from './panel';
import { PanelActions } from './panel-actions';

@Component({
  imports: [Panel, PanelActions],
  template: `
    <app-panel [title]="title()" [width]="width()">
      @if (withActions()) {
        <ng-container *appPanelActions>
          <a href="/leases/a-1024/edit">編輯</a>
        </ng-container>
      }
      <p>承租人：王小明</p>
      <p>月租金：$12,000</p>
    </app-panel>
  `,
})
class Host {
  readonly title = signal<string | undefined>('基本資料');
  readonly width = signal<PanelWidth>('full');
  readonly withActions = signal(true);
}

// A page that leaves width out: what most panels do.
@Component({
  imports: [Panel],
  template: '<app-panel><p>內容</p></app-panel>',
})
class DefaultHost {}

describe('Panel', () => {
  let fixture: ComponentFixture<Host>;

  async function render(changes: { title?: string; withActions?: boolean } = {}) {
    fixture = TestBed.createComponent(Host);
    if ('title' in changes) fixture.componentInstance.title.set(changes.title);
    if (changes.withActions !== undefined) {
      fixture.componentInstance.withActions.set(changes.withActions);
    }
    await fixture.whenStable();
    return fixture.nativeElement as HTMLElement;
  }

  function panel(): HTMLElement {
    return (fixture.nativeElement as HTMLElement).querySelector('app-panel')!;
  }

  it('shows the title as the card’s heading', async () => {
    const host = await render();
    expect(host.querySelector('.ant-card-head-title')?.textContent?.trim()).toBe('基本資料');
  });

  it('has no heading without a title', async () => {
    const host = await render({ title: undefined, withActions: false });
    expect(host.querySelector('.ant-card-head')).toBeNull();
    expect(host.textContent).toContain('承租人：王小明');
  });

  it('puts the actions in the heading, after the title', async () => {
    const host = await render();
    const head = host.querySelector('.ant-card-head');
    const action = host.querySelector('a');
    expect(action?.textContent).toBe('編輯');
    expect(head?.querySelector('.ant-card-extra')?.contains(action)).toBe(true);
    const title = head?.querySelector('.ant-card-head-title');
    expect(!!(title!.compareDocumentPosition(action!) & Node.DOCUMENT_POSITION_FOLLOWING)).toBe(
      true,
    );
  });

  it('shows the content in the body, in order, and nothing of it in the heading', async () => {
    const host = await render();
    const body = host.querySelector('.ant-card-body');
    expect([...body!.querySelectorAll('p')].map((p) => p.textContent)).toEqual([
      '承租人：王小明',
      '月租金：$12,000',
    ]);
    expect(host.querySelector('.ant-card-head')?.textContent).not.toContain('王小明');
  });

  it('is full width unless a page says otherwise', async () => {
    const page = TestBed.createComponent(DefaultHost);
    await page.whenStable();
    const element = (page.nativeElement as HTMLElement).querySelector('app-panel')!;
    expect([...element.classList]).toEqual(['full']);
  });

  // panel.css limits the width by these classes; jsdom computes no layout,
  // so the class is what can be checked here.
  it('takes each width as its only width class, and drops the last one', async () => {
    await render();
    for (const width of ['form', 'form-wide', 'full'] as const) {
      fixture.componentInstance.width.set(width);
      await fixture.whenStable();
      expect([...panel().classList]).toEqual([width]);
    }
  });
});
