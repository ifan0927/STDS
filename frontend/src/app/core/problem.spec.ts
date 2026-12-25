import { HttpErrorResponse, HttpHeaders } from '@angular/common/http';
import { FormArray, FormControl, FormGroup, Validators } from '@angular/forms';

import { readProblem, serverErrors, showProblemOnForm } from './problem';

function problemResponse(body: object): HttpErrorResponse {
  return new HttpErrorResponse({
    status: 422,
    headers: new HttpHeaders({ 'Content-Type': 'application/problem+json' }),
    error: { type: 'about:blank', status: 422, code: 'platform.invalid_input', ...body },
  });
}

describe('readProblem', () => {
  it('takes the message and field errors from a Problem', () => {
    const problem = readProblem(
      problemResponse({
        title: '資料有誤',
        errors: [{ field: 'email', code: 'platform.email_invalid', message: 'email 格式不正確' }],
      }),
    );
    expect(problem).toEqual({
      message: '資料有誤',
      fieldErrors: [{ field: 'email', message: 'email 格式不正確' }],
    });
  });

  it('uses a generic message for an error that is not a Problem', () => {
    const proxyError = new HttpErrorResponse({
      status: 502,
      headers: new HttpHeaders({ 'Content-Type': 'text/html' }),
      error: '<html>Bad Gateway</html>',
    });
    expect(readProblem(proxyError)).toEqual({
      message: '系統發生錯誤，請稍後再試。',
      fieldErrors: [],
    });
  });

  it('says the server is unreachable when the request never got an answer', () => {
    const offline = new HttpErrorResponse({ status: 0, error: new ProgressEvent('error') });
    expect(readProblem(offline).message).toBe('無法連線到伺服器，請確認網路後再試一次。');
  });
});

describe('showProblemOnForm', () => {
  function userForm() {
    return new FormGroup({
      email: new FormControl('a@example.com', {
        nonNullable: true,
        validators: Validators.required,
      }),
      items: new FormArray([new FormGroup({ amount: new FormControl(100) })]),
    });
  }

  it('puts each field error on its control as the server error', () => {
    const form = userForm();
    const messages = showProblemOnForm(form, {
      message: '資料有誤',
      fieldErrors: [
        { field: 'email', message: 'email 已被使用' },
        { field: 'items[0].amount', message: '金額必須大於 0' },
      ],
    });

    expect(form.controls.email.errors).toEqual({ server: ['email 已被使用'] });
    expect(form.controls.email.touched).toBe(true);
    expect(form.get('items.0.amount')?.errors).toEqual({ server: ['金額必須大於 0'] });
    expect(form.invalid).toBe(true);
    expect(messages).toEqual(['資料有誤']);
  });

  it('keeps every error on the same field, in order', () => {
    const form = userForm();
    const messages = showProblemOnForm(form, {
      message: '資料有誤',
      fieldErrors: [
        { field: 'email', message: 'email 格式不正確' },
        { field: 'roles', message: '角色不存在' },
        { field: 'email', message: 'email 網域不允許' },
      ],
    });
    expect(serverErrors(form.controls.email)).toEqual(['email 格式不正確', 'email 網域不允許']);
    expect(messages).toEqual(['資料有誤', '角色不存在']);
  });

  it('replaces the messages of an earlier failed save', () => {
    const form = userForm();
    showProblemOnForm(form, {
      message: '資料有誤',
      fieldErrors: [{ field: 'email', message: 'email 已被使用' }],
    });
    showProblemOnForm(form, {
      message: '資料有誤',
      fieldErrors: [{ field: 'email', message: 'email 格式不正確' }],
    });
    expect(serverErrors(form.controls.email)).toEqual(['email 格式不正確']);
  });

  it('shows a field error that matches no control above the form', () => {
    const form = userForm();
    const messages = showProblemOnForm(form, {
      message: '資料有誤',
      fieldErrors: [{ field: 'roles', message: '角色不存在' }],
    });
    expect(messages).toEqual(['資料有誤', '角色不存在']);
  });

  it('returns only the title when unmatched errors repeat it', () => {
    const message = '這個設施不能選用，請重新選擇';
    const messages = showProblemOnForm(userForm(), {
      message,
      fieldErrors: [
        { field: 'facilityIds[0]', message },
        { field: 'facilityIds[1]', message },
      ],
    });
    expect(messages).toEqual([message]);
  });

  it('keeps distinct form messages in order of first occurrence', () => {
    const form = userForm();
    form.controls.email.disable();
    const messages = showProblemOnForm(form, {
      message: '資料有誤',
      fieldErrors: [
        { field: 'roles', message: '角色不存在' },
        { field: 'email', message: '不能修改 email' },
        { field: 'name', message: '資料有誤' },
        { field: 'roles[0]', message: '角色不存在' },
        { field: 'nickname', message: '暱稱不存在' },
      ],
    });
    expect(messages).toEqual(['資料有誤', '角色不存在', '不能修改 email', '暱稱不存在']);
  });

  it('shows the error of a locked field above the form, in order', () => {
    const form = userForm();
    form.controls.email.disable();
    const messages = showProblemOnForm(form, {
      message: '資料有誤',
      fieldErrors: [
        { field: 'roles', message: '角色不存在' },
        { field: 'email', message: '不能修改 email' },
        { field: 'items[0].amount', message: '金額必須大於 0' },
        { field: 'nickname', message: '暱稱不存在' },
      ],
    });
    // A disabled control's error is not shown next to it.
    expect(messages).toEqual(['資料有誤', '角色不存在', '不能修改 email', '暱稱不存在']);
    expect(serverErrors(form.controls.email)).toEqual([]);
    expect(serverErrors(form.get('items.0.amount')!)).toEqual(['金額必須大於 0']);
  });

  it('drops the server error once the person edits the field', () => {
    const form = userForm();
    showProblemOnForm(form, {
      message: '資料有誤',
      fieldErrors: [{ field: 'email', message: 'email 已被使用' }],
    });
    form.controls.email.setValue('b@example.com');
    expect(form.controls.email.errors).toBeNull();
  });
});

describe('serverErrors', () => {
  it('are the messages showProblemOnForm put on the control', () => {
    const form = new FormGroup({ email: new FormControl('') });
    showProblemOnForm(form, {
      message: '資料有誤',
      fieldErrors: [{ field: 'email', message: 'email 已被使用' }],
    });
    expect(serverErrors(form.controls.email)).toEqual(['email 已被使用']);
  });

  it('are empty for a control without one', () => {
    const control = new FormControl('', { validators: Validators.required });
    expect(serverErrors(control)).toEqual([]);
  });
});
