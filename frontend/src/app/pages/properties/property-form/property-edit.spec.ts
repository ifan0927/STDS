import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { By } from '@angular/platform-browser';
import { provideRouter } from '@angular/router';
import { RouterTestingHarness } from '@angular/router/testing';
import type { Property } from '../../../api/generated/client/model';
import { CurrentUser } from '../../../core/current-user';
import { PropertyForm } from './property-form';
import { PropertyFormPage } from './property-form-page';

const id = '0193f0a0-0000-7000-8000-000000000000';
const landlordId = '0193f0a0-0000-7000-8000-000000000001';
const contactId = '0193f0a0-0000-7000-8000-000000000002';
const endpoint = '/api/v1/properties/' + id;
const details = {
  name: '天晴大廈',
  shortName: '天晴',
  address: '天晴路 7 號',
  facilityNote: '  電梯\r\n每月保養  ',
  note: ' 前段\n\n後段　',
};
const property: Property = {
  ...details,
  id,
  displayName: details.shortName,
  facilities: [],
  landlord: { id: landlordId, name: '春和置業', category: 'company', phones: ['02-22223333'] },
  contact: { id: contactId, name: '林怡君', category: 'person', phones: ['0912-345678'] },
  status: 'managed',
  allowedActions: ['leasing.property.update'],
  blockedActions: [],
};

