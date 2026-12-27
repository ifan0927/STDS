import { TestBed } from '@angular/core/testing';
import { HttpErrorResponse } from '@angular/common/http';
import { Observable, of, throwError } from 'rxjs';

import { IdempotentSubmission } from './idempotency-key';

interface Details {
  name: string;
}

/** What an answer says about the attempt it answers. */
type Outcome = 'unknown' | 'not saved';

const networkFailure = new HttpErrorResponse({ status: 0, error: new ProgressEvent('error') });

// A Problem answer; `bodyStatus` is the Problem's own `status` field.
function failure(status: number, code: string, bodyStatus = status): HttpErrorResponse {
  return new HttpErrorResponse({
    status,
    error: { type: 'about:blank', title: '錯誤', status: bodyStatus, code },
  });
}

function refused(status: number, code: string, bodyStatus = status): HttpErrorResponse {
  const response = failure(status, code, bodyStatus);
  return new HttpErrorResponse({ status, error: { ...response.error, operationRefused: true } });
}

// A submission whose requests are recorded and answered with `answer`.
function setUp() {
  const sent: { body: Details; key: string }[] = [];
  const state = { answer: of('saved') as Observable<string> };
  const submission = TestBed.runInInjectionContext(
    () =>
      new IdempotentSubmission(
        { name: '新增測試', listName: '測試清單', list: '/test' },
        (body: Details, key: string) => {
          sent.push({ body, key });
          return state.answer;
        },
      ),
  );
  const answerWith = (error: unknown) => (state.answer = throwError(() => error));
  const answerOk = () => (state.answer = of('saved'));
  return { submission, sent, answerWith, answerOk };
}

// Sends and ignores the outcome; the tests look at the state and the requests.
function run(request: Observable<unknown>): void {
  request.subscribe({ error: () => undefined });
}

