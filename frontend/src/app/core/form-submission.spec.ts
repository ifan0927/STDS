import { HttpErrorResponse, HttpHeaders } from '@angular/common/http';
import {
  createEnvironmentInjector,
  EnvironmentInjector,
  runInInjectionContext,
  signal,
} from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { FormControl, FormGroup } from '@angular/forms';
import { Observable, Subject } from 'rxjs';

import { FormSubmission, setEditable } from './form-submission';
import { IdempotentSubmission } from './idempotency-key';
import { serverErrors } from './problem';

const networkFailure = new HttpErrorResponse({ status: 0, error: new ProgressEvent('error') });

// A Problem answer as the backend sends it.
function problem(
  status: number,
  code: string,
  errors: { field: string; message: string }[] = [],
): HttpErrorResponse {
  return new HttpErrorResponse({
    status,
    headers: new HttpHeaders({ 'Content-Type': 'application/problem+json' }),
    error: {
      type: 'about:blank',
      title: '資料有誤',
      status,
      code,
      errors: errors.map((e) => ({ ...e, code: 'test.field' })),
    },
  });
}

const nameRefused = problem(422, 'test.invalid_input', [{ field: 'name', message: '名稱不正確' }]);

describe('FormSubmission', () => {
  let injector: EnvironmentInjector;
  // Every request sent, in order; each is answered (or not) by the test.
  let requests: Subject<string>[];
  let saved: string[];

  beforeEach(() => {
    injector = createEnvironmentInjector([], TestBed.inject(EnvironmentInjector));
    requests = [];
    saved = [];
  });

  function request(): Observable<string> {
    const answer = new Subject<string>();
    requests.push(answer);
    return answer;
  }

  // A form page's parts: the record on screen, whether it may save, its
  // form, and its submission. `idempotent` is the create's submission;
  // `rendered` false leaves the effects for the test's first tick.
  function setUp(idempotent?: IdempotentSubmission<{ name: string }, string>, rendered = true) {
    const record = signal<string | undefined>('a');
    const canSave = signal(true);
    const form = new FormGroup({ name: new FormControl('Amy', { nonNullable: true }) });
    const submission = runInInjectionContext(
      injector,
      () =>
        new FormSubmission({
          record,
          form,
          canSave,
          idempotent,
          applyEditable: (editable) => setEditable(form.controls.name, editable),
        }),
    );
    if (rendered) {
      // Runs the effects once, as the page's first render does.
      TestBed.tick();
    }
    const send = () => submission.send(request, (result) => saved.push(result));
    return { record, canSave, form, submission, send };
  }

  // An IdempotentSubmission whose attempts are recorded.
  function creation() {
    const sent: { body: { name: string }; key: string }[] = [];
    const submission = TestBed.runInInjectionContext(
      () =>
        new IdempotentSubmission(
          { name: '新增測試', listName: '測試清單', list: '/test' },
          (body: { name: string }, key: string) => {
            sent.push({ body, key });
            return request();
          },
        ),
    );
    return { submission, sent };
  }

  it('cancels the request and starts afresh when the record changes', () => {
    const { record, submission, send } = setUp();
    send();
    expect(requests[0].observed).toBe(true);
    record.set('b');
    expect(submission.saving()).toBe(false);
    TestBed.tick();
    expect(requests[0].observed).toBe(false);
  });

  it("leaves the last record's errors behind", () => {
    const { record, submission, send } = setUp();
    send();
    requests[0].error(nameRefused);
    expect(submission.formErrors()).toEqual(['資料有誤']);
    record.set('b');
    expect(submission.formErrors()).toEqual([]);
  });

  it('cancels the request when the page is destroyed', () => {
    const { send } = setUp();
    send();
    injector.destroy();
    expect(requests[0].observed).toBe(false);
  });

  it('keeps a request its effect first sees for the same record', () => {
    const { send } = setUp(undefined, false);
    send();
    TestBed.tick();
    expect(requests[0].observed).toBe(true);
  });

  // No effect runs between the steps: the answer arrives before the
  // change of record has cancelled the request.
  it('drops a success that arrives for the last record', () => {
    const { record, send } = setUp();
    send();
    record.set('b');
    requests[0].next('saved a');
    expect(saved).toEqual([]);
  });

  it('drops a refusal that arrives for the last record', () => {
    const { record, form, submission, send } = setUp();
    send();
    record.set('b');
    requests[0].error(nameRefused);
    expect(submission.formErrors()).toEqual([]);
    expect(serverErrors(form.controls.name)).toEqual([]);
  });

  it('sends once when asked twice before the answer', () => {
    const { send } = setUp();
    send();
    send();
    expect(requests).toHaveLength(1);
  });

  it('sends nothing when the backend does not allow saving', () => {
    const { canSave, send } = setUp();
    canSave.set(false);
    send();
    expect(requests).toHaveLength(0);
  });

  it('locks the fields the moment it sends, and keeps them locked after a success', () => {
    const { form, send } = setUp();
    send();
    // No effect has run since: the lock comes from send itself.
    expect(form.controls.name.disabled).toBe(true);
    requests[0].next('saved');
    TestBed.tick();
    expect(saved).toEqual(['saved']);
    expect(form.controls.name.disabled).toBe(true);
  });

  it("unlocks the fields before it puts the backend's errors on them", () => {
    const { form, submission, send } = setUp();
    send();
    requests[0].error(nameRefused);
    expect(form.controls.name.enabled).toBe(true);
    expect(serverErrors(form.controls.name)).toEqual(['名稱不正確']);
    expect(submission.formErrors()).toEqual(['資料有誤']);
    // The effect agrees, and leaves the errors where they are.
    TestBed.tick();
    expect(serverErrors(form.controls.name)).toEqual(['名稱不正確']);
    // And the next send is allowed.
    send();
    expect(requests).toHaveLength(2);
  });

  describe('abandon', () => {
    it.each([
      ['a success', (answer: Subject<string>) => answer.next('saved')],
      ['a refusal', (answer: Subject<string>) => answer.error(nameRefused)],
    ])('cancels the request in flight and drops %s, changing nothing', (_, answer) => {
      const { form, submission, send } = setUp();
      send();
      submission.abandon();
      expect(requests[0].observed).toBe(false);
      answer(requests[0]);
      TestBed.tick();
      expect(saved).toEqual([]);
      expect(submission.formErrors()).toEqual([]);
      // Still as it was when it was abandoned: locked, no error on the field.
      expect(submission.saving()).toBe(true);
      expect(form.controls.name.disabled).toBe(true);
      expect(form.controls.name.touched).toBe(false);
      expect(serverErrors(form.controls.name)).toEqual([]);
    });

    it('sends nothing afterwards', () => {
      const { form, submission, send } = setUp();
      submission.abandon();
      send();
      expect(requests).toHaveLength(0);
      expect(form.controls.name.enabled).toBe(true);
    });

    it('resends nothing afterwards, even with an unknown outcome', () => {
      const create = creation();
      const { form, submission } = setUp(create.submission);
      submission.send(
        () => create.submission.submit(form.getRawValue()),
        (result) => saved.push(result),
      );
      requests[0].error(networkFailure);
      expect(submission.outcomeUnknown()).toBe(true);
      submission.abandon();
      submission.resend((result) => saved.push(result));
      expect(requests).toHaveLength(1);
    });
  });

  describe('a create with an Idempotency-Key', () => {
    it('stays locked while the outcome is unknown, and only resend sends', () => {
      const create = creation();
      const { form, submission } = setUp(create.submission);
      const submit = () =>
        submission.send(
          () => create.submission.submit(form.getRawValue()),
          (result) => saved.push(result),
        );
      submit();
      requests[0].error(networkFailure);
      expect(submission.outcomeUnknown()).toBe(true);
      expect(submission.saving()).toBe(false);
      expect(form.controls.name.disabled).toBe(true);
      expect(submission.formErrors()).toEqual(['無法連線到伺服器，請確認網路後再試一次。']);

      // A submit now would need a new key: refused, nothing sent.
      submit();
      expect(requests).toHaveLength(1);

      submission.resend((result) => saved.push(result));
      expect(requests).toHaveLength(2);
      expect(create.sent[1]).toEqual(create.sent[0]);
      // Once: a second press before the answer sends nothing.
      submission.resend((result) => saved.push(result));
      expect(requests).toHaveLength(2);
      requests[1].next('created');
      expect(saved).toEqual(['created']);
      expect(submission.outcomeUnknown()).toBe(false);
    });

    it('resends nothing once the backend no longer allows saving', () => {
      const create = creation();
      const { canSave, form, submission } = setUp(create.submission);
      submission.send(
        () => create.submission.submit(form.getRawValue()),
        (result) => saved.push(result),
      );
      requests[0].error(networkFailure);
      expect(submission.outcomeUnknown()).toBe(true);
      canSave.set(false);
      submission.resend((result) => saved.push(result));
      expect(requests).toHaveLength(1);
    });

    it('resends nothing when no outcome is unknown', () => {
      const create = creation();
      const { submission } = setUp(create.submission);
      submission.resend((result) => saved.push(result));
      expect(requests).toHaveLength(0);
    });

    it('says why a 403 to a resend settles nothing', () => {
      const create = creation();
      const { form, submission } = setUp(create.submission);
      submission.send(
        () => create.submission.submit(form.getRawValue()),
        (result) => saved.push(result),
      );
      requests[0].error(networkFailure);
      submission.resend((result) => saved.push(result));
      requests[1].error(problem(403, 'platform.forbidden'));
      expect(submission.outcomeUnknown()).toBe(true);
      expect(form.controls.name.disabled).toBe(true);
      expect(submission.formErrors()).toEqual([
        '目前無法確認上一次是否已儲存（您目前沒有此權限）。請回到清單確認。',
      ]);
    });

    it('lets the person correct the form after a definite refusal', () => {
      const create = creation();
      const { form, submission } = setUp(create.submission);
      submission.send(
        () => create.submission.submit(form.getRawValue()),
        (result) => saved.push(result),
      );
      requests[0].error(nameRefused);
      expect(submission.outcomeUnknown()).toBe(false);
      expect(form.controls.name.enabled).toBe(true);
      expect(serverErrors(form.controls.name)).toEqual(['名稱不正確']);
    });

    // Another record starts as if the person had left the page: nothing
    // of a's attempt is left to lock b or to resend from b. `rendered`
    // false sends for b before the effects have run.
    function expectAFreshRecord(
      create: ReturnType<typeof creation>,
      submission: FormSubmission<string>,
      form: FormGroup<{ name: FormControl<string> }>,
      rendered: boolean,
    ) {
      expect(submission.outcomeUnknown()).toBe(false);
      expect(submission.formErrors()).toEqual([]);
      if (rendered) {
        TestBed.tick();
        // What the page's template reads agrees.
        expect(create.submission.outcomeUnknown()).toBe(false);
        expect(form.controls.name.enabled).toBe(true);
      }
      submission.resend((result) => saved.push(result));
      expect(requests).toHaveLength(1);
      submission.send(
        () => create.submission.submit({ name: 'Bob' }),
        (result) => saved.push(result),
      );
      expect(requests).toHaveLength(2);
      expect(create.sent[1].body).toEqual({ name: 'Bob' });
      expect(create.sent[1].key).not.toBe(create.sent[0].key);
    }

    it("forgets the last record's unknown outcome", () => {
      const create = creation();
      const { record, form, submission } = setUp(create.submission);
      submission.send(
        () => create.submission.submit(form.getRawValue()),
        (result) => saved.push(result),
      );
      requests[0].error(networkFailure);
      expect(submission.outcomeUnknown()).toBe(true);
      record.set('b');
      expectAFreshRecord(create, submission, form, true);
    });

    // No effect runs between the steps: the answer arrives before the
    // change of record has cancelled the request.
    it('forgets an unknown outcome that arrives for the last record', () => {
      const create = creation();
      const { record, form, submission } = setUp(create.submission);
      submission.send(
        () => create.submission.submit(form.getRawValue()),
        (result) => saved.push(result),
      );
      record.set('b');
      requests[0].error(networkFailure);
      expectAFreshRecord(create, submission, form, false);
    });

    it('forgets an unknown outcome that arrives for the last record, once rendered', () => {
      const create = creation();
      const { record, form, submission } = setUp(create.submission);
      submission.send(
        () => create.submission.submit(form.getRawValue()),
        (result) => saved.push(result),
      );
      record.set('b');
      requests[0].error(networkFailure);
      expectAFreshRecord(create, submission, form, true);
    });
  });

  for (const retry of [false, true]) {
    it('shows platform.user_changed and locks only on retry = ' + retry, () => {
      const { submission: create } = creation();
      const { form, submission } = setUp(create);
      submission.send(
        () => create.submit(form.getRawValue()),
        () => undefined,
      );
      if (retry) {
        requests[0].error(networkFailure);
        submission.resend(() => undefined);
      }
      requests.at(-1)?.error(problem(409, 'platform.user_changed'));
      expect(submission.formErrors()).toEqual(['資料有誤']);
      expect(submission.outcomeUnknown()).toBe(retry);
      expect(form.controls.name.disabled).toBe(retry);
    });
  }
});