describe('editing a property', () => {
  beforeEach(() => {
    TestBed.configureTestingModule({
      providers: [
        provideHttpClient(),
        provideHttpClientTesting(),
        provideRouter([{ path: 'properties/:id/edit', component: PropertyFormPage }]),
        { provide: CurrentUser, useValue: { can: () => false } },
      ],
    });
  });
  afterEach(() => TestBed.inject(HttpTestingController).verify());

  async function open(record = property) {
    const harness = await RouterTestingHarness.create('/properties/' + id + '/edit');
    const http = TestBed.inject(HttpTestingController);
    const root = harness.routeNativeElement!;
    expect(root.querySelector('h1')?.textContent).toBe('編輯物業');
    http.expectOne({ method: 'GET', url: endpoint }).flush(record);
    const items = record.facilities.map((item) => ({
      ...item,
      category: 'public',
      allowedActions: [],
    }));
    http
      .expectOne((req) => req.url === '/api/v1/facilities')
      .flush({ items, total: items.length, page: 1, pageSize: 100 });
    await harness.fixture.whenStable();
    const component = harness.routeDebugElement!.query(By.directive(PropertyForm))
      .componentInstance as PropertyForm;
    const form = component['form'];
    const field = (name: string) => root.querySelector('#' + name)!.closest('nz-form-item')!;
    function save() {
      root.querySelector<HTMLButtonElement>('button[type=submit]')!.click();
      const put = http.expectOne({ method: 'PUT', url: endpoint });
      expect(put.request.headers.has('Idempotency-Key')).toBe(false);
      return put;
    }
    return { root, form, field, save };
  }

  async function loadSecondPage() {
    const harness = await RouterTestingHarness.create('/properties/' + id + '/edit');
    const http = TestBed.inject(HttpTestingController);
    http.expectOne(endpoint).flush(property);
    const page = (number: number) =>
      http.expectOne(
        (req) =>
          req.method === 'GET' &&
          req.url === '/api/v1/facilities' &&
          req.params.get('category') === 'public' &&
          req.params.get('page') === String(number),
      );
    const lift = { id, name: '電梯', category: 'public', status: 'active', allowedActions: [] };
    page(1).flush({
      page: 1,
      pageSize: 2,
      total: 4,
      items: [{ ...lift, id: landlordId, name: '床組', category: 'room' }, lift],
    });
    harness.detectChanges();
    expect(harness.routeNativeElement!.querySelector('form')).toBeNull();
    return { harness, second: page(2), lift };
  }

  it('keeps public options in server order across pages and omits room and inactive items', async () => {
    const { harness, second, lift } = await loadSecondPage();
    second.flush({
      page: 2,
      pageSize: 2,
      total: 4,
      items: [
        { ...lift, id: contactId, name: '泳池', status: 'inactive' },
        { ...lift, id: '0193f0a0-0000-7000-8000-000000000003', name: '大廳' },
      ],
    });
    await harness.fixture.whenStable();
    const root = harness.routeNativeElement!;
    expect(
      Array.from(root.querySelectorAll('nz-checkbox-group label'), (el) => el.textContent?.trim()),
    ).toEqual(['電梯', '大廳']);
    expect(root.querySelector('input:checked')).toBeNull();
  });

  it('replaces the entire form on a later facility page failure', async () => {
    const { harness, second } = await loadSecondPage();
    second.flush({}, { status: 500, statusText: 'Unavailable' });
    await harness.fixture.whenStable();
    const root = harness.routeNativeElement!;
    expect(root.querySelector('app-view-state nz-alert')).toBeTruthy();
    expect(root.querySelector('form, button[type=submit]')).toBeNull();
  });

  it('rejects an invalid path without a request', async () => {
    const harness = await RouterTestingHarness.create('/properties/x%2F..%2F' + id + '/edit');
    await harness.fixture.whenStable();
    expect(harness.routeNativeElement!.textContent).toContain('找不到此物業');
    expect(harness.routeNativeElement!.querySelector('form')).toBeNull();
    TestBed.inject(HttpTestingController).expectNone(() => true);
  });

  it('prefills both parties without a search and sends unchanged notes verbatim', async () => {
    const { field, save, form } = await open();
    expect(field('landlordId').textContent).toContain('春和置業');
    expect(field('contactId').textContent).toContain('林怡君');
    const body = { ...details, landlordId, contactId, facilityIds: [] };
    expect(form.getRawValue()).toStrictEqual(body);
    expect(save().request.body).toStrictEqual(body);
  });

  it('LEASE-003 keeps active and inactive facilities when only the name changes', async () => {
    const facilities = [
      { id: '0193f0a0-0000-7000-8000-000000000004', name: '大廳', status: 'active' as const },
      { id: '0193f0a0-0000-7000-8000-000000000003', name: '泳池', status: 'inactive' as const },
    ];
    const { root, form, save } = await open({ ...property, facilities });
    const facilityIds = facilities.map(({ id }) => id);
    expect(form.controls.facilityIds.value).toStrictEqual(facilityIds);
    const groups = root.querySelectorAll('nz-checkbox-group[formControlName="facilityIds"]');
    expect(groups).toHaveLength(1);
    const checked = groups[0].querySelectorAll('input:checked');
    expect(checked).toHaveLength(2);
    expect(checked[0].closest('label')?.textContent?.trim()).toBe('大廳');
    expect(checked[1].closest('label')?.textContent?.trim()).toBe('泳池（已停用）');
    form.controls.name.setValue('晴天大廈');
    expect(save().request.body).toStrictEqual({
      ...details,
      name: '晴天大廈',
      landlordId,
      contactId,
      facilityIds,
    });
  });

  it('allows rechecking an inactive facility until removal is saved', async () => {
    const pool = {
      id: '0193f0a0-0000-7000-8000-000000000003',
      name: '泳池',
      status: 'inactive' as const,
    };
    const { root, save, form } = await open({ ...property, facilities: [pool] });
    const box = root.querySelector<HTMLInputElement>('input[type=checkbox]')!;
    box.click();
    expect(form.controls.facilityIds.value).toEqual([]);
    box.click();
    expect(form.controls.facilityIds.value).toEqual([pool.id]);
    box.click();
    expect(save().request.body.facilityIds).toEqual([]);
  });

  const hall = {
    id: '0193f0a0-0000-7000-8000-000000000004',
    name: '大廳',
    status: 'active' as const,
  };
  const pool = {
    id: '0193f0a0-0000-7000-8000-000000000003',
    name: '泳池',
    status: 'inactive' as const,
  };

  it('submits only the remaining active facility after unchecking the inactive one', async () => {
    const { root, save } = await open({ ...property, facilities: [pool, hall] });
    const boxes = root.querySelectorAll<HTMLInputElement>('nz-checkbox-group input:checked');
    expect(boxes).toHaveLength(2);
    expect(boxes[0].closest('label')?.textContent).toContain('泳池（已停用）');
    boxes[0].click();
    expect(save().request.body.facilityIds).toStrictEqual([hall.id]);
  });

  it.each([1, 2])(
    'shows one alert for %i rejected facility IDs without losing edits',
    async (count) => {
      const facilities = [hall, pool].slice(0, count);
      const { root, form, save } = await open({ ...property, facilities });
      form.controls.note.setValue('保留備註');
      const before = form.getRawValue();
      const code = 'leasing.property_facility_unavailable';
      const message = '這個設施不能選用，請重新選擇';
      const errors = facilities.map((_, i) => ({ field: `facilityIds[${i}]`, code, message }));
      save().flush(
        { type: 'about:blank', status: 422, title: message, code, errors },
        {
          status: 422,
          statusText: 'Invalid',
          headers: { 'Content-Type': 'application/problem+json' },
        },
      );
      await vi.waitFor(() => expect(root.querySelector('nz-alert + form')).toBeTruthy());
      expect(
        Array.from(root.querySelectorAll('nz-alert'), (alert) => alert.textContent?.trim()),
      ).toEqual([message]);
      expect(form.getRawValue()).toStrictEqual(before);
    },
  );

  it('updates an ended property without sending a status change', async () => {
    const { form, root, save } = await open({ ...property, status: 'ended' });
    expect(form.enabled).toBe(true);
    expect(form.controls.name.enabled).toBe(true);
    expect(root.querySelector('button[type=submit]')?.textContent).toContain('儲存');
    form.controls.name.setValue('晴天大廈');
    expect(save().request.body).toStrictEqual({
      ...details,
      name: '晴天大廈',
      landlordId,
      contactId,
      facilityIds: [],
    });
  });

  it('leaves an implicit contact blank', async () => {
    const { field, form, save } = await open({ ...property, contact: undefined });
    expect(form.controls.contactId.value).toBeNull();
    expect(field('contactId').textContent).toContain('沒有另外指定時，聯絡人就是房東');
    expect(field('contactId').textContent).not.toContain('春和置業');
    expect(save().request.body).toStrictEqual({ ...details, landlordId, facilityIds: [] });
  });

  it('hides the add party hint on read-only properties even with party creation permission', async () => {
    vi.spyOn(TestBed.inject(CurrentUser), 'can').mockImplementation(
      (action) => action === 'leasing.party.create',
    );
    const { root } = await open({ ...property, allowedActions: [] });
    expect(root.textContent).not.toContain('找不到人？');
    expect(root.querySelector('a[href="/parties/new"]')).toBeNull();
  });

  it('keeps both names visible without the record update action', async () => {
    const { form, root, field } = await open({ ...property, allowedActions: [] });
    expect(Object.values(form.controls).every((control) => control.disabled)).toBe(true);
    expect(root.querySelector('button[type=submit]')).toBeNull();
    expect(root.textContent).toContain('返回清單');
    expect(field('landlordId').textContent).toContain('春和置業');
    expect(field('contactId').textContent).toContain('林怡君');
  });

  it('shows PUT errors under their fields and retains the edits', async () => {
    const { field, form, save } = await open();
    form.patchValue({ name: '晴天大廈', note: ' 新備註 ' });
    const body = form.getRawValue();
    const code = 'leasing.property_party_phone_required';
    save().flush(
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
    expect(form.getRawValue()).toStrictEqual(body);
    expect(form.enabled).toBe(true);
  });
});
