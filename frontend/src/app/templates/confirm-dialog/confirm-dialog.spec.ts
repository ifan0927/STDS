import { HttpErrorResponse, HttpHeaders } from '@angular/common/http';
import { Component, inject } from '@angular/core';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { en_US, provideNzI18n } from 'ng-zorro-antd/i18n';
import { NzMessageService } from 'ng-zorro-antd/message';
import { NzModalModule } from 'ng-zorro-antd/modal';
import { Observable, of, Subject, throwError } from 'rxjs';

import { ConfirmDialog, ConfirmDialogOptions } from './confirm-dialog';

// A page that provides the dialog, as pages do.
@Component({ template: '', imports: [NzModalModule], providers: [ConfirmDialog] })
class Page {
  readonly confirmDialog = inject(ConfirmDialog);
}

const lastAdmin = new HttpErrorResponse({
  status: 409,
  headers: new HttpHeaders({ 'Content-Type': 'application/problem+json' }),
  error: {
    type: 'about:blank',
    title: '無法停用最後一位系統管理員。',
    status: 409,
    code: 'platform.user_last_admin',
  },
});

describe('ConfirmDialog', () => {
  let fixture: ComponentFixture<Page>;
  // What happened, in order: the messages shown and the continuation.
  let events: string[];
  let request: ReturnType<typeof vi.fn<() => Observable<unknown>>>;

  beforeEach(() => {
    // ng-zorro's own default language already says 取消 (as zh_TW does);
    // in English, 取消 on the dialog can only come from ConfirmDialog.
    TestBed.configureTestingModule({ providers: [provideNzI18n(en_US)] });
    fixture = TestBed.createComponent(Page);
    events = [];
    request = vi.fn(() => of({}));
    const message = TestBed.inject(NzMessageService);
    vi.spyOn(message, 'success').mockImplementation((text) => {
      events.push(`success: ${String(text)}`);
      return message.info('');
    });
    vi.spyOn(message, 'error').mockImplementation((text) => {
      events.push(`error: ${String(text)}`);
      return message.info('');
    });
  });

  function open(options: Partial<ConfirmDialogOptions<'停用'>> = {}): void {
    fixture.componentInstance.confirmDialog.open({
      question: '確定要停用 Bob 嗎？',
      consequence: '停用後此人會立即被登出。',
      verb: '停用',
      destructive: true,
      request,
      success: '已停用 Bob',
      done: () => events.push('done'),
      ...options,
    });
  }

  // The dialog, once it is open; it renders outside the page.
  async function dialog(): Promise<Element> {
    return vi.waitFor(() => {
      const element = document.querySelector('.ant-modal-confirm');
      if (!element) throw new Error('no confirmation dialog');
      return element;
    });
  }

  async function closed(): Promise<void> {
    await vi.waitFor(() => expect(document.querySelector('.ant-modal-confirm')).toBeNull());
  }

  function button(root: Element, text: string): HTMLButtonElement {
    const found = [...root.querySelectorAll<HTMLButtonElement>('button')].find(
      (b) => b.textContent?.trim() === text,
    );
    if (!found) throw new Error(`no button ${text}`);
    return found;
  }

  it('asks the question with the consequence, the verb and 取消, and sends nothing yet', async () => {
    open();
    const shown = await dialog();
    expect(shown.querySelector('.ant-modal-confirm-title')?.textContent).toBe(
      '確定要停用 Bob 嗎？',
    );
    expect(shown.querySelector('.ant-modal-confirm-content')?.textContent).toBe(
      '停用後此人會立即被登出。',
    );
    const buttons = [...shown.querySelectorAll('.ant-modal-confirm-btns button')].map((b) =>
      b.textContent?.trim(),
    );
    expect(buttons).toEqual(['取消', '停用']);
    expect(request).not.toHaveBeenCalled();

    button(shown, '取消').click();
    await closed();
  });

  it('names the dialog with its question, as a modal dialog', async () => {
    const question = '確定要停用 <b>Amy</b> &amp; 王 嗎？';
    open({ question });
    const shown = await dialog();
    const element = shown.closest('[role="dialog"]')!;
    expect(element.getAttribute('aria-label')).toBe(question);
    expect(element.getAttribute('aria-labelledby')).toBeNull();
    expect(element.getAttribute('aria-modal')).toBe('true');
    // The name is what the dialog shows as its title.
    expect(shown.querySelector('.ant-modal-confirm-title')?.textContent).toBe(question);
    button(shown, '取消').click();
    await closed();
  });

  it('shows a destructive action with a red OK button, and only then', async () => {
    open();
    expect(button(await dialog(), '停用').classList).toContain('ant-btn-dangerous');
    button(await dialog(), '取消').click();
    await closed();

    open({ destructive: false });
    expect(button(await dialog(), '停用').classList).not.toContain('ant-btn-dangerous');
    button(await dialog(), '取消').click();
    await closed();
  });

  it('on OK sends once, closes, then shows the success and continues', async () => {
    const answer = new Subject<unknown>();
    request.mockReturnValue(answer);
    open();
    button(await dialog(), '停用').click();
    expect(request).toHaveBeenCalledTimes(1);
    // Closes at once, before the answer.
    await closed();
    expect(events).toEqual([]);

    answer.next({});
    answer.complete();
    expect(events).toEqual(['success: 已停用 Bob', 'done']);
    expect(request).toHaveBeenCalledTimes(1);
  });

  it('sends nothing when the person cancels', async () => {
    open();
    button(await dialog(), '取消').click();
    await closed();
    expect(request).not.toHaveBeenCalled();
    expect(events).toEqual([]);
  });

  it.each([
    [
      'Esc',
      () =>
        document.body.dispatchEvent(
          new KeyboardEvent('keydown', { key: 'Escape', keyCode: 27, bubbles: true }),
        ),
    ],
    [
      'the close button',
      (shown: Element) => shown.querySelector<HTMLElement>('.ant-modal-close')!.click(),
    ],
  ])('closes on %s, sending nothing and showing no message', async (_, close) => {
    open();
    close(await dialog());
    await closed();
    expect(request).not.toHaveBeenCalled();
    expect(events).toEqual([]);
  });

  it('shows the backend message on failure, and does not continue', async () => {
    request.mockReturnValue(throwError(() => lastAdmin));
    open();
    button(await dialog(), '停用').click();
    await closed();
    expect(events).toEqual(['error: 無法停用最後一位系統管理員。']);
    // No dialog that only says something failed.
    expect(document.querySelector('.ant-modal')).toBeNull();
  });

  it('drops the answer when the page goes while the request is in flight', async () => {
    const answer = new Subject<unknown>();
    request.mockReturnValue(answer);
    open();
    button(await dialog(), '停用').click();
    await closed();

    fixture.destroy();
    expect(answer.observed).toBe(false);
    answer.next({});
    answer.error(lastAdmin);
    expect(events).toEqual([]);
  });

  it('closes an open dialog when the page goes, sending nothing', async () => {
    open();
    await dialog();
    fixture.destroy();
    await closed();
    expect(request).not.toHaveBeenCalled();
    expect(events).toEqual([]);
  });

  describe('with markup in a name or in the backend message', () => {
    const name = '<b>Amy</b> &amp; 王';

    // The message as ng-zorro renders it; the test restores the spy first.
    async function shownMessage(): Promise<Element> {
      return vi.waitFor(() => {
        const element = document.querySelector('.ant-message-notice-content');
        if (!element) throw new Error('no message yet');
        return element;
      });
    }

    it('shows the question and the consequence exactly as written', async () => {
      open({ question: `確定要停用 ${name} 嗎？`, consequence: `${name} 會立即被登出。` });
      const shown = await dialog();
      const title = shown.querySelector('.ant-modal-confirm-title')!;
      const content = shown.querySelector('.ant-modal-confirm-content')!;
      expect(title.textContent).toBe(`確定要停用 ${name} 嗎？`);
      expect(content.textContent).toBe(`${name} 會立即被登出。`);
      expect(shown.querySelector('b')).toBeNull();
      button(shown, '取消').click();
      await closed();
    });

    it('shows the success message exactly as written', async () => {
      open({ success: `已停用 ${name}` });
      const message = TestBed.inject(NzMessageService);
      vi.mocked(message.success).mockRestore();
      button(await dialog(), '停用').click();
      const shown = await shownMessage();
      expect(shown.textContent?.trim()).toBe(`已停用 ${name}`);
      expect(shown.querySelector('b')).toBeNull();
    });

    it("shows the backend's failure message exactly as written", async () => {
      const refusal = `無法停用 ${name}。`;
      request.mockReturnValue(
        throwError(
          () =>
            new HttpErrorResponse({
              status: 409,
              headers: new HttpHeaders({ 'Content-Type': 'application/problem+json' }),
              error: { type: 'about:blank', title: refusal, status: 409, code: 'test.refused' },
            }),
        ),
      );
      open();
      const message = TestBed.inject(NzMessageService);
      vi.mocked(message.error).mockRestore();
      button(await dialog(), '停用').click();
      const shown = await shownMessage();
      expect(shown.textContent?.trim()).toBe(refusal);
      expect(shown.querySelector('b')).toBeNull();
    });
  });

  it('refuses texts that break the conventions, at compile time', () => {
    // Takes options as open() does; each call below is one mistake.
    const accepted = <Verb extends string>(options: ConfirmDialogOptions<Verb>) => options;
    const options = {
      question: '確定要停用 Bob 嗎？',
      consequence: '停用後此人會立即被登出。',
      verb: '停用',
      destructive: true,
      request,
      success: '已停用 Bob',
      done: () => undefined,
    } as const;
    const mistakes = [
      // @ts-expect-error The OK text is the verb, never 確定.
      accepted({ ...options, verb: '確定' }),
      // @ts-expect-error The OK text is never empty: ng-zorro would show its own.
      accepted({ ...options, verb: '' }),
      // @ts-expect-error The title is a question.
      accepted({ ...options, question: '停用 Bob' }),
      // @ts-expect-error A question ends in a full-width ？, not a half-width ?.
      accepted({ ...options, question: '確定要停用 Bob 嗎?' }),
      // @ts-expect-error The consequence is one sentence, ending in 。.
      accepted({ ...options, consequence: '會被登出' }),
      // @ts-expect-error The success message says what happened: 已….
      accepted({ ...options, success: '成功' }),
    ];
    expect(accepted(options).verb).toBe('停用');
    // Any question that ends in ？, not only one ending in 嗎？.
    expect(accepted({ ...options, question: '是否停用 Bob？' }).question).toBe('是否停用 Bob？');
    expect(mistakes).toHaveLength(6);
  });
});
