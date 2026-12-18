import { HttpErrorResponse, HttpHeaders } from '@angular/common/http';

import { errorState, viewStateFor } from './view-state';

function problemResponse(status: number, title: string): HttpErrorResponse {
  return new HttpErrorResponse({
    status,
    headers: new HttpHeaders({ 'Content-Type': 'application/problem+json' }),
    error: { type: 'about:blank', title, status, code: 'platform.test' },
  });
}

const invalidAddress = { title: '找不到此人員', description: '網址中的人員識別碼不正確。' };

describe('viewStateFor', () => {
  it('is ready once loaded', () => {
    expect(viewStateFor({ loading: false, error: undefined })).toEqual({ kind: 'ready' });
  });

  it('is loading while a request is in flight', () => {
    expect(viewStateFor({ loading: true, error: undefined })).toEqual({ kind: 'loading' });
  });

  it('shows the failure once loading has failed', () => {
    expect(viewStateFor({ loading: false, error: problemResponse(503, '系統忙碌中') })).toEqual({
      kind: 'error',
      message: '系統忙碌中',
    });
  });

  it('shows an invalid address as empty, whatever the load says', () => {
    const empty = { kind: 'empty', ...invalidAddress };
    expect(viewStateFor({ invalidAddress, loading: false, error: undefined })).toEqual(empty);
    expect(viewStateFor({ invalidAddress, loading: true, error: undefined })).toEqual(empty);
    expect(
      viewStateFor({ invalidAddress, loading: false, error: problemResponse(403, '沒有權限') }),
    ).toEqual(empty);
  });
});

describe('errorState', () => {
  it('is forbidden on 403', () => {
    expect(errorState(problemResponse(403, '沒有權限'))).toEqual({ kind: 'forbidden' });
  });

  it("is empty on 404, titled with the backend's message", () => {
    expect(errorState(problemResponse(404, '找不到此人員'))).toEqual({
      kind: 'empty',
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