describe('IdempotentSubmission', () => {
  it('sends the same key and body again when the outcome is unknown', () => {
    const { submission, sent, answerWith, answerOk } = setUp();
    answerWith(networkFailure);
    run(submission.submit({ name: 'Cat' }));
    expect(submission.outcomeUnknown()).toBe(true);

    answerOk();
    run(submission.resend());
    expect(sent[1]).toEqual(sent[0]);
    expect(submission.outcomeUnknown()).toBe(false);
  });

  it('keeps its own copy of what was sent', () => {
    const { submission, sent, answerWith } = setUp();
    const details = { name: 'Cat' };
    answerWith(networkFailure);
    run(submission.submit(details));
    details.name = 'Dan';
    run(submission.resend());
    expect(sent[1].body).toEqual({ name: 'Cat' });
  });

  it('refuses a new submission until the unknown one is resolved', () => {
    const { submission, sent, answerWith } = setUp();
    answerWith(networkFailure);
    run(submission.submit({ name: 'Cat' }));
    expect(() => submission.submit({ name: 'Cat Lin' })).toThrow();
    expect(sent).toHaveLength(1);
  });

  it('stays unknown while the first attempt is still in progress', () => {
    const { submission, sent, answerWith } = setUp();
    answerWith(networkFailure);
    run(submission.submit({ name: 'Cat' }));
    answerWith(failure(409, 'platform.idempotency_in_progress'));
    run(submission.resend());
    expect(submission.outcomeUnknown()).toBe(true);
    run(submission.resend());
    expect(sent[2]).toEqual(sent[0]);
  });

  it('uses a new key for the next submission after a success', () => {
    const { submission, sent } = setUp();
    run(submission.submit({ name: 'Cat' }));
    run(submission.submit({ name: 'Dan' }));
    expect(sent[1].key).not.toBe(sent[0].key);
  });

  it('uses a new key for the next submission after it forgets an unknown one', () => {
    const { submission, sent, answerWith, answerOk } = setUp();
    answerWith(networkFailure);
    run(submission.submit({ name: 'Cat' }));
    submission.forget();
    expect(submission.outcomeUnknown()).toBe(false);
    expect(() => submission.resend()).toThrow();
    answerOk();
    run(submission.submit({ name: 'Dan' }));
    expect(sent[1].key).not.toBe(sent[0].key);
  });

  // Every kind of failed answer, and what it means after a first attempt
  // (a new key) and after a resend (the key of an attempt whose outcome is
  // unknown). The rule and the reason for each row: outcomeIsUnknown.
  const answers: { answer: string; error: unknown; first: Outcome; resend: Outcome }[] = [
    { answer: 'no response', error: networkFailure, first: 'unknown', resend: 'unknown' },
    {
      answer: 'an error that is not an HTTP response',
      error: new Error('unreadable answer'),
      first: 'unknown',
      resend: 'unknown',
    },
    {
      answer: 'a 500',
      error: failure(500, 'platform.internal'),
      first: 'unknown',
      resend: 'unknown',
    },
    {
      answer: 'a gateway timeout',
      error: new HttpErrorResponse({ status: 504, error: '<html>' }),
      first: 'unknown',
      resend: 'unknown',
    },
    {
      answer: 'a 409 idempotency_in_progress',
      error: failure(409, 'platform.idempotency_in_progress'),
      first: 'unknown',
      resend: 'unknown',
    },
    {
      answer: 'a 409 with a familiar code but no operationRefused',
      error: failure(409, 'platform.user_email_taken'),
      first: 'not saved',
      resend: 'unknown',
    },
    {
      answer: 'a 409 with operationRefused set to false',
      error: new HttpErrorResponse({
        status: 409,
        error: { ...failure(409, 'platform.user_email_taken').error, operationRefused: false },
      }),
      first: 'not saved',
      resend: 'unknown',
    },
    {
      answer: 'a 409 with a previously unseen refusal code',
      error: refused(409, 'example.new_conflict'),
      first: 'not saved',
      resend: 'not saved',
    },
    {
      answer: 'a 422 without a required Problem field',
      error: new HttpErrorResponse({
        status: 422,
        error: { type: 'about:blank', status: 422, title: '錯誤', operationRefused: true },
      }),
      first: 'not saved',
      resend: 'unknown',
    },
    {
      answer: 'a 422 field error',
      error: refused(422, 'platform.user_name_required'),
      first: 'not saved',
      resend: 'not saved',
    },
    {
      answer: 'a 409 email taken',
      error: refused(409, 'platform.user_email_taken'),
      first: 'not saved',
      resend: 'not saved',
    },
    {
      answer: 'a 404 user not found',
      error: refused(404, 'platform.user_not_found'),
      first: 'not saved',
      resend: 'not saved',
    },
    {
      answer: 'a 401',
      error: failure(401, 'platform.unauthenticated'),
      first: 'not saved',
      resend: 'unknown',
    },
    {
      answer: 'a 403',
      error: failure(403, 'platform.forbidden'),
      first: 'not saved',
      resend: 'unknown',
    },
    {
      answer: "a proxy's 429",
      error: new HttpErrorResponse({ status: 429, error: 'Too Many Requests' }),
      first: 'not saved',
      resend: 'unknown',
    },
    {
      answer: 'a 404 route_not_found',
      error: failure(404, 'platform.route_not_found'),
      first: 'not saved',
      resend: 'unknown',
    },
    {
      answer: "a 422 invalid_request from the contract's validator",
      error: failure(422, 'platform.invalid_request'),
      first: 'not saved',
      resend: 'unknown',
    },
    {
      answer: 'a 422 idempotency_key_reused',
      error: failure(422, 'platform.idempotency_key_reused'),
      first: 'not saved',
      resend: 'unknown',
    },
    {
      answer: 'a 409 whose body is not a Problem',
      error: new HttpErrorResponse({ status: 409, error: '<html>Conflict</html>' }),
      first: 'not saved',
      resend: 'unknown',
    },
    {
      answer: 'a 400 with a use-case code',
      error: refused(400, 'platform.user_email_invalid'),
      first: 'not saved',
      resend: 'unknown',
    },
    {
      answer: "a proxy's 409 Problem with a code the backend never sends",
      error: failure(409, 'gateway.conflict'),
      first: 'not saved',
      resend: 'unknown',
    },
    {
      answer: 'a 422 platform code that is not the use case refusing',
      error: failure(422, 'platform.invalid_input'),
      first: 'not saved',
      resend: 'unknown',
    },
    {
      answer: 'a 409 Problem whose status is 422, with a use-case code',
      error: refused(409, 'platform.user_name_required', 422),
      first: 'not saved',
      resend: 'unknown',
    },
    {
      answer: 'a 422 Problem whose status is 409, with a use-case code',
      error: refused(422, 'platform.user_email_taken', 409),
      first: 'not saved',
      resend: 'unknown',
    },
  ];
  const where = (attempt: 'first' | 'resend', outcome: Outcome) =>
    answers.filter((row) => row[attempt] === outcome).map((row) => [row.answer, row.error]);

  it.each(where('first', 'unknown'))(
    'keeps %s to a first attempt unknown, and resends the same',
    (_, error) => {
      const { submission, sent, answerWith } = setUp();
      answerWith(error);
      run(submission.submit({ name: 'Cat' }));
      expect(submission.outcomeUnknown()).toBe(true);
      expect(() => submission.submit({ name: 'Cat Lin' })).toThrow();

      run(submission.resend());
      expect(sent).toHaveLength(2);
      expect(sent[1]).toEqual(sent[0]);
    },
  );

  it.each(where('first', 'not saved'))(
    'treats %s to a first attempt as definite, and the next submission uses a new key',
    (_, error) => {
      const { submission, sent, answerWith } = setUp();
      answerWith(error);
      run(submission.submit({ name: 'Cat' }));
      expect(submission.outcomeUnknown()).toBe(false);

      run(submission.submit({ name: 'Cat Lin' }));
      expect(sent[1].key).not.toBe(sent[0].key);
    },
  );

  it.each(where('resend', 'unknown'))(
    'keeps %s to a resend unknown, and resends the same again',
    (_, error) => {
      const { submission, sent, answerWith } = setUp();
      answerWith(networkFailure);
      run(submission.submit({ name: 'Cat' }));
      answerWith(error);
      run(submission.resend());
      expect(submission.outcomeUnknown()).toBe(true);
      expect(() => submission.submit({ name: 'Cat Lin' })).toThrow();

      run(submission.resend());
      expect(sent).toHaveLength(3);
      expect(sent[2]).toEqual(sent[0]);
    },
  );

  it.each(where('resend', 'not saved'))(
    'ends the unknown state on %s to a resend, and the next submission uses a new key',
    (_, error) => {
      const { submission, sent, answerWith } = setUp();
      answerWith(networkFailure);
      run(submission.submit({ name: 'Cat' }));
      answerWith(error);
      run(submission.resend());
      expect(submission.outcomeUnknown()).toBe(false);

      run(submission.submit({ name: 'Cat Lin' }));
      expect(sent[2].key).not.toBe(sent[0].key);
    },
  );

  it('gives each form its own key', () => {
    const first = setUp();
    const second = setUp();
    run(first.submission.submit({ name: 'Cat' }));
    run(second.submission.submit({ name: 'Cat' }));
    expect(first.sent[0].key).not.toBe(second.sent[0].key);
  });

  it('fits the contract: 1 to 200 characters', () => {
    const { submission, sent } = setUp();
    run(submission.submit({ name: 'Cat' }));
    expect(sent[0].key.length).toBeGreaterThanOrEqual(1);
    expect(sent[0].key.length).toBeLessThanOrEqual(200);
  });
});
