import { HttpErrorResponse, HttpHeaders } from '@angular/common/http';
import { ResourceStatus, signal } from '@angular/core';

import { errorState, viewStateFor } from './view-state';

function problemResponse(status: number, title: string): HttpErrorResponse {
  return new HttpErrorResponse({
    status,
    headers: new HttpHeaders({ 'Content-Type': 'application/problem+json' }),
    error: { type: 'about:blank', title, status, code: 'platform.test' },
  });
}

// A resource as viewStateFor reads it, in the given status.
function resource(status: ResourceStatus, error?: Error) {
  return { status: signal(status), error: signal(error) };
}

const invalidAddress = { title: '找不到此人員', description: '網址中的人員識別碼不正確。' };

describe('viewStateFor', () => {
  it('is ready once loaded', () => {
    expect(viewStateFor({ resources: [resource('resolved')] })).toEqual({ kind: 'ready' });
  });

  it('is ready with nothing to load (e.g. a new record)', () => {
    expect(viewStateFor({ resources: [resource('idle')] })).toEqual({ kind: 'ready' });
  });

  it('is loading during the first request, or a new one', () => {
    expect(viewStateFor({ resources: [resource('loading')] })).toEqual({ kind: 'loading' });
  });

  it('stays ready while the same request reloads', () => {
    expect(viewStateFor({ resources: [resource('reloading')] })).toEqual({ kind: 'ready' });
  });

  it('shows the failure once loading has failed', () => {
    const failed = resource('error', problemResponse(503, '系統忙碌中'));
    expect(viewStateFor({ resources: [failed] })).toEqual({
      kind: 'error',
      message: '系統忙碌中',
    });
  });

  it('is loading while one of several loads, even when another has failed', () => {
    const person = resource('error', problemResponse(503, '系統忙碌中'));
    const roles = resource('loading');
    expect(viewStateFor({ resources: [person, roles] })).toEqual({ kind: 'loading' });

    roles.status.set('resolved');
    expect(viewStateFor({ resources: [person, roles] })).toEqual({
      kind: 'error',
      message: '系統忙碌中',
    });
  });

  it('shows the first failure of several', () => {
    const person = resource('error', problemResponse(404, '找不到此人員'));
    const roles = resource('error', problemResponse(503, '系統忙碌中'));
    expect(viewStateFor({ resources: [person, roles] })).toEqual({
      kind: 'notFound',
      title: '找不到此人員',
    });
  });

  it('shows an invalid address as not found, whatever the load says', () => {
    const notFound = { kind: 'notFound', ...invalidAddress };
    expect(viewStateFor({ invalidAddress, resources: [resource('idle')] })).toEqual(notFound);
    expect(viewStateFor({ invalidAddress, resources: [resource('loading')] })).toEqual(notFound);
    expect(
      viewStateFor({
        invalidAddress,
        resources: [resource('error', problemResponse(403, '沒有權限'))],
      }),
    ).toEqual(notFound);
  });
});

describe('errorState', () => {
  it('is forbidden on 403', () => {
    expect(errorState(problemResponse(403, '沒有權限'))).toEqual({ kind: 'forbidden' });
  });

  it("is not found on 404, titled with the backend's message", () => {
    expect(errorState(problemResponse(404, '找不到此人員'))).toEqual({
      kind: 'notFound',
      title: '找不到此人員',
    });
  });

  it("is an error with the backend's message on any other status", () => {
    expect(errorState(problemResponse(500, '系統發生錯誤'))).toEqual({
      kind: 'error',
      message: '系統發生錯誤',
    });
  });

  it('is an error with a generic message for an error that is not from the backend', () => {
    expect(errorState(new Error('boom'))).toEqual({
      kind: 'error',
      message: '系統發生錯誤，請稍後再試。',
    });
  });
});
