import { onTestFinished } from 'vitest';
import { TestBed } from '@angular/core/testing';
import { provideRouter, Router } from '@angular/router';
import { RouterTestingHarness } from '@angular/router/testing';
import { NzMessageService } from 'ng-zorro-antd/message';
import { CurrentUser } from '../../../core/current-user';
import { PropertyFormPage } from './property-form-page';
import { By } from '@angular/platform-browser';
import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { PropertyForm } from './property-form';

const collection = '/api/v1/properties';

const landlordId = '0193f0a0-0000-7000-8000-000000000000';
const otherId = '0193f0a0-0000-7000-8000-000000000001';
const noPhone = '0193f0a0-0000-7000-8000-000000000002';
const lift = {
  id: otherId,
  name: '電梯',
  category: 'public',
  status: 'active',
  allowedActions: [],
};
const required = { name: '安和大樓', address: '安和路一段 12 號', landlordId };

describe('PropertyFormPage', () => {
  afterEach(() => TestBed.inject(HttpTestingController).verify());

  async function open(actions = ['leasing.property.create']) {
    TestBed.configureTestingModule({
      providers: [
        provideHttpClient(),
        provideHttpClientTesting(),
        provideRouter([{ path: 'properties/new', component: PropertyFormPage }]),
        { provide: CurrentUser, useValue: { can: (action: string) => actions.includes(action) } },
      ],
    });
    const harness = await RouterTestingHarness.create('/properties/new?status=ended&page=2');
    const root = harness.routeNativeElement!;
    TestBed.inject(HttpTestingController)
      .expectOne((req) => req.url === '/api/v1/facilities')
      .flush({ items: [lift], total: 1, page: 1, pageSize: 100 });
    await harness.fixture.whenStable();
    const component = harness.routeDebugElement!.query(By.directive(PropertyForm))
      .componentInstance as PropertyForm;
    const form = component['form'];
    const http = TestBed.inject(HttpTestingController);
    const create = () => http.expectOne({ method: 'POST', url: collection });
    const navigate = vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);
    const success = vi.spyOn(TestBed.inject(NzMessageService), 'success');
    const save = () => root.querySelector<HTMLButtonElement>('button[type=submit]')!.click();
    const stable = () => harness.fixture.whenStable();
    const field = (id: string) => root.querySelector('#' + id)!.closest('nz-form-item')!;
    return { harness, http, root, form, save, stable, create, navigate, success, field };
  }

  it('starts with null IDs and focuses each missing field in screen order', async () => {
    const { root, form, save, stable, http, field } = await open();
    expect(form.getRawValue()).toMatchObject({ landlordId: null, contactId: null });
    save();
    await stable();
    expect(document.activeElement).toBe(root.querySelector('#name'));
    expect(field('name').textContent).toContain('請填寫名稱');
    expect(field('address').textContent).toContain('請填寫地址');
    form.controls.name.setValue(required.name);
    save();
    await stable();
    expect(document.activeElement).toBe(root.querySelector('#address'));
    form.controls.address.setValue(required.address);
    save();
    await stable();
    expect(field('landlordId').textContent).toContain('請選擇房東');
    expect(document.activeElement).toBe(root.querySelector('#landlordId'));
    http.expectNone(collection);
  });

  it('omits an unselected contact and preserves both multiline notes verbatim', async () => {
    const { root, form, save, create, navigate, success, http } = await open();
    const notes = { note: ' 前段\n後段 ', facilityNote: '電梯\n車位' };
    expect(Array.from(root.querySelectorAll('textarea'), (el) => el.maxLength)).toEqual([
      2000, 2000,
    ]);
    form.patchValue({ ...required, ...notes });
    save();
    const post = create();
    expect(post.request.body).toStrictEqual({
      ...required,
      shortName: '',
      ...notes,
      facilityIds: [],
    });
    expect(post.request.headers.get('Idempotency-Key')).toBeTruthy();
    expect(Object.values(form.controls).every((control) => control.disabled)).toBe(true);
    save();
    http.expectNone(collection);
    post.flush({}, { status: 201, statusText: 'Created' });
    await vi.waitFor(() => expect(success).toHaveBeenCalledWith('已儲存'));
    expect(navigate).toHaveBeenCalledWith(['/properties'], { queryParamsHandling: 'preserve' });
  });

  it('LEASE-003 creates with an empty visible facility selection', async () => {
    const { root, form, save, create } = await open();
    expect(form.controls.facilityIds.value).toStrictEqual([]);
    const groups = root.querySelectorAll('nz-checkbox-group[formControlName="facilityIds"]');
    expect(groups).toHaveLength(1);
    expect(groups[0].textContent?.trim()).toBe('電梯');
    expect(groups[0].querySelector('input:not(:checked)')).toBeTruthy();
    form.patchValue(required);
    save();
    expect(create().request.body.facilityIds).toStrictEqual([]);
  });

  it('submits the checked facility and locks it while saving and after an unknown outcome', async () => {
    const { form, root, save, create, stable } = await open();
    form.patchValue(required);
    const box = root.querySelector<HTMLInputElement>('input[type=checkbox]')!;
    box.click();
    save();
    const post = create();
    expect(post.request.body.facilityIds).toEqual([lift.id]);
    await stable();
    expect(box.checked && box.disabled).toBe(true);
    post.flush({}, { status: 503, statusText: 'Unavailable' });
    await vi.waitFor(() => expect(root.textContent).toContain('無法確認是否已新增'));
    expect(box.checked && box.disabled).toBe(true);
  });

  it('allows the landlord as contact and follows a change of landlord', async () => {
    const { form, save, create, navigate } = await open();
    form.patchValue({ ...required, contactId: landlordId });
    form.controls.landlordId.setValue(otherId);
    expect(form.controls.contactId.value).toBeNull();
    form.controls.contactId.setValue(otherId);
    save();
    const post = create();
    expect(post.request.body).toMatchObject({ landlordId: otherId, contactId: otherId });
    post.flush({}, { status: 201, statusText: 'Created' });
    await vi.waitFor(() => expect(navigate).toHaveBeenCalled());
  });

  it('shows all field errors and uses a fresh key after correction', async () => {
    const { form, field, save, create, navigate } = await open();
    form.patchValue({ ...required, name: '幸福大樓', contactId: noPhone });
    save();
    const first = create();
    const code = 'leasing.property_party_phone_required';
    first.flush(
      {
        type: 'about:blank',
        status: 422,
        title: '請修正以下欄位。',
        code,
        operationRefused: true,
        errors: [
          { field: 'name', code: 'leasing.property_name_taken', message: '物業名稱重複' },
          { field: 'contactId', code, message: '聯絡人沒有電話' },
        ],
      },
      {
        status: 422,
        statusText: 'Invalid',
        headers: { 'Content-Type': 'application/problem+json' },
      },
    );
    await vi.waitFor(() => expect(field('name').textContent).toContain('物業名稱重複'));
    expect(field('contactId').textContent).toContain('聯絡人沒有電話');
    form.patchValue({ name: required.name, contactId: otherId });
    save();
    const post = create();
    expect(post.request.headers.get('Idempotency-Key')).toBeTruthy();
    expect(post.request.headers.get('Idempotency-Key')).not.toEqual(
      first.request.headers.get('Idempotency-Key'),
    );
    expect(post.request.body.contactId).toBe(otherId);
    post.flush({}, { status: 201, statusText: 'Created' });
    await vi.waitFor(() => expect(navigate).toHaveBeenCalled());
  });

  it('keeps every field locked until the identical keyed retry succeeds', async () => {
    const { root, form, save, create, navigate } = await open();
    form.patchValue({ ...required, name: '結果未知', contactId: otherId });
    save();
    const first = create();
    first.flush({}, { status: 503, statusText: 'Unavailable' });
    await vi.waitFor(() => expect(root.textContent).toContain('無法確認是否已新增'));
    expect(Object.values(form.controls).every((control) => control.disabled)).toBe(true);
    expect(root.querySelector('button[type=submit]')).toBeNull();
    root.querySelector<HTMLButtonElement>('nz-alert button')!.click();
    const post = create();
    expect(post.request.body).toStrictEqual(first.request.body);
    expect(first.request.headers.get('Idempotency-Key')).toBeTruthy();
    expect(post.request.headers.get('Idempotency-Key')).toBe(
      first.request.headers.get('Idempotency-Key'),
    );
    post.flush({}, { status: 201, statusText: 'Created' });
    await vi.waitFor(() => expect(navigate).toHaveBeenCalled());
  });

  it('keeps the list query and hides party creation without its grant', async () => {
    const { root } = await open();
    expect(root.querySelector('a[href="/parties/new"]')).toBeNull();
    expect(root.querySelector('a[href="/properties?status=ended&page=2"]')).toBeTruthy();
  });

  it.each(['landlordId', 'contactId'] as const)(
    'refreshes the same empty search on return for %s',
    async (id) => {
      const { harness, http, root, form } = await open([
        'leasing.property.create',
        'leasing.party.create',
      ]);
      form.patchValue({ name: required.name, address: required.address, note: '保留內容' });
      const input = root.querySelector<HTMLInputElement>('#' + id)!;
      const key = (key: string, keyCode: number) => {
        input.dispatchEvent(new KeyboardEvent('keydown', { key, keyCode, bubbles: true }));
        harness.detectChanges();
      };
      const search = (query: string | null) =>
        http.expectOne(
          (req) =>
            req.method === 'GET' && req.url === '/api/v1/parties' && req.params.get('q') === query,
        );
      const empty = { items: [], total: 0, page: 1, pageSize: 20 };
      // jsdom has no scrolling implementation for the CDK virtual viewport.
      if (!HTMLElement.prototype.scrollTo) {
        Object.defineProperty(HTMLElement.prototype, 'scrollTo', {
          configurable: true,
          value: vi.fn(),
        });
        onTestFinished(() => {
          Reflect.deleteProperty(HTMLElement.prototype, 'scrollTo');
        });
      }
      key('ArrowDown', 40);
      search(null).flush(empty);
      input.value = '林怡君';
      input.dispatchEvent(new Event('input', { bubbles: true }));
      harness.detectChanges();
      const before = await vi.waitFor(() => search('林怡君'));
      expect(before.request.params.get('pageSize')).toBe('20');
      before.flush(empty);
      harness.detectChanges();
      const menu = () => document.querySelector('.ant-select-dropdown');
      expect(menu()?.textContent).toContain('沒有符合的資料');
      expect(menu()?.querySelector('a[href="/parties/new"][target="_blank"]')).toBeTruthy();

      const visibility = vi.spyOn(document, 'visibilityState', 'get').mockReturnValue('visible');
      document.dispatchEvent(new Event('visibilitychange'));
      visibility.mockRestore();
      const party = {
        id: otherId,
        name: '林怡君',
        category: 'person',
        phones: ['0933-456-789'],
        allowedActions: [],
        blockedActions: [],
      };
      search('林怡君').flush({ ...empty, items: [party], total: 1 });
      harness.detectChanges();
      await vi.waitFor(() => expect(menu()?.textContent).toContain('林怡君'));
      key('Enter', 13);
      expect(form.getRawValue()).toMatchObject({
        [id]: otherId,
        name: required.name,
        address: required.address,
        note: '保留內容',
      });
    },
  );

  it.each(['landlordId', 'contactId'])(
    'hides party creation in the empty %s dropdown without its grant',
    async (id) => {
      const { harness, http, root } = await open(['leasing.property.create', 'leasing.party.list']);
      const input = root.querySelector<HTMLInputElement>('#' + id)!;
      input.dispatchEvent(
        new KeyboardEvent('keydown', { key: 'ArrowDown', keyCode: 40, bubbles: true }),
      );
      harness.detectChanges();
      const request = http.expectOne(
        (req) => req.method === 'GET' && req.url === '/api/v1/parties',
      );
      request.flush({ items: [], total: 0, page: 1, pageSize: 20 });
      harness.detectChanges();
      const dropdown = document.querySelector('.ant-select-dropdown')!;
      expect(dropdown.textContent).toContain('沒有符合的資料');
      expect(dropdown.querySelector('a[href="/parties/new"]')).toBeNull();
    },
  );

  it('cannot save with only the party list grant', async () => {
    const { root, form, http } = await open(['leasing.party.list']);
    expect(form.disabled).toBe(true);
    expect(root.querySelector('button[type=submit]')).toBeNull();
    root.querySelector('form')!.dispatchEvent(new Event('submit'));
    http.expectNone(collection);
  });

  it('opens party creation separately with its own grant', async () => {
    const { root } = await open(['leasing.property.create', 'leasing.party.create']);
    expect(root.querySelector('a[href="/parties/new"][target="_blank"]')).toBeTruthy();
  });
});
