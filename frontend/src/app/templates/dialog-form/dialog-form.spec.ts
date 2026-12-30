import { HttpErrorResponse, HttpHeaders } from '@angular/common/http';
import { Component, inject, signal, WritableSignal } from '@angular/core';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { FormControl, FormGroup, ReactiveFormsModule } from '@angular/forms';
import { en_US, provideNzI18n } from 'ng-zorro-antd/i18n';
import { NzFormModule } from 'ng-zorro-antd/form';
import { NzInputModule } from 'ng-zorro-antd/input';
import { NzModalModule, NzModalService } from 'ng-zorro-antd/modal';
import { Observable, Subject } from 'rxjs';

import { FormSubmission, setEditable } from '../../core/form-submission';
import { serverErrors } from '../../core/problem';
import { ViewState } from '../../core/view-state';
import { DialogForm, DialogFormContent, DialogFormOptions } from './dialog-form';
import { DialogFormFrame } from './dialog-form-frame';

interface Note {
  id: string;
  note: string;
}

// What the next dialog is opened with; each test sets it before open().
let settings: { destructive?: boolean; canSave: boolean; state: WritableSignal<ViewState> };
// Every request the dialog sends, in order; each is answered by the test.
let requests: { body: string; answer: Subject<string> }[];

function request(body: string): Observable<string> {
  const answer = new Subject<string>();
  requests.push({ body, answer });
  return answer;
}

// A dialog form as a page writes one: one field, sent through FormSubmission.
@Component({
  imports: [ReactiveFormsModule, NzFormModule, NzInputModule, DialogFormFrame],
  template: `
    <app-dialog-form
      [submission]="submission"
      [canSave]="canSave"
      [saveLabel]="destructive ? '作廢' : undefined"
      [danger]="destructive"
      [state]="state()"
      (save)="save()"
    >
      <form nz-form nzLayout="vertical" [formGroup]="form" (ngSubmit)="save()">
        <nz-form-item>
          <nz-form-label nzFor="note">備註</nz-form-label>
          <nz-form-control [nzErrorTip]="serverErrorTip">
            <input nz-input id="note" formControlName="note" />
          </nz-form-control>
        </nz-form-item>
      </form>
    </app-dialog-form>
    <ng-template #serverErrorTip let-control>
      @for (message of serverErrors(control); track $index) {
        <div>{{ message }}</div>
      }
    </ng-template>
  `,
})
class NoteDialog extends DialogFormContent<Note, string> {
  protected readonly canSave = settings.canSave;
  protected readonly destructive = settings.destructive ?? false;
  protected readonly state = settings.state;
  protected readonly serverErrors = serverErrors;
  protected readonly form = new FormGroup({
    note: new FormControl(this.data.note, { nonNullable: true }),
  });
  protected readonly submission = new FormSubmission({
    record: signal(this.data.id),
    form: this.form,
    canSave: signal(this.canSave),
    applyEditable: (editable) => setEditable(this.form, editable),
  });

  protected save(): void {
    const { note } = this.form.getRawValue();
    this.submission.send(
      () => request(note),
      (result) => this.closeAfterSave(result),
    );
  }

  /** closeAfterSave from outside a send, as a late success callback would call it. */
  closeLate(result: string): void {
    this.closeAfterSave(result);
  }
}

// A page that provides the dialog, as pages do.
@Component({ template: '', imports: [NzModalModule], providers: [DialogForm] })
class Page {
  readonly dialogForm = inject(DialogForm);
}

const refused = new HttpErrorResponse({
  status: 422,
  headers: new HttpHeaders({ 'Content-Type': 'application/problem+json' }),
  error: {
    type: 'about:blank',
    title: '資料有誤',
    status: 422,
    code: 'test.invalid_input',
    errors: [
      { field: 'note', code: 'test.note_too_long', message: '備註最多 200 個字' },
      { field: 'owner', code: 'test.owner_gone', message: '負責人已離職' },
    ],
  },
});

