import { Component, signal } from '@angular/core';
import { ComponentFixture, TestBed } from '@angular/core/testing';

import { ViewState } from '../../core/view-state';
import { PageBody } from './page-body';
import { PageFrame } from './page-frame';

// A body that counts how often it is created.
@Component({ selector: 'app-body-probe', template: '<p>頁面內容</p>' })
class BodyProbe {
  static created = 0;
  constructor() {
    BodyProbe.created++;
  }
}

@Component({
  imports: [PageFrame, PageBody, BodyProbe],
  template: `
    <app-page-frame title="人員管理" [subtitle]="subtitle()" [state]="state()">
      <span pageScope>全部物件</span>
      <button pageActions type="button">新增人員</button>
      <ng-container *appPageBody><app-body-probe /></ng-container>
    </app-page-frame>
  `,
})
class Host {
  readonly subtitle = signal<string | undefined>(undefined);
  readonly state = signal<ViewState>({ kind: 'ready' });
}

describe('PageFrame', () => {
  let fixture: ComponentFixture<Host>;

  beforeEach(() => {
    BodyProbe.created = 0;
  });

  async function render(changes: { subtitle?: string; state?: ViewState } = {}) {
    fixture = TestBed.createComponent(Host);
    if (changes.subtitle !== undefined) fixture.componentInstance.subtitle.set(changes.subtitle);
    if (changes.state) fixture.componentInstance.state.set(changes.state);
    await fixture.whenStable();
    return fixture.nativeElement as HTMLElement;
  }

  function isBefore(a: Element | null, b: Element | null): boolean {
    return !!a && !!b && !!(a.compareDocumentPosition(b) & Node.DOCUMENT_POSITION_FOLLOWING);
  }

  it('shows the title as the page’s only h1, holding exactly the title', async () => {
    const frame = await render();
    const headings = frame.querySelectorAll('h1');
    expect(headings.length).toBe(1);
    expect(headings[0].textContent).toBe('人員管理');
  });

  it('shows the subtitle beside the title, outside the h1', async () => {
    const frame = await render({ subtitle: '(42/44)' });
    expect(frame.querySelector('h1')?.textContent).toBe('人員管理');
    expect(frame.textContent).toContain('(42/44)');
  });

  it('puts the scope before the title, and the actions after it, before the body', async () => {
    const frame = await render();
    const scope = frame.querySelector('[pageScope]');
    const title = frame.querySelector('h1');
    const actions = frame.querySelector('[pageActions]');
    const body = frame.querySelector('p');
    expect(scope?.textContent).toBe('全部物件');
    expect(actions?.textContent).toBe('新增人員');
    expect(isBefore(scope, title)).toBe(true);
    expect(isBefore(title, actions)).toBe(true);
    expect(isBefore(actions, body)).toBe(true);
  });

  it('shows the body when ready', async () => {
    const frame = await render();
    expect(frame.querySelector('p')?.textContent).toBe('頁面內容');
    expect(frame.querySelector('app-view-state')).toBeNull();
  });

  it.each<[string, ViewState, string[]]>([
    ['loading', { kind: 'loading' }, ['載入中']],
    [
      'empty',
      { kind: 'empty', title: '找不到此人員', description: '網址不正確。' },
      ['找不到此人員', '網址不正確。'],
    ],
    ['forbidden', { kind: 'forbidden' }, ['您沒有檢視此頁的權限']],
    ['error', { kind: 'error', message: '系統忙碌中' }, ['系統忙碌中']],
  ])('shows %s in place of the body and keeps the header', async (_, state, texts) => {
    const frame = await render({ state });
    for (const text of texts) {
      expect(frame.querySelector('app-view-state')?.textContent).toContain(text);
    }
    expect(frame.querySelector('p')).toBeNull();
    expect(BodyProbe.created).toBe(0);
    expect(frame.querySelector('h1')?.textContent).toBe('人員管理');
    expect(frame.querySelector('[pageScope]')).not.toBeNull();
    expect(frame.querySelector('[pageActions]')).not.toBeNull();
  });

  it('creates the body only once the page is ready', async () => {
    const frame = await render({ state: { kind: 'loading' } });
    expect(BodyProbe.created).toBe(0);

    fixture.componentInstance.state.set({ kind: 'ready' });
    await fixture.whenStable();
    expect(BodyProbe.created).toBe(1);
    expect(frame.querySelector('p')?.textContent).toBe('頁面內容');
    expect(frame.textContent).not.toContain('載入中');
  });
});
