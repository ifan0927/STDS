import { provideNzDateFnsAdapter } from 'ng-zorro-antd/core/time';
import { zhTW } from 'date-fns/locale/zh-TW';
import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import type { Party } from '../../../api/generated/client/model';
import { TestBed } from '@angular/core/testing';
import { By } from '@angular/platform-browser';
import { provideRouter, Router } from '@angular/router';
import { RouterTestingHarness } from '@angular/router/testing';
import { CurrentUser } from '../../../core/current-user';
import { PartyForm } from './party-form';
import { PartyFormPage } from './party-form-page';

const party: Party = {
  id: '0193f0a0-0000-7000-8000-000000000003',
  name: '王小明',
  category: 'person',
  phones: ['0912-345-678', '02-2345-6789'],
  allowedActions: ['leasing.party.update', 'leasing.party.delete'],
  blockedActions: [],
};
const collection = '/api/v1/parties';
const record = collection + '/' + party.id;
const invalid = {
  status: 422,
  statusText: 'Invalid',
  headers: { 'Content-Type': 'application/problem+json' },
};

describe('PartyFormPage', () => {
  afterEach(() => TestBed.inject(HttpTestingController).verify());

  async function open(data?: Party) {
    TestBed.configureTestingModule({
      providers: [
        provideNzDateFnsAdapter({ locale: zhTW }),
        provideHttpClient(),
        provideHttpClientTesting(),
        provideRouter([
          { path: 'parties/new', component: PartyFormPage },
          { path: 'parties/:id/edit', component: PartyFormPage },
        ]),
        {
          provide: CurrentUser,
          useValue: { can: (action: string) => action === 'leasing.party.create' },
        },
      ],
    });
    const http = TestBed.inject(HttpTestingController);
    const harness = await RouterTestingHarness.create(
      data ? '/parties/' + data.id + '/edit' : '/parties/new',
    );
    if (data) {
      (await vi.waitFor(() => http.expectOne({ method: 'GET', url: record }))).flush(data);
    }
    await harness.fixture.whenStable();
    const root = harness.routeNativeElement!;
    const save = () =>
      http.expectOne(data ? { method: 'PUT', url: record } : { method: 'POST', url: collection });
    const navigate = vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);
    const phones = () => Array.from(root.querySelectorAll<HTMLInputElement>('input[type=tel]'));
    const button = (text: string) =>
      Array.from(root.querySelectorAll('button')).find((b) => b.textContent.trim() === text);
    async function click(text: string) {
      button(text)!.click();
      await harness.fixture.whenStable();
    }
    function fill(field: HTMLInputElement, value: string) {
      field.value = value;
      field.dispatchEvent(new Event('input'));
    }
    return {
      harness,
      root,
      page: harness.routeDebugElement!.componentInstance as PartyFormPage,
      save,
      navigate,
      phones,
      button,
      click,
      fill,
      name: root.querySelector<HTMLInputElement>('#name')!,
    };
  }

  it.each(['', '   '])('creates a person with no phones for %j', async (blank) => {
    const { phones, fill, name, save, click, navigate } = await open();
    expect(phones().map((p) => p.value)).toEqual(['']);
    fill(name, '林小華');
    fill(phones()[0], blank);
    await click('儲存');
    const post = save();
    expect(post.request.body).toEqual({ category: 'person', name: '林小華', phones: [] });
    expect(post.request.headers.get('Idempotency-Key')).toBeTruthy();
    post.flush({ ...party, ...post.request.body }, { status: 201, statusText: 'Created' });
    expect(navigate).toHaveBeenCalledWith(['/parties'], { queryParamsHandling: 'preserve' });
  });

  it.each([
    { operation: 'create', data: undefined },
    { operation: 'change a person to a company', data: party },
  ])('submits the selected company category on $operation', async ({ data }) => {
    const { root, fill, name, click, save } = await open(data);
    const company = Array.from(root.querySelectorAll<HTMLElement>('[nz-radio]')).find(
      (option) => option.textContent.trim() === '公司',
    );
    company!.click();
    fill(name, '大明有限公司');
    await click('儲存');
    const request = save();
    expect(request.request.body).toEqual({
      category: 'company',
      name: '大明有限公司',
      phones: data?.phones ?? [],
    });
    request.flush({ ...party, ...request.request.body });
  });

  it.each(['name', 'phone'])('LEASE-026 keeps the identity when editing the %s', async (field) => {
    const existing = { ...party, identityType: 'passport' as const, identityDisplay: 'TES***42' };
    const { name, phones, fill, click, save } = await open(existing);
    if (field === 'name') fill(name, '新名稱');
    else fill(phones()[0], '000');
    await click('儲存');
    const put = save();
    expect(put.request.body).toStrictEqual({
      name: field === 'name' ? '新名稱' : party.name,
      category: party.category,
      phones: field === 'phone' ? ['000', party.phones[1]] : party.phones,
      identityType: existing.identityType,
    });
    put.flush({ ...existing, ...put.request.body });
  });

  it.each(['name', 'phone'])('LEASE-028 keeps party details when editing the %s', async (field) => {
    const details = {
      birthDate: '2000-02-29',
      registeredAddress: '測試路一號',
      occupation: '設計師',
      emergencyContact: '家人 000-123',
    };
    const { name, phones, fill, click, save } = await open({ ...party, ...details });
    if (field === 'name') fill(name, '新名稱');
    else fill(phones()[0], '000');
    await click('儲存');
    const put = save();
    expect(put.request.body).toStrictEqual({
      name: field === 'name' ? '新名稱' : party.name,
      category: party.category,
      phones: field === 'phone' ? ['000', party.phones[1]] : party.phones,
      ...details,
    });
    put.flush({ ...party, ...put.request.body });
  });

  it('starts with one blank row for an existing party without phones', async () => {
    const { phones } = await open({ ...party, phones: [] });
    expect(phones().map((p) => p.value)).toEqual(['']);
  });

  it('loads in order and removes a cleared number on update', async () => {
    const { phones, fill, click, save } = await open(party);
    expect(phones().map((p) => p.value)).toEqual(['0912-345-678', '02-2345-6789']);
    fill(phones()[0], ' ');
    await click('儲存');
    const put = save();
    expect(put.request.body).toEqual({
      name: party.name,
      category: 'person',
      phones: ['02-2345-6789'],
    });
    put.flush({ ...party, ...put.request.body });
  });

  it('maps phones[1] past a blank middle row, then saves the correction', async () => {
    const { phones, fill, click, save, navigate } = await open(party);
    await click('新增電話');
    fill(phones()[1], '  ');
    fill(phones()[2], '000');
    await click('儲存');
    const put = save();
    expect(put.request.body.phones).toEqual(['0912-345-678', '000']);
    const code = 'leasing.party_phone_invalid';
    put.flush(
      {
        type: 'about:blank',
        status: 422,
        code,
        title: '資料有誤',
        errors: [{ code, field: 'phones[1]', message: '請確認電話號碼。' }],
      },
      invalid,
    );
    await vi.waitFor(() =>
      expect(phones()[2].closest('nz-form-control')?.textContent).toContain('請確認電話號碼。'),
    );
    expect(navigate).not.toHaveBeenCalled();
    expect(
      phones().map((p) => p.closest('nz-form-control')?.textContent.includes('請確認電話號碼。')),
    ).toEqual([false, false, true]);
    fill(phones()[2], '0933-222-111');
    await click('儲存');
    const corrected = save();
    expect(corrected.request.body.phones).toEqual(['0912-345-678', '0933-222-111']);
    corrected.flush({ ...party, ...corrected.request.body });
    expect(navigate).toHaveBeenCalledOnce();
  });

  function expectLocked(root: HTMLElement) {
    const controls = root.querySelectorAll('app-repeatable-rows input, app-repeatable-rows button');
    expect(controls).toHaveLength(5);
    for (const control of controls) expect(control.matches(':disabled')).toBe(true);
  }

  it('locks all loaded rows without update and hides unauthorized actions', async () => {
    const { root, button } = await open({ ...party, allowedActions: [] });
    expectLocked(root);
    expect(button('儲存')).toBeUndefined();
    expect(button('刪除')).toBeUndefined();
  });

  it.each(['update', 'delete'])('uses only the granted %s action', async (action) => {
    const { button, name } = await open({ ...party, allowedActions: ['leasing.party.' + action] });
    expect(!!button('儲存')).toBe(action === 'update');
    expect(!!button('刪除')).toBe(action === 'delete');
    expect(name.disabled).toBe(action !== 'update');
  });

  it('blocks a number without digits using the generated request contract', async () => {
    const { phones, fill, click, root, navigate } = await open(party);
    fill(phones()[1], '#-');
    await click('儲存');
    expect(root.textContent).toContain('電話格式不正確');
    expect(document.activeElement).toBe(phones()[1]);
    expect(navigate).not.toHaveBeenCalled();
  });

  it('disables referenced party deletion with the returned reason and leaves editing enabled', async () => {
    const reason = '此客戶仍是幸福大樓的房東，無法刪除。';
    const { root, button, name } = await open({
      ...party,
      allowedActions: ['leasing.party.update'],
      blockedActions: [{ action: 'leasing.party.delete', reason }],
    });
    const control = root.querySelector('[aria-disabled=true][aria-label="刪除"]')!;
    expect(document.getElementById(control.getAttribute('aria-describedby')!)?.textContent).toBe(
      reason,
    );
    expect(button('刪除')?.disabled).toBe(true);
    expect(button('儲存')?.disabled).toBe(false);
    expect(name.disabled).toBe(false);
  });

  it('locks the form during deletion and restores unsaved values on refusal', async () => {
    const { root, fill, name, button, click, phones, navigate } = await open(party);
    fill(name, '未儲存名稱');
    fill(phones()[0], '035221688');
    await click('刪除');
    const ok = document.querySelector<HTMLButtonElement>('[role=dialog] button.ant-btn-primary')!;
    ok.click();
    TestBed.tick();
    const request = TestBed.inject(HttpTestingController).expectOne({
      method: 'DELETE',
      url: record,
    });
    function locked(expected: boolean) {
      for (const input of root.querySelectorAll('input')) expect(input.disabled).toBe(expected);
      for (const label of ['儲存', '刪除', '新增電話', '移除'])
        expect(button(label)!.disabled).toBe(expected);
    }
    locked(true);
    request.flush({ title: '無法刪除' }, invalid);
    TestBed.tick();
    locked(false);
    expect(name.value).toBe('未儲存名稱');
    expect(phones().map((field) => field.value)).toEqual(['035221688', party.phones[1]]);
    expect(navigate).not.toHaveBeenCalled();
  });

  it('keeps the form locked after deletion while returning to the list', async () => {
    const { root, button, click, navigate, name } = await open(party);
    navigate.mockReturnValue(new Promise<boolean>(() => undefined));
    await click('刪除');
    document.querySelector<HTMLButtonElement>('[role=dialog] button.ant-btn-primary')!.click();
    TestBed.tick();
    TestBed.inject(HttpTestingController)
      .expectOne({ method: 'DELETE', url: record })
      .flush(null, { status: 204, statusText: 'No Content' });
    TestBed.tick();
    expect(navigate).toHaveBeenCalledWith(['/parties'], { queryParamsHandling: 'preserve' });
    expectLocked(root);
    expect(name.disabled).toBe(true);
    for (const input of root.querySelectorAll('input')) expect(input.disabled).toBe(true);
    expect(button('儲存')?.disabled).toBe(true);
    expect(button('刪除')?.disabled).toBe(true);
  });

  it('resets the delete lock when the same page opens another party', async () => {
    const { harness, page, root, click, navigate, button } = await open(party);
    const http = TestBed.inject(HttpTestingController);
    navigate.mockReturnValue(new Promise<boolean>(() => undefined));
    await click('刪除');
    document.querySelector<HTMLButtonElement>('[role=dialog] button.ant-btn-primary')!.click();
    TestBed.tick();
    http
      .expectOne({ method: 'DELETE', url: record })
      .flush(null, { status: 204, statusText: 'No Content' });
    TestBed.tick();
    expect(navigate).toHaveBeenCalledWith(['/parties'], { queryParamsHandling: 'preserve' });
    expect(button('刪除')?.disabled).toBe(true);

    const next = { ...party, id: '0193f0a0-0000-7000-8000-000000000004', name: '林小華' };
    const navigation = harness.navigateByUrl('/parties/' + next.id + '/edit', PartyFormPage);
    const request = await vi.waitFor(() =>
      http.expectOne({ method: 'GET', url: collection + '/' + next.id }),
    );
    request.flush(next);
    expect(await navigation).toBe(page);
    await harness.fixture.whenStable();
    expect(root.querySelector<HTMLInputElement>('#name')?.value).toBe(next.name);
    for (const input of root.querySelectorAll('input')) expect(input.disabled).toBe(false);
    expect(button('儲存')?.disabled).toBe(false);
    expect(button('刪除')?.disabled).toBe(false);
  });

  it('locks all loaded rows during save', async () => {
    const { root, save, click, button } = await open(party);
    await click('儲存');
    const put = save();
    expectLocked(root);
    expect(button('刪除')?.disabled).toBe(true);
    put.flush(party);
  });

  it('locks previously loaded rows if the submission reports an unknown outcome', async () => {
    const { root, harness, save, click, navigate } = await open(party);
    const page = harness.routeDebugElement!.query(By.directive(PartyForm))
      .componentInstance as PartyForm;
    // Only creates normally report this state. Exercise the lock on preloaded controls too.
    vi.spyOn(page['creation'], 'outcomeUnknown').mockReturnValue(true);
    await click('儲存');
    save().error(new ProgressEvent('error'));
    expect(page['submission'].outcomeUnknown()).toBe(true);
    expect(root.querySelector('app-action-button')).toBeNull();
    expectLocked(root);
    expect(navigate).not.toHaveBeenCalled();
  });

  it('unlocks after a definitive party refusal on retry and uses a fresh key', async () => {
    const { save, click, name, fill, root } = await open();
    fill(name, party.name);
    await click('儲存');
    const first = save();
    first.error(new ProgressEvent('error'));
    await vi.waitFor(() => expect(root.textContent).toContain('重新送出'));
    expect(name.disabled).toBe(true);
    const key = first.request.headers.get('Idempotency-Key');
    expect(key).toBeTruthy();
    await click('重新送出');
    const retry = save();
    expect(retry.request.headers.get('Idempotency-Key')).toBe(key);
    retry.flush(
      {
        type: 'about:blank',
        status: 422,
        code: 'leasing.party_name_invalid',
        title: '名稱有誤',
        operationRefused: true,
      },
      invalid,
    );
    await vi.waitFor(() => expect(root.textContent).toContain('名稱有誤'));
    await vi.waitFor(() => expect(name.disabled).toBe(false));
    fill(name, '王明');
    await click('儲存');
    const next = save();
    expect(next.request.body.name).toBe('王明');
    expect(next.request.headers.get('Idempotency-Key')).toBeTruthy();
    expect(next.request.headers.get('Idempotency-Key')).not.toBe(
      first.request.headers.get('Idempotency-Key'),
    );
    next.flush({ ...party, name: '王明' }, { status: 201, statusText: 'Created' });
  });

  it('keeps every submitted row locked until retry with the same key and body', async () => {
    const { root, save, click, name, fill, phones, navigate } = await open();
    fill(name, '王小明');
    await click('新增電話');
    fill(phones()[0], '0912-345-678');
    fill(phones()[1], '02-2345-6789');
    await click('儲存');
    const post = save();
    const key = post.request.headers.get('Idempotency-Key');
    expect(key).toBeTruthy();
    post.error(new ProgressEvent('error'));
    await vi.waitFor(() => expect(root.textContent).toContain('重新送出'));
    expectLocked(root);
    expect(navigate).not.toHaveBeenCalled();
    await click('重新送出');
    const retry = save();
    expect(retry.request.body).toEqual(post.request.body);
    expect(retry.request.headers.get('Idempotency-Key')).toBe(key);
    retry.flush(party, { status: 201, statusText: 'Created' });
    expect(navigate).toHaveBeenCalledOnce();
  });

  const identified: Party = {
    ...party,
    identityType: 'passport',
    identityDisplay: 'TES***42',
    allowedActions: ['leasing.party.update', 'leasing.party.view_identity'],
  };
  const full = 'TEST0042';
  const revealRequest = () =>
    TestBed.inject(HttpTestingController).expectOne({
      method: 'GET',
      url: record + '/identity-number',
    });

  async function identityForm(data?: Party) {
    const context = await open(data);
    const { root, harness } = context;
    const form = harness.fixture.debugElement.query(By.directive(PartyForm))
      .componentInstance as PartyForm;
    const identity = form['identity'];
    const input = () => root.querySelector<HTMLInputElement>('#identityNumber');
    const select = async (type: typeof identity.type.value) => {
      identity.type.setValue(type);
      await harness.fixture.whenStable();
    };
    const reveal = async () => {
      await context.click('顯示');
      revealRequest().flush({ identityNumber: full, allowedActions: [] });
      await harness.fixture.whenStable();
      expect(root.textContent).toContain(full);
    };
    return { ...context, input, identity, select, reveal };
  }

  it('LEASE-026 focuses the missing name before an overlong passport number', async () => {
    const { name, select, input, fill, click, identity } = await identityForm();
    await select('passport');
    fill(input()!, 'A'.repeat(41));
    await click('儲存');
    expect(identity.number.invalid).toBe(true);
    expect(document.activeElement).toBe(name);
  });

  it('LEASE-026 defaults to no number and drops incompatible selections in both directions', async () => {
    const { root, input, select, fill, harness, identity } = await identityForm();
    expect(root.querySelector('nz-select')?.textContent).toContain('不填寫');
    expect(input()).toBeNull();
    await select('national_id');
    fill(input()!, 'fake');
    const categories = root.querySelectorAll<HTMLElement>('[nz-radio]');
    for (const index of [1, 0]) {
      categories[index].click();
      await harness.fixture.whenStable();
      expect(identity.type.value).toBe('');
      expect(identity.number.value).toBe('');
      expect(input()).toBeNull();
      if (index === 1) await select('business_id');
    }
  });

  function expectIdentityMarkers(root: HTMLElement, required: boolean) {
    const labels = Array.from(root.querySelectorAll('nz-form-label'));
    const label = (text: string) => labels.find((item) => item.textContent.trim() === text);
    expect(label('證號類別')?.querySelector('.ant-form-item-required')).toBeNull();
    const number = label('證號');
    expect(number).toBeDefined();
    expect(!!number?.querySelector('.ant-form-item-required')).toBe(required);
  }

  it.each([
    ['switching types', identified],
    ['adding a first number', party],
  ] as const)('LEASE-026 requires only the number when %s', async (_, data) => {
    const { root, select, input } = await identityForm(data);
    await select('national_id');
    expect(input()).not.toBeNull();
    expectIdentityMarkers(root, true);
  });

  it('LEASE-026 updates the required marker when switching types during replacement and back', async () => {
    const { root, input, click, select } = await identityForm(identified);
    expect(root.textContent).toContain('TES***42');
    expect(input()).toBeNull();
    expectIdentityMarkers(root, false);

    await click('變更證號');
    expect(input()).not.toBeNull();
    expectIdentityMarkers(root, false);

    await select('national_id');
    expect(input()).not.toBeNull();
    expectIdentityMarkers(root, true);

    await select('passport');
    expect(root.textContent).toContain('TES***42');
    expect(input()).toBeNull();
    expectIdentityMarkers(root, false);
  });

  it('LEASE-026 leaves the masked number and optional replacement unmarked', async () => {
    const { root, input, click } = await identityForm(identified);
    expect(root.textContent).toContain('TES***42');
    expect(input()).toBeNull();
    expectIdentityMarkers(root, false);
    await click('變更證號');
    expect(input()).not.toBeNull();
    expectIdentityMarkers(root, false);
  });

  it.each([
    ['identityNumber', '', 'leasing.party_identity_required', '請填寫證號', 422],
    ['identityNumber', 'invalid!', 'platform.invalid_request', '證號格式錯誤', 422],
    ['identityNumber', full, 'leasing.party_identity_taken', '證號已使用', 409],
    ['identityType', 'fake', 'platform.invalid_request', '請確認證號類別', 422],
  ] as const)(
    'LEASE-026 shows %s errors from the server for %j',
    async (field, value, code, message, status) => {
      const { root, input, select, fill, name, click, save } = await identityForm();
      fill(name, party.name);
      await select('national_id');
      expectIdentityMarkers(root, true);
      fill(input()!, value);
      await click('儲存');
      const post = save();
      expect(post.request.body.identityType).toBe('national_id');
      expect(post.request.body.identityNumber).toBe(value || undefined);
      post.flush(
        {
          type: 'about:blank',
          status,
          title: '資料有誤',
          code,
          errors: [{ field, code, message }],
        },
        { ...invalid, status },
      );
      await vi.waitFor(() =>
        expect(root.querySelector('#' + field)?.closest('nz-form-control')?.textContent).toContain(
          message,
        ),
      );
    },
  );

  it('LEASE-026 opens a blank replacement and cancels back to the mask', async () => {
    const { root, click, input, fill, identity, save, button } = await identityForm(identified);
    expect(root.textContent).toContain('TES***42');
    expect(input()).toBeNull();
    await click('變更證號');
    expect(input()!.value).toBe('');
    fill(input()!, 'NEW0042');
    await click('取消變更');
    expect(input()).toBeNull();
    expect(identity.number.value).toBe('');
    expect(root.textContent).toContain('TES***42');
    await click('儲存');
    expect(button('顯示')?.disabled).toBe(true);
    expect(save().request.body).not.toHaveProperty('identityNumber');
  });

  it('LEASE-026 replaces a number and locks cancellation until save completes', async () => {
    const { click, input, fill, button, save, identity } = await identityForm(identified);
    await click('變更證號');
    fill(input()!, 'ｔｅｓｔ00');
    await click('儲存');
    const put = save();
    expect(put.request.body).toMatchObject({
      identityType: 'passport',
      identityNumber: 'ｔｅｓｔ00',
    });
    expect(input()!.disabled).toBe(true);
    expect(button('取消變更')?.disabled).toBe(true);
    put.flush(identified);
    expect(identity.number.value).toBe('');
  });

  it('LEASE-026 starts another type blank and removes both fields on opt-out', async () => {
    const { select, input, fill, save, click } = await identityForm(identified);
    await select('resident_permit');
    expect(input()!.value).toBe('');
    fill(input()!, 'fake');
    await select('');
    expect(input()).toBeNull();
    await click('儲存');
    const body = save().request.body;
    expect(body).not.toHaveProperty('identityType');
    expect(body).not.toHaveProperty('identityNumber');
  });

  it('LEASE-027 saves unchanged after viewing without submitting or retaining either display', async () => {
    const { root, click, reveal, button, save, identity, harness } = await identityForm(identified);
    await reveal();
    await click('儲存');
    expect(button('隱藏')?.disabled).toBe(true);
    expect(button('變更證號')?.disabled).toBe(true);
    expect(identity.type.disabled).toBe(true);
    const put = save();
    expect(put.request.body).toStrictEqual({
      category: party.category,
      name: party.name,
      phones: party.phones,
      identityType: 'passport',
    });
    put.flush(identified);
    await harness.fixture.whenStable();
    expect(identity.revealed()).toBe('');
    expect(root.textContent).not.toContain(full);
  });

  it('LEASE-027 requires view permission even with update permission', async () => {
    const { button, root } = await identityForm({
      ...identified,
      allowedActions: ['leasing.party.update'],
    });
    expect(button('顯示')).toBeUndefined();
    expect(root.textContent).toContain('TES***42');
  });

  it('LEASE-027 allows read-only viewing, masks failures and fetches again after hiding', async () => {
    const { button, identity, click, root, reveal, harness } = await identityForm({
      ...identified,
      allowedActions: ['leasing.party.view_identity'],
    });
    expect(identity.type.disabled).toBe(true);
    expect(root.querySelector<HTMLInputElement>('#identityType:disabled')?.value).toBe('護照');
    expect(button('變更證號')).toBeUndefined();
    await click('顯示');
    expect(button('顯示')?.disabled).toBe(true);
    await click('顯示');
    revealRequest().flush(
      {
        type: 'about:blank',
        status: 404,
        title: '查無證號',
        code: 'leasing.party_identity_not_found',
      },
      { ...invalid, status: 404 },
    );
    await vi.waitFor(() => expect(document.body.textContent).toContain('查無證號'));
    await vi.waitFor(() => expect(button('顯示')?.disabled).toBe(false));
    expect(root.textContent).toContain('TES***42');
    await reveal();
    await click('隱藏');
    expect(identity.revealed()).toBe('');
    expect(root.textContent).toContain('TES***42');
    await reveal();
    harness.fixture.destroy();
    expect(identity.revealed()).toBe('');
  });

  it('LEASE-027 clears the revealed number when reusing the route for another party', async () => {
    const { harness, reveal, identity, root } = await identityForm(identified);
    await reveal();
    const next = { ...party, id: '0193f0a0-0000-7000-8000-000000000004' };
    const navigation = harness.navigateByUrl('/parties/' + next.id + '/edit', PartyFormPage);
    const request = await vi.waitFor(() =>
      TestBed.inject(HttpTestingController).expectOne(collection + '/' + next.id),
    );
    request.flush(next);
    await navigation;
    await harness.fixture.whenStable();
    expect(identity.revealed()).toBe('');
    expect(root.textContent).not.toContain(full);
  });

  it('LEASE-027 cancels a pending reveal on exit', async () => {
    const { click, harness } = await identityForm(identified);
    await click('顯示');
    const pending = revealRequest();
    harness.fixture.destroy();
    expect(pending.cancelled).toBe(true);
  });

  it('LEASE-027 locks both fields on unknown outcome and clears input after retry', async () => {
    const { select, fill, name, input, identity, click, save, harness } = await identityForm();
    fill(name, party.name);
    await select('passport');
    fill(input()!, full);
    await click('儲存');
    save().flush(null, { status: 503, statusText: 'Unavailable' });
    await harness.fixture.whenStable();
    expect(identity.type.disabled).toBe(true);
    expect(input()!.disabled).toBe(true);
    await click('重新送出');
    const retry = save();
    expect(retry.request.body.identityNumber).toBe(full);
    retry.flush(identified);
    expect(identity.number.value).toBe('');
  });

  it('LEASE-028 keeps invalid personal details but skips them on company save', async () => {
    const { root, fill, click, harness, save } = await open({ ...party, birthDate: '2000-02-29' });
    const input = (id: string) => root.querySelector<HTMLInputElement>('#' + id)!;
    const switchTo = async (category: string) => {
      root.querySelector<HTMLElement>(`[nzValue="${category}"]`)!.click();
      await harness.fixture.whenStable();
    };
    const address = '址'.repeat(101);
    fill(input('registeredAddress'), address);
    fill(input('occupation'), '設計師');
    fill(input('emergencyContact'), '王先生 02-2345-6789');
    await click('儲存');
    expect(root.textContent).toContain('戶籍地址最多 100 字');
    await switchTo('company');
    expect(input('birthDate')).toBeNull();
    expect(input('occupation')).toBeNull();
    expect(input('registeredAddress')).toBeNull();
    await switchTo('person');
    expect(input('birthDate').value).toBe('2000-02-29');
    expect(input('occupation').value).toBe('設計師');
    expect(input('registeredAddress').value).toBe(address);
    await switchTo('company');
    await click('儲存');
    const put = save();
    expect(put.request.body).toStrictEqual({
      category: 'company',
      name: party.name,
      phones: party.phones,
      emergencyContact: '王先生 02-2345-6789',
    });
    put.flush({ ...party, ...put.request.body });
  });

  it.each([
    ['occupation', 50, '職業'],
    ['emergencyContact', 100, '緊急聯絡人'],
  ] as const)('LEASE-028 checks the contract limit for %s', async (field, limit, label) => {
    const { root, fill, click, save } = await open(party);
    const input = root.querySelector<HTMLInputElement>('#' + field)!;
    fill(input, '字'.repeat(limit + 1));
    await click('儲存');
    expect(root.textContent).toContain(`${label}最多 ${limit} 字`);
    const value = '　' + '字'.repeat(limit) + ' ';
    fill(input, value);
    await click('儲存');
    const put = save();
    expect(put.request.body[field]).toBe(value);
    put.flush({ ...party, [field]: value.trim() });
  });

  const otherDetails = {
    birthDate: '1990-05-20',
    occupation: '設計師',
    registeredAddress: '測試路一號',
    emergencyContact: '王先生 02-2345-6789',
  };

  it('LEASE-028 renders each backend error below its detail field', async () => {
    const { root, click, save } = await open({ ...party, ...otherDetails });
    const errors = [
      {
        field: 'birthDate',
        code: 'leasing.party_birth_date_in_future',
        message: '生日不可晚於今天',
      },
      {
        field: 'registeredAddress',
        code: 'leasing.party_registered_address_too_long',
        message: '戶籍地址最多 100 個字',
      },
      {
        field: 'occupation',
        code: 'leasing.party_occupation_too_long',
        message: '職業最多 50 個字',
      },
      {
        field: 'emergencyContact',
        code: 'leasing.party_emergency_contact_too_long',
        message: '緊急聯絡人最多 100 個字',
      },
    ];
    await click('儲存');
    save().flush(
      { type: 'about:blank', title: '資料有誤', status: 422, code: errors[0].code, errors },
      invalid,
    );
    await vi.waitFor(() => {
      for (const { field, message } of errors) {
        const control = root.querySelector('#' + field)!.closest('nz-form-control')!;
        expect(control.querySelector('.ant-form-item-explain-error')?.textContent?.trim()).toBe(
          message,
        );
      }
    });
  });

  it('LEASE-028 disables all four details without update permission', async () => {
    const { root } = await open({ ...party, ...otherDetails, allowedActions: [] });
    for (const [field, value] of Object.entries(otherDetails)) {
      const input = root.querySelector<HTMLInputElement>('#' + field)!;
      expect(input.value).toBe(value);
      expect(input.disabled).toBe(true);
    }
  });

  it('LEASE-028 keeps a future birthday error across category changes until company save', async () => {
    const { root, harness, click } = await open();
    const switchTo = async (category: string) => {
      root.querySelector<HTMLElement>(`[nzValue="${category}"]`)!.click();
      await harness.fixture.whenStable();
    };
    typeBirthday(root, '2099-01-01');
    root.querySelector('#birthDate')!.dispatchEvent(new FocusEvent('focusout', { bubbles: true }));
    await harness.fixture.whenStable();
    expect(root.textContent).toContain('生日不可晚於今天');

    await switchTo('company');
    expect(root.querySelector('#birthDate')).toBeNull();
    await switchTo('person');
    expect(root.querySelector<HTMLInputElement>('#birthDate')!.value).toBe('2099-01-01');
    expect(root.textContent).toContain('生日不可晚於今天');

    await switchTo('company');
    await click('儲存');
    await switchTo('person');
    expect(root.textContent).not.toContain('生日不可晚於今天');
  });

  it('LEASE-028 waits for validation before showing a loaded future birthday error', async () => {
    const { root, click } = await open({ ...party, birthDate: '2099-01-01' });
    expect(root.querySelector<HTMLInputElement>('#birthDate')!.value).toBe('2099-01-01');
    expect(root.textContent).not.toContain('生日不可晚於今天');
    await click('儲存');
    expect(root.textContent).toContain('生日不可晚於今天');
  });

  it('LEASE-028 omits cleared birthday and occupation on update', async () => {
    const { root, fill, click, save } = await open({ ...party, ...otherDetails });
    const birthday = root.querySelector<HTMLInputElement>('#birthDate')!;
    expect(birthday.value).toBe(otherDetails.birthDate);
    birthday.value = '';
    birthday.dispatchEvent(new Event('input', { bubbles: true }));
    fill(root.querySelector<HTMLInputElement>('#occupation')!, '');
    await click('儲存');
    const put = save();
    expect(put.request.body).toStrictEqual({
      name: party.name,
      category: 'person',
      phones: party.phones,
      registeredAddress: otherDetails.registeredAddress,
      emergencyContact: otherDetails.emergencyContact,
    });
    put.flush({ ...party, ...put.request.body });
  });

  function typeBirthday(root: Element, text: string) {
    const input = root.querySelector<HTMLInputElement>('#birthDate')!;
    input.value = text;
    input.dispatchEvent(new Event('input', { bubbles: true }));
  }

  it.each(['1985-01-01', '1985-1-1', '1985/1/1', '19850101'])(
    'LEASE-028 submits %s without waiting for blur',
    async (text) => {
      const { root, click, save } = await open({ ...party, ...otherDetails });
      typeBirthday(root, text);
      await click('儲存');
      const put = save();
      expect(put.request.body.birthDate).toBe('1985-01-01');
      put.flush({ ...party, ...put.request.body });
    },
  );

  it.each([
    ['1985-02-30', '生日格式不正確', '1985/1/1'],
    ['74-01-01', '生日格式不正確', ''],
    ['2999-01-01', '生日不可晚於今天', '19850101'],
  ])('LEASE-028 blocks %s until corrected or cleared', async (text, message, replacement) => {
    const { root, click, save } = await open({ ...party, ...otherDetails });
    typeBirthday(root, text);
    await click('儲存');
    TestBed.inject(HttpTestingController).expectNone({ method: 'PUT', url: record });
    const item = root.querySelector('#birthDate')!.closest('nz-form-control')!;
    expect(item.querySelector('.ant-form-item-explain-error')?.textContent?.trim()).toBe(message);
    typeBirthday(root, replacement);
    await click('儲存');
    const put = save();
    if (replacement) expect(put.request.body.birthDate).toBe('1985-01-01');
    else expect(put.request.body).not.toHaveProperty('birthDate');
    put.flush({ ...party, ...put.request.body });
  });
});