describe('DialogForm', () => {
  let fixture: ComponentFixture<Page>;
  // What the page's continuation got.
  let saved: string[];

  beforeEach(() => {
    // ng-zorro's own default language already says 取消 (as zh_TW does);
    // in English, 取消 in the dialog can only come from the template.
    TestBed.configureTestingModule({ providers: [provideNzI18n(en_US)] });
    fixture = TestBed.createComponent(Page);
    settings = { canSave: true, state: signal<ViewState>({ kind: 'ready' }) };
    requests = [];
    saved = [];
  });

  function open(): void {
    fixture.componentInstance.dialogForm.open({
      title: '改備註：Amy',
      content: NoteDialog,
      data: { id: 'amy', note: '早上聯絡' },
      saved: (result) => saved.push(result),
    });
  }

  // The dialog, once its content and footer have rendered; it renders
  // outside the page.
  async function dialog(): Promise<Element> {
    return vi.waitFor(() => {
      const element = document.querySelector('.ant-modal');
      if (
        !element?.querySelector('app-dialog-form') ||
        !element.querySelector('.ant-modal-footer button')
      ) {
        throw new Error('no dialog yet');
      }
      return element;
    });
  }

  async function closed(): Promise<void> {
    await vi.waitFor(() => expect(document.querySelector('.ant-modal')).toBeNull());
  }

  function footer(root: Element): string[] {
    return [...root.querySelectorAll('.ant-modal-footer button')].map(
      (b) => b.textContent?.trim() ?? '',
    );
  }

  function button(root: Element, text: string): HTMLButtonElement {
    const found = [...root.querySelectorAll<HTMLButtonElement>('button')].find(
      (b) => b.textContent?.trim() === text,
    );
    if (!found) throw new Error(`no button ${text}`);
    return found;
  }

  function field(root: Element): HTMLInputElement {
    return root.querySelector<HTMLInputElement>('input#note')!;
  }

  function pressEscape(): void {
    document.body.dispatchEvent(
      new KeyboardEvent('keydown', { key: 'Escape', keyCode: 27, bubbles: true }),
    );
  }

  it('sends with a destructive custom verb', async () => {
    settings.destructive = true;
    open();
    const shown = await dialog();
    const action = button(shown, '作廢');
    expect(action.classList.contains('ant-btn-dangerous')).toBe(true);
    action.click();
    expect(requests[0].body).toBe('早上聯絡');
    requests[0].answer.next('done');
    await closed();
  });

  it('shows the title, the fields, then 取消 and 儲存, at the default width', async () => {
    open();
    const shown = await dialog();
    await vi.waitFor(() => expect(footer(shown)).toEqual(['取消', '儲存']));
    expect(shown.querySelector('.ant-modal-title')?.textContent?.trim()).toBe('改備註：Amy');
    expect(field(shown).value).toBe('早上聯絡');
    // ng-zorro's default for a form dialog; the template sets no width.
    expect((shown as HTMLElement).style.width).toBe('520px');
    expect(shown.querySelector('nz-alert')).toBeNull();
    expect(requests).toEqual([]);
    button(shown, '取消').click();
    await closed();
  });

  it('shows a title with markup in the name exactly as written', async () => {
    const title = '改備註：<b>Amy</b> &amp; 王';
    fixture.componentInstance.dialogForm.open({
      title,
      content: NoteDialog,
      data: { id: 'amy', note: '' },
      saved: (result) => saved.push(result),
    });
    const shown = await dialog();
    expect(shown.querySelector('.ant-modal-title')?.textContent?.trim()).toBe(title);
    expect(shown.querySelector('.ant-modal-header b')).toBeNull();
    button(shown, '取消').click();
    await closed();
  });

  it('names the dialog with its title, as a modal dialog', async () => {
    open();
    const shown = await dialog();
    const element = shown.closest('[role="dialog"]')!;
    expect(element.getAttribute('aria-label')).toBe('改備註：Amy');
    expect(element.getAttribute('aria-labelledby')).toBeNull();
    expect(element.getAttribute('aria-modal')).toBe('true');
    // The name is what the dialog shows as its title.
    expect(shown.querySelector('.ant-modal-title')?.textContent?.trim()).toBe('改備註：Amy');
    button(shown, '取消').click();
    await closed();
  });

  it('stays open on a click on the dimmed page', async () => {
    open();
    await dialog();
    document.querySelector<HTMLElement>('.ant-modal-wrap')!.click();
    // Still there after as long as closed() waits for a close.
    await expect(closed()).rejects.toThrow();
    expect(document.querySelector('.ant-modal')).not.toBeNull();
    button(await dialog(), '取消').click();
    await closed();
  });

  it.each([
    ['取消', (shown: Element) => button(shown, '取消').click()],
    ['Esc', () => pressEscape()],
    [
      'the close button',
      (shown: Element) => shown.querySelector<HTMLElement>('.ant-modal-close')!.click(),
    ],
  ])('closes on %s without sending or continuing', async (_, close) => {
    open();
    const shown = await dialog();
    field(shown).value = '改過的備註';
    field(shown).dispatchEvent(new Event('input'));
    close(shown);
    await closed();
    expect(requests).toEqual([]);
    expect(saved).toEqual([]);
  });

  it('sends once and locks while saving, then closes and continues with the answer', async () => {
    open();
    const shown = await dialog();
    field(shown).value = '下午再聯絡';
    field(shown).dispatchEvent(new Event('input'));
    button(shown, '儲存').click();
    // A second press before the dialog renders the disabled button.
    button(shown, '儲存').click();
    expect(requests.map((r) => r.body)).toEqual(['下午再聯絡']);
    await fixture.whenStable();
    await vi.waitFor(() => expect(button(shown, '儲存').disabled).toBe(true));
    expect(button(shown, '儲存').classList).toContain('ant-btn-loading');
    expect(field(shown).disabled).toBe(true);
    expect(saved).toEqual([]);

    requests[0].answer.next('已存的備註');
    await closed();
    expect(saved).toEqual(['已存的備註']);
    expect(requests).toHaveLength(1);
  });

  it('keeps focus on the rejected input after a save during dialog opening', async () => {
    open();
    const [modal] = fixture.debugElement.injector.get(NzModalService).openModals;
    const opened = vi.fn();
    modal.afterOpen.subscribe(opened);

    // Render and reject synchronously, before the first animation frame.
    TestBed.tick();
    const shown = modal.getElement();
    button(shown, '儲存').click();
    requests[0].answer.error(refused);
    TestBed.tick();
    expect(shown.querySelector('nz-form-item')?.textContent).toContain('備註最多 200 個字');
    expect(opened).not.toHaveBeenCalled();

    await vi.waitFor(() => expect(opened).toHaveBeenCalledOnce());
    await fixture.whenStable();
    expect(document.activeElement).toBe(field(shown));
    button(shown, '取消').click();
    await closed();
  });

  it('stays open on a refusal: the alerts at the top, a field error under its field', async () => {
    open();
    const shown = await dialog();
    button(shown, '儲存').click();
    requests[0].answer.error(refused);
    await fixture.whenStable();
    const frame = await vi.waitFor(() => {
      const element = shown.querySelector('app-dialog-form');
      if (!element?.querySelector('nz-alert')) throw new Error('no alert yet');
      return element;
    });
    // One alert per message, above the form: the request's, then the
    // field error that matches no field.
    expect([...frame.children].map((c) => c.tagName.toLowerCase())).toEqual([
      'nz-alert',
      'nz-alert',
      'form',
    ]);
    const alerts = [...frame.querySelectorAll('nz-alert')];
    expect(alerts.map((a) => a.textContent?.trim())).toEqual(['資料有誤', '負責人已離職']);
    expect(alerts.every((a) => a.querySelector('.ant-alert-error .ant-alert-icon'))).toBe(true);
    expect(shown.querySelector('nz-form-item')?.textContent).toContain('備註最多 200 個字');
    // Unlocked for the correction, and no continuation.
    expect(field(shown).disabled).toBe(false);
    expect(button(shown, '儲存').disabled).toBe(false);
    expect(saved).toEqual([]);

    // The next save clears the alerts.
    button(shown, '儲存').click();
    await fixture.whenStable();
    await vi.waitFor(() => expect(frame.querySelector('nz-alert')).toBeNull());
    requests[1].answer.next('ok');
    await closed();
    expect(saved).toEqual(['ok']);
  });

  it('without canSave locks the fields and offers only 關閉', async () => {
    settings.canSave = false;
    open();
    const shown = await dialog();
    await vi.waitFor(() => expect(footer(shown)).toEqual(['關閉']));
    expect(field(shown).disabled).toBe(true);
    button(shown, '關閉').click();
    await closed();
    expect(requests).toEqual([]);
  });

  it('shows what the dialog loads in place of the fields, and 儲存 only once ready', async () => {
    settings.state.set({ kind: 'loading' });
    open();
    const shown = await dialog();
    await vi.waitFor(() => expect(footer(shown)).toEqual(['取消']));
    expect(shown.querySelector('app-view-state .ant-spin')).not.toBeNull();
    expect(field(shown)).toBeNull();

    settings.state.set({ kind: 'error', message: '系統忙碌中' });
    await fixture.whenStable();
    await vi.waitFor(() =>
      expect(shown.querySelector('app-view-state nz-alert')?.textContent).toContain('系統忙碌中'),
    );
    expect(footer(shown)).toEqual(['取消']);
    expect(field(shown)).toBeNull();

    settings.state.set({ kind: 'ready' });
    await vi.waitFor(() => expect(footer(shown)).toEqual(['取消', '儲存']));
    expect(shown.querySelector('app-view-state')).toBeNull();
    expect(field(shown)).not.toBeNull();
    button(shown, '取消').click();
    await closed();
  });

  it.each([
    ['取消', (shown: Element) => button(shown, '取消').click()],
    ['Esc', () => pressEscape()],
    [
      'the close button',
      (shown: Element) => shown.querySelector<HTMLElement>('.ant-modal-close')!.click(),
    ],
  ])('cancels the request in flight on %s, and drops its answer', async (_, close) => {
    open();
    const shown = await dialog();
    button(shown, '儲存').click();
    const { answer } = requests[0];
    close(shown);
    await closed();
    expect(answer.observed).toBe(false);
    answer.next('too late');
    expect(saved).toEqual([]);
  });

  it.each([
    ['取消', (shown: Element) => button(shown, '取消').click()],
    ['Esc', () => pressEscape()],
    [
      'the close button',
      (shown: Element) => shown.querySelector<HTMLElement>('.ant-modal-close')!.click(),
    ],
    ['the page going', () => fixture.destroy()],
  ])('ignores a refusal that arrives while it closes after %s', async (_, close) => {
    open();
    const shown = await dialog();
    button(shown, '儲存').click();
    await fixture.whenStable();
    const { answer } = requests[0];
    close(shown);
    // Cancelled the moment it starts to close, while it is still on screen.
    expect(answer.observed).toBe(false);
    expect(document.querySelector('.ant-modal')).toBe(shown);
    answer.error(refused);
    await fixture.whenStable();
    // Nothing changed: no alert, no field error, the field still locked.
    expect(shown.querySelector('nz-alert')).toBeNull();
    expect(shown.querySelector('.ant-form-item-explain-error')).toBeNull();
    expect(field(shown).disabled).toBe(true);
    await closed();
    expect(saved).toEqual([]);
  });

  it('does not close with a result once it is closing', async () => {
    open();
    const shown = await dialog();
    const [opened] = fixture.debugElement.injector.get(NzModalService).openModals;
    const content = opened.getContentComponent() as NoteDialog;
    button(shown, '取消').click();
    const close = vi.spyOn(opened, 'close');
    content.closeLate('too late');
    expect(close).not.toHaveBeenCalled();
    await closed();
    expect(saved).toEqual([]);
  });

  it('closes with the page, cancelling its request, and does not continue', async () => {
    open();
    const shown = await dialog();
    button(shown, '儲存').click();
    const { answer } = requests[0];
    fixture.destroy();
    await closed();
    expect(answer.observed).toBe(false);
    answer.next('too late');
    expect(saved).toEqual([]);
  });

  it('does not continue when the page goes while a saved dialog closes', async () => {
    open();
    const shown = await dialog();
    button(shown, '儲存').click();
    requests[0].answer.next('saved');
    // The dialog is closing (ng-zorro's animation) when the page goes.
    fixture.destroy();
    await closed();
    expect(saved).toEqual([]);
  });

  it('refuses a title without the object, or content for other data, at compile time', () => {
    const accepted = <Data, Result>(options: DialogFormOptions<Data, Result>) => options;
    const options = {
      title: '改備註：Amy',
      content: NoteDialog,
      data: { id: 'amy', note: '' },
      saved: () => undefined,
    } as const;
    const mistakes = [
      // @ts-expect-error The title names the action and the object: 動作：對象.
      accepted({ ...options, title: '改備註' }),
      // @ts-expect-error NoteDialog takes a Note.
      accepted({ ...options, data: { id: 'amy' } }),
    ];
    expect(accepted(options).title).toBe('改備註：Amy');
    expect(mistakes).toHaveLength(2);
  });
});
