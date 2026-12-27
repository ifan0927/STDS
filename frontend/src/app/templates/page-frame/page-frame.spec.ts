import { Component, computed, ResourceStatus, signal } from '@angular/core';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { FormControl, FormGroup, ReactiveFormsModule } from '@angular/forms';
import { By } from '@angular/platform-browser';
import { NzResultComponent } from 'ng-zorro-antd/result';

import { ViewState, viewStateFor } from '../../core/view-state';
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

// A page whose record reloads, as after resource.reload(): its state comes
// from viewStateFor, and its body holds a form.
@Component({
  imports: [PageFrame, PageBody, BodyProbe, ReactiveFormsModule],
  template: `
    <app-page-frame title="編輯人員" [state]="state()">
      <ng-container *appPageBody>
        <app-body-probe />
        <form [formGroup]="form"><input formControlName="email" /></form>
      </ng-container>
    </app-page-frame>
  `,
})
class ReloadingHost {
  readonly person = { status: signal<ResourceStatus>('resolved'), error: signal(undefined) };
  readonly state = computed(() => viewStateFor({ resources: [this.person] }));
  readonly form = new FormGroup({ email: new FormControl('amy@example.com') });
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

  // The status the page's nz-result was given, or undefined without one.
  function resultStatus(): string | undefined {
    const result = fixture.debugElement.query(By.directive(NzResultComponent));
    return (result?.componentInstance as NzResultComponent | undefined)?.nzStatus();
  }

  function isBefore(a: Element | null, b: Element | null): boolean {
    return !!a && !!b && !!(a.compareDocumentPosition(b) & Node.DOCUMENT_POSITION_FOLLOWING);
  }

  it.each([
    [undefined, '1200px'],
    ['list', '1200px'],
    ['form', '690px'],
    ['formWithResult', '1048px'],
    ['workbench', '1440px'],
  ] as const)('limits the whole frame for width %s', async (width, expected) => {
    const page = TestBed.createComponent(PageFrame);
    page.componentRef.setInput('title', '人員管理');
    page.componentRef.setInput('state', { kind: 'loading' });
    if (width) page.componentRef.setInput('width', width);
    await page.whenStable();

    const frame = page.nativeElement as HTMLElement;
    expect(frame.style.maxWidth).toBe(expected);
    expect(frame.querySelector(':scope > .header h1')).not.toBeNull();
    expect(frame.querySelector(':scope > app-panel app-view-state')).not.toBeNull();
  });

  it('keeps the header and ready body inside the same constrained host', async () => {
    const host = await render();
    const frame = host.querySelector<HTMLElement>('app-page-frame')!;
    expect(frame.style.maxWidth).toBe('1200px');
    expect(frame.querySelector(':scope > .header h1')).not.toBeNull();
    expect(frame.querySelector(':scope > .body app-body-probe')).not.toBeNull();
  });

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
      'not found',
      { kind: 'notFound', title: '找不到此人員', description: '網址不正確。' },
      ['找不到此人員', '網址不正確。'],
    ],
    [
      'empty',
      { kind: 'empty', title: '尚無繳款紀錄', description: '收到第一筆款項後會顯示在這裡。' },
      ['尚無繳款紀錄', '收到第一筆款項後會顯示在這裡。'],
    ],
    ['forbidden', { kind: 'forbidden' }, ['您沒有檢視此頁的權限']],
    ['error', { kind: 'error', message: '系統忙碌中' }, ['系統忙碌中']],
  ])('shows %s in place of the body and keeps the header', async (_, state, texts) => {
    const frame = await render({ state });
    for (const text of texts) {
      expect(frame.querySelector('app-view-state')?.textContent).toContain(text);
    }
    // The probe itself, not its <p>: nz-empty has a <p> of its own.
    expect(frame.querySelector('app-body-probe')).toBeNull();
    expect(BodyProbe.created).toBe(0);
    expect(frame.querySelector('h1')?.textContent).toBe('人員管理');
    expect(frame.querySelector('[pageScope]')).not.toBeNull();
    expect(frame.querySelector('[pageActions]')).not.toBeNull();
  });

  it('keeps the body, and what it holds, while the record reloads', async () => {
    const page = TestBed.createComponent(ReloadingHost);
    await page.whenStable();
    const { person, form } = page.componentInstance;
    const element = page.nativeElement as HTMLElement;
    const body = element.querySelector('app-body-probe');
    expect(BodyProbe.created).toBe(1);
    // The backend's error on a field, as showProblemOnForm sets it.
    form.controls.email.setErrors({ server: ['此 email 已被使用'] });

    person.status.set('reloading');
    await page.whenStable();
    expect(element.textContent).not.toContain('載入中');
    person.status.set('resolved');
    await page.whenStable();

    expect(BodyProbe.created).toBe(1);
    expect(element.querySelector('app-body-probe')).toBe(body);
    // A re-created form control would have run the validators again.
    expect(form.controls.email.errors).toEqual({ server: ['此 email 已被使用'] });
  });

  it('shows not found as a 404 result, and empty as an empty picture', async () => {
    const notFound = await render({ state: { kind: 'notFound', title: '找不到此人員' } });
    expect(notFound.querySelector('app-view-state nz-result')?.textContent).toContain(
      '找不到此人員',
    );
    expect(notFound.querySelector('app-view-state nz-empty')).toBeNull();
    // A 404, not just some result: its status and the picture it draws.
    expect(resultStatus()).toBe('404');
    expect(notFound.querySelector('app-view-state nz-result nz-result-not-found')).not.toBeNull();

    const empty = await render({ state: { kind: 'empty', title: '尚無繳款紀錄' } });
    expect(empty.querySelector('app-view-state nz-empty')?.textContent).toContain('尚無繳款紀錄');
    expect(empty.querySelector('app-view-state nz-result')).toBeNull();
  });

  it('shows forbidden as a 403 result', async () => {
    const forbidden = await render({ state: { kind: 'forbidden' } });
    expect(resultStatus()).toBe('403');
    expect(
      forbidden.querySelector('app-view-state nz-result nz-result-unauthorized'),
    ).not.toBeNull();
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
