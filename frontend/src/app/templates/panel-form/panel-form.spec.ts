import { Location } from '@angular/common';
import { provideLocationMocks } from '@angular/common/testing';
import { Component } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { NavigationCancel, provideRouter, Router } from '@angular/router';
import { RouterTestingHarness } from '@angular/router/testing';
import { NzMessageService } from 'ng-zorro-antd/message';
import { filter, firstValueFrom } from 'rxjs';

import { failure, PanelPage } from '../../../testing/panel-page';
import { guardPanel } from './panel-submission';

@Component({ template: '' })
class OtherPage {}

describe('PanelForm', () => {
  let harness: RouterTestingHarness;
  let page: PanelPage;
  let root: HTMLElement;
  let field: HTMLInputElement;
  const warning = vi.fn();

  beforeEach(async () => {
    warning.mockClear();
    TestBed.configureTestingModule({
      providers: [
        provideLocationMocks(),
        { provide: NzMessageService, useValue: { warning } },
        provideRouter([
          {
            path: 'panel',
            component: PanelPage,
            canDeactivate: [guardPanel],
            runGuardsAndResolvers: 'always',
          },
          { path: 'other', component: OtherPage },
        ]),
      ],
    });
    harness = await RouterTestingHarness.create('/panel?record=b');
    page = await harness.navigateByUrl('/panel?record=a', PanelPage);
    root = harness.routeNativeElement!;
    field = root.querySelector('input')!;
    field.value = '週三下午聯絡';
    field.dispatchEvent(new Event('input'));
    harness.detectChanges();
  });

  function button(text: string): HTMLButtonElement {
    const found = [...root.querySelectorAll('button')].find((b) => b.textContent.trim() === text);
    if (!found) throw new Error('Missing button ' + text);
    return found;
  }

  async function settle() {
    harness.detectChanges();
    await harness.fixture.whenStable();
  }

  async function unknown() {
    button(page.label()).click();
    page.attempts[0].answer.error(failure(500));
    await settle();
  }

  it('submits the projected values once and locks immediately while saving', async () => {
    page.label.set('確認收款 $17,250');
    await settle();
    const save = button('確認收款 $17,250');
    save.click();
    expect(field.disabled).toBe(true);
    await settle();
    expect(root.contains(save)).toBe(true);
    expect(save.disabled).toBe(true);
    expect(save.classList.contains('ant-btn-loading')).toBe(true);
    root.querySelector('form')!.requestSubmit();
    expect(page.attempts.map((a) => a.body)).toEqual(['週三下午聯絡']);
  });

  it('blocks switching and confirms in-app leave while saving', async () => {
    button(page.label()).click();
    expect(page.panel.trySwitch()).toBe(false);
    expect(warning).toHaveBeenCalledWith('正在儲存，請稍候');
    const unload = new Event('beforeunload', { cancelable: true });
    expect(window.dispatchEvent(unload)).toBe(true);
    const confirm = vi
      .spyOn(window, 'confirm')
      .mockReturnValueOnce(false)
      .mockReturnValueOnce(true);
    const router = TestBed.inject(Router);
    expect(await router.navigateByUrl('/other')).toBe(false);
    expect(confirm).toHaveBeenCalledWith(expect.stringContaining('正在儲存'));
    expect(await router.navigateByUrl('/other')).toBe(true);
    confirm.mockRestore();
  });

  it('keeps a read-only form locked without a save action', async () => {
    page.canSave.set(false);
    await settle();
    expect(field.disabled).toBe(true);
    expect(root.querySelector('button')).toBeNull();
    root.querySelector('form')!.requestSubmit();
    expect(page.attempts).toHaveLength(0);
  });

  it('shows a refusal once and allows correction', async () => {
    button(page.label()).click();
    page.attempts[0].answer.error(failure(409));
    expect(page.panel.trySwitch()).toBe(true);
    await settle();
    expect(root.querySelector('.ant-alert-error')?.textContent).toContain('無法處理要求');
    expect(field.disabled).toBe(false);
    button(page.label()).click();
    page.attempts[1].answer.error(failure(422, true));
    await settle();
    expect(root.querySelector('[role="alert"]')?.textContent).toContain('備註過長');
    expect(root.querySelector('nz-alert')).toBeNull();
  });

  it('keeps the reason in one warning and blocks new submissions', async () => {
    await unknown();
    expect(root.querySelectorAll('nz-alert')).toHaveLength(1);
    expect(root.querySelector('.ant-alert-warning')?.textContent).toContain('原因：無法處理要求');
    expect(root.textContent).not.toContain(page.label());
    expect(field.disabled).toBe(true);
    root.querySelector('form')!.requestSubmit();
    expect(page.attempts).toHaveLength(1);
  });

  it('keeps the original key and body through a failed reload and resends once', async () => {
    await unknown();
    button('重新讀取確認').click();
    await settle();
    expect(field.disabled).toBe(true);
    expect(page.creation.outcomeUnknown()).toBe(true);
    expect(page.panel.canSwitch()).toBe(false);
    expect(button('重新送出').disabled).toBe(true);
    page.panel.resend();
    page.panel.reload();
    expect(page.reads).toHaveLength(1);
    expect(page.attempts).toHaveLength(1);
    page.reads[0].error(failure(500));
    await settle();
    expect(root.textContent).toContain('重新讀取失敗');
    expect(field.disabled).toBe(true);
    expect(field.value).toBe('週三下午聯絡');
    button('重新送出').click();
    await settle();
    expect(button('重新讀取確認').disabled).toBe(true);
    page.panel.reload();
    expect(page.reads).toHaveLength(1);
    const { body, key } = page.attempts[0];
    expect(page.attempts[1]).toMatchObject({ body, key });
    page.attempts[1].answer.next('created');
    expect(page.saved).toBe('created');
    expect(page.panel.canSwitch()).toBe(true);
  });

  it('refuses restart while the outcome is unknown or reloading', async () => {
    await unknown();
    page.panel.restart();
    await settle();
    expect(field.disabled).toBe(true);
    expect(field.value).toBe('週三下午聯絡');
    expect(root.querySelector('.ant-alert-warning')).not.toBeNull();
    expect(page.panel.canSwitch()).toBe(false);
    button('重新讀取確認').click();
    page.panel.restart();
    page.reads[0].error(failure(500));
    await settle();
    expect(page.panel.canSwitch()).toBe(false);
    button('重新送出').click();
    expect(page.attempts[1].key).toBe(page.attempts[0].key);
  });

  it('does not cancel the first save on restart', async () => {
    button(page.label()).click();
    page.panel.restart();
    await settle();
    expect(field.disabled).toBe(true);
    expect(field.value).toBe('週三下午聯絡');
    page.attempts[0].answer.next('created');
    expect(page.saved).toBe('created');
  });

  it('clears a previous reload failure on restart', () => {
    page.panel.reloadFailed.set(true);
    page.panel.restart();
    expect(page.panel.reloadFailed()).toBe(false);
  });

  it('starts another entry with a new key when the page restarts after saving', async () => {
    button(page.label()).click();
    page.attempts[0].answer.next('created');
    expect(page.panel.trySwitch()).toBe(true);
    await settle();
    expect(page.saved).toBe('created');
    expect(field.disabled).toBe(true);
    page.panel.restart();
    await settle();
    expect(field.disabled).toBe(false);
    expect(field.value).toBe('');
    button(page.label()).click();
    expect(page.attempts[1].key).not.toBe(page.attempts[0].key);
  });

  it('keeps values prefilled by the page after restarting on reload', async () => {
    await unknown();
    button('重新讀取確認').click();
    page.reads[0].next('週四上午聯絡');
    await settle();
    expect(field.value).toBe('週四上午聯絡');
    expect(field.disabled).toBe(false);
  });

  it('treats a reload that completes without a value as a failure', async () => {
    await unknown();
    button('重新讀取確認').click();
    page.reads[0].complete();
    await settle();
    expect(page.panel.reloadFailed()).toBe(true);
    expect(root.textContent).toContain('重新讀取失敗');
    expect(page.panel.canSwitch()).toBe(false);
    expect(field.disabled).toBe(true);
    expect(field.value).toBe('週三下午聯絡');
    expect(button('重新讀取確認').disabled).toBe(false);
  });

  it('clears the form and key only after a successful reload', async () => {
    await unknown();
    button('重新讀取確認').click();
    page.reads[0].error(failure(500));
    await settle();
    button('重新讀取確認').click();
    expect(field.value).toBe('週三下午聯絡');
    page.reads[1].next();
    await settle();
    expect(page.creation.outcomeUnknown()).toBe(false);
    expect(page.panel.canSwitch()).toBe(true);
    expect(field.disabled).toBe(false);
    expect(field.value).toBe('');
    expect(page.form.pristine).toBe(true);
    expect(root.querySelector('nz-alert')).toBeNull();
    button(page.label()).click();
    expect(page.attempts[1].key).not.toBe(page.attempts[0].key);
  });

  it('holds the selection until a resend gets a definite refusal', async () => {
    await unknown();
    button('重新送出').click();
    page.attempts[1].answer.error(failure(409));
    await settle();
    expect(page.panel.canSwitch()).toBe(false);
    button('重新送出').click();
    page.attempts[2].answer.error(failure(409, false, true));
    await settle();
    expect(page.panel.canSwitch()).toBe(true);
    expect(field.disabled).toBe(false);
    expect(field.value).toBe('週三下午聯絡');
  });

  it('blocks a local switch without navigation', async () => {
    await unknown();
    expect(page.panel.trySwitch()).toBe(false);
    expect(warning).toHaveBeenCalledWith('請先確認這筆是否已儲存');
  });

  it.each(['selection', 'search', 'filter', 'property', 'lease', 'close'])(
    'blocks a query change (%s) before changing the panel',
    async (action) => {
      await unknown();
      const router = TestBed.inject(Router);
      expect(await router.navigate(['/panel'], { queryParams: { [action]: 'b' } })).toBe(false);
      expect(router.url).toBe('/panel?record=a');
      expect(warning).toHaveBeenCalledWith('請先確認這筆是否已儲存');
      expect(harness.routeDebugElement?.componentInstance).toBe(page);
      expect(page.record()).toEqual({ record: 'a' });
      expect(field.disabled).toBe(true);
    },
  );

  it('allows selection changes after checking the records', async () => {
    await unknown();
    button('重新讀取確認').click();
    page.reads[0].next();
    await settle();
    expect(await TestBed.inject(Router).navigateByUrl('/panel?record=c')).toBe(true);
    expect(page.record()).toEqual({ record: 'c' });
    expect(warning).not.toHaveBeenCalled();
  });

  it('blocks Back to another record', async () => {
    await unknown();
    const router = TestBed.inject(Router);
    router.setUpLocationChangeListener();
    const cancelled = firstValueFrom(
      router.events.pipe(filter((e) => e instanceof NavigationCancel)),
    );
    TestBed.inject(Location).back();
    await cancelled;
    expect(TestBed.inject(Location).path()).toBe('/panel?record=a');
    expect(router.url).toBe('/panel?record=a');
    expect(warning).toHaveBeenCalledWith('請先確認這筆是否已儲存');
    expect(field.value).toBe('週三下午聯絡');
  });

  it('warns before leaving the page', async () => {
    const unload = () => window.dispatchEvent(new Event('beforeunload', { cancelable: true }));
    expect(unload()).toBe(true);
    await unknown();
    expect(unload()).toBe(false);
    const confirm = vi
      .spyOn(window, 'confirm')
      .mockReturnValueOnce(false)
      .mockReturnValueOnce(true);
    const router = TestBed.inject(Router);
    expect(await router.navigateByUrl('/other')).toBe(false);
    expect(confirm).toHaveBeenCalledWith(expect.stringContaining('無法確認'));
    expect(await router.navigateByUrl('/other')).toBe(true);
    confirm.mockRestore();
  });
});
