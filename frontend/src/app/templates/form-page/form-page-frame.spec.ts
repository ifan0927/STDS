import { Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { FormControl, FormGroup, ReactiveFormsModule } from '@angular/forms';
import { provideRouter, Router } from '@angular/router';
import { NzGridModule } from 'ng-zorro-antd/grid';
import { Subject } from 'rxjs';

import { FormSubmission, setEditable } from '../../core/form-submission';
import { IdempotentSubmission } from '../../core/idempotency-key';
import { FormFields, FormPage, FormSection } from './form-page-frame';

@Component({
  imports: [FormPage, FormFields, FormSection, NzGridModule, ReactiveFormsModule],
  template: `
    <app-form-page
      [form]="form"
      [submission]="submission"
      [canSave]="canSave()"
      [columns]="2"
      [recovery]="null"
      listLink="/users"
      (save)="saved = form.getRawValue()"
    >
      <ng-container *appFormFields>
        <app-form-section>基本資料</app-form-section>
        <div nz-row [nzGutter]="24">
          <div nz-col [nzSpan]="12"><input formControlName="name" /></div>
          <div nz-col [nzSpan]="12"><input formControlName="email" /></div>
        </div>
        <app-form-section>其他資料</app-form-section>
        <input formControlName="note" />
      </ng-container>
    </app-form-page>
  `,
})
class Host {
  readonly canSave = signal(true);
  readonly form = new FormGroup({
    name: new FormControl('Amy'),
    email: new FormControl('amy@example.com'),
    note: new FormControl(''),
  });
  readonly submission = new FormSubmission({
    record: signal('amy'),
    form: this.form,
    canSave: this.canSave,
    applyEditable: (editable) => setEditable(this.form, editable),
  });
  saved?: typeof this.form.value;
}

describe('FormPage', () => {
  it('saves both sections of a wide edit together and keeps the way back when read-only', async () => {
    TestBed.configureTestingModule({ providers: [provideRouter([])] });
    const fixture = TestBed.createComponent(Host);
    await fixture.whenStable();
    const page: HTMLElement = fixture.nativeElement;
    expect(page.querySelectorAll('app-panel')).toHaveLength(1);
    const form = page.querySelector('app-panel.form-wide form')!;
    expect([...form.querySelectorAll('h2')].map((h) => h.textContent)).toEqual([
      '基本資料',
      '其他資料',
    ]);
    expect(form.querySelectorAll('.ant-col-12 input')).toHaveLength(2);
    const group = form.querySelector('a')!.parentElement!;
    expect(group.firstElementChild).toBe(form.querySelector('button[type="submit"]'));
    expect(group.parentElement!.children).toHaveLength(1);
    const note = form.querySelectorAll('input')[2];
    note.value = 'updated';
    note.dispatchEvent(new Event('input'));
    form.querySelector('button')!.click();
    expect(fixture.componentInstance.saved).toEqual({
      name: 'Amy',
      email: 'amy@example.com',
      note: 'updated',
    });

    fixture.componentInstance.canSave.set(false);
    await fixture.whenStable();
    expect(form.querySelectorAll('input:disabled')).toHaveLength(3);
    expect(form.querySelector('button')).toBeNull();
    expect(form.querySelector('a')?.getAttribute('href')).toBe('/users');
  });
});

@Component({
  imports: [FormPage, FormFields, ReactiveFormsModule],
  template: `
    <app-form-page
      [form]="form"
      [submission]="submission"
      [canSave]="canSave()"
      [recovery]="recovery"
      listLink="/records"
      (save)="save()"
    >
      <ng-container *appFormFields>
        <input formControlName="name" />
      </ng-container>
      <ng-container formActions>
        @if (canDelete()) {
          <button type="button">刪除</button>
        }
      </ng-container>
    </app-form-page>
  `,
})
class CreateHost {
  readonly form = new FormGroup({ name: new FormControl('Amy', { nonNullable: true }) });
  readonly canSave = signal(true);
  readonly canDelete = signal(true);
  readonly requests: Subject<string>[] = [];
  readonly creation = new IdempotentSubmission(
    { name: '新增測試', listName: '測試清單', list: '/test' },
    () => {
      const reply = new Subject<string>();
      this.requests.push(reply);
      return reply;
    },
  );
  readonly submission = new FormSubmission({
    record: signal(undefined),
    form: this.form,
    canSave: this.canSave,
    idempotent: this.creation,
    applyEditable: (editable) => setEditable(this.form, editable),
  });
  savedId?: string;
  readonly recovery = {
    description: '這筆資料可能已經新增，請重新送出或回到清單確認。',
    saved: (id: string) => {
      this.savedId = id;
    },
  };

  save(): void {
    this.submission.send(
      () => this.creation.submit(this.form.controls.name.value),
      this.recovery.saved,
    );
  }
}

describe('FormPage create', () => {
  async function render() {
    TestBed.configureTestingModule({
      providers: [provideRouter([{ path: 'new', component: CreateHost }])],
    });
    await TestBed.inject(Router).navigateByUrl('/new?page=3');
    const fixture = TestBed.createComponent(CreateHost);
    await fixture.whenStable();
    const page: HTMLElement = fixture.nativeElement;
    const host = fixture.componentInstance;
    const save = page.querySelector<HTMLButtonElement>('form button')!;

    async function loseReply() {
      save.click();
      host.requests[0].error(new Error('offline'));
      await fixture.whenStable();
    }

    return { fixture, host, page, save, loseReply };
  }

  it('shows the action to the right of the list group only when the page allows it', async () => {
    const { fixture, host, page } = await render();
    const group = page.querySelector('form a')!.parentElement!;
    host.canDelete.set(false);
    await fixture.whenStable();
    expect(group.nextElementSibling).toBeNull();
    expect(page.querySelector('form button[type="button"]')).toBeNull();

    host.canDelete.set(true);
    await fixture.whenStable();
    const action = page.querySelector('form button[type="button"]');
    expect(action?.textContent).toBe('刪除');
    expect(group.nextElementSibling).toBe(action);
  });

  it('keeps page actions after the list group while saving, after a lost reply and read-only', async () => {
    const { fixture, host, page } = await render();
    function expectAction() {
      const group = page.querySelector('form a')!.parentElement!;
      const action = group.nextElementSibling as HTMLButtonElement;
      expect(action.textContent).toBe('刪除');
      expect(action.disabled).toBe(false);
    }

    expectAction();
    host.canSave.set(false);
    await fixture.whenStable();
    expectAction();
    host.canSave.set(true);
    await fixture.whenStable();
    page.querySelector<HTMLButtonElement>('form button[type="submit"]')!.click();
    await fixture.whenStable();
    expectAction();
    host.requests[0].error(new Error('offline'));
    await fixture.whenStable();
    expect(host.submission.outcomeUnknown()).toBe(true);
    expectAction();
  });

  it('submits with a submit button and shows progress until the reply', async () => {
    const { fixture, save } = await render();
    expect(save.getAttribute('type')).toBe('submit');
    save.click();
    await fixture.whenStable();
    expect(save.classList.contains('ant-btn-loading')).toBe(true);
  });

  it('keeps the configured list and query on both ways back after a lost reply', async () => {
    const { page, loseReply } = await render();
    await loseReply();
    expect(
      [...page.querySelectorAll('a')].map((a) => [a.textContent.trim(), a.getAttribute('href')]),
    ).toEqual([
      ['回到清單確認', '/records?page=3'],
      ['返回清單', '/records?page=3'],
    ]);
  });

  it('scrolls to the unknown outcome warning after a lost reply', async () => {
    const { page, loseReply } = await render();
    const scroll = vi.fn();
    const original = Element.prototype.scrollIntoView;
    Element.prototype.scrollIntoView = scroll;
    try {
      await loseReply();
      const warning = page.querySelector('nz-alert');
      expect(warning?.textContent).toContain('無法確認是否已新增');
      expect(scroll.mock.contexts).toEqual([warning]);
    } finally {
      Element.prototype.scrollIntoView = original;
    }
  });

  it('explains the unknown outcome and leaves permission checks to the submission', async () => {
    const { fixture, page, host, loseReply } = await render();
    await loseReply();
    host.canSave.set(false);
    await fixture.whenStable();
    expect(page.querySelector('nz-alert')?.textContent).toContain(host.recovery.description);
    const retry = page.querySelector<HTMLButtonElement>('nz-alert button')!;
    expect(retry.textContent.trim()).toBe('重新送出');
    retry.click();
    expect(host.requests).toHaveLength(1);
  });

  it('resends through the submission, shows progress and passes the result to the page', async () => {
    const { fixture, page, host, loseReply } = await render();
    await loseReply();
    const retry = page.querySelector<HTMLButtonElement>('nz-alert button')!;
    retry.click();
    expect(host.requests).toHaveLength(2);
    await fixture.whenStable();
    expect(retry.classList.contains('ant-btn-loading')).toBe(true);
    host.requests[1].next('created-id');
    expect(host.savedId).toBe('created-id');
  });
});
