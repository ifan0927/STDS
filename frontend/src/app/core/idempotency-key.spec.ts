import { HttpErrorResponse } from '@angular/common/http';
import { Observable, of, throwError } from 'rxjs';

import { IdempotentSubmission } from './idempotency-key';

interface Details {
  name: string;
}

const networkFailure = new HttpErrorResponse({ status: 0, error: new ProgressEvent('error') });

function failure(status: number, code = 'platform.invalid_input'): HttpErrorResponse {
  return new HttpErrorResponse({
    status,
    error: { type: 'about:blank', title: '錯誤', status, code },
  });
}

// A submission whose requests are recorded and answered with `answer`.
function setUp() {
  const sent: { body: Details; key: string }[] = [];
  const state = { answer: of('saved') as Observable<string> };
  const submission = new IdempotentSubmission((body: Details, key: string) => {
    sent.push({ body, key });
    return state.answer;
  });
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

  it.each([
    ['a 500', failure(500, 'platform.internal')],
    ['a gateway timeout', new HttpErrorResponse({ status: 504, error: '<html>' })],
    ['an error that is not an HTTP response', new Error('unreadable answer')],
    ['idempotency_in_progress', failure(409, 'platform.idempotency_in_progress')],
  ])('treats %s as unknown', (_, error) => {
    const { submission, answerWith } = setUp();
    answerWith(error);
    run(submission.submit({ name: 'Cat' }));
    expect(submission.outcomeUnknown()).toBe(true);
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

  it.each([
    ['a 422', failure(422)],
    ['a 409 email taken', failure(409, 'platform.user_email_taken')],
    ['a 404', failure(404, 'platform.user_not_found')],
  ])(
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

  // The backend checks login and permission before it looks up the key
  // (ADR 0010), so these refuse the resend, not the earlier attempt.
  it.each([
    ['a 401', failure(401, 'platform.unauthenticated')],
    ['a 403', failure(403, 'platform.forbidden')],
  ])('stays unknown on %s to a resend, and resends the same again', (_, error) => {
    const { submission, sent, answerWith } = setUp();
    answerWith(networkFailure);
    run(submission.submit({ name: 'Cat' }));
    answerWith(error);
    run(submission.resend());
    expect(submission.outcomeUnknown()).toBe(true);

    run(submission.resend());
    expect(sent[2]).toEqual(sent[0]);
  });

  it.each([
    ['a 401', failure(401, 'platform.unauthenticated')],
    ['a 403', failure(403, 'platform.forbidden')],
  ])('treats %s to a first attempt as definite: there is no earlier one', (_, error) => {
    const { submission, sent, answerWith } = setUp();
    answerWith(error);
    run(submission.submit({ name: 'Cat' }));
    expect(submission.outcomeUnknown()).toBe(false);

    run(submission.submit({ name: 'Cat' }));
    expect(sent[1].key).not.toBe(sent[0].key);
  });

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
