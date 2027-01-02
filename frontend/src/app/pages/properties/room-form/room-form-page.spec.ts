import { HttpHeaders, provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { By } from '@angular/platform-browser';
import { provideRouter, Router, withComponentInputBinding } from '@angular/router';
import { RouterTestingHarness } from '@angular/router/testing';
import { NzMessageService } from 'ng-zorro-antd/message';
import { CurrentUser } from '../../../core/current-user';
import { RentInput } from '../../../templates/rent-input/rent-input';
import { RoomForm } from './room-form';
import { RoomFormPage } from './room-form-page';

const hill = '0193f0a0-0000-7000-8000-000000000001';
const park = '0193f0a0-0000-7000-8000-000000000002';
const ended = '0193f0a0-0000-7000-8000-000000000003';
const allowedActions = ['leasing.room.create'];
const valid = {
  propertyId: hill,
  number: '601',
  type: 'suite',
  hasMeter: true,
  rents: [{ cycle: 'annual', monthlyRent: 8000, billingHalfMonths: 23 }],
  facilityIds: [] as string[],
} as const;

const saved = { ...valid, id: '0193f0b0-0000-7000-8000-000000000004' };
const headers = new HttpHeaders({ 'Content-Type': 'application/problem+json' });
const collection = '/api/v1/rooms';

describe('RoomFormPage', () => {
  afterEach(() => TestBed.inject(HttpTestingController).verify());

  async function loadProperties(query = '', allowed = true) {
    TestBed.configureTestingModule({
      providers: [
        provideHttpClient(),
        provideHttpClientTesting(),
        provideRouter(
          [{ path: 'workbench/rooms/new', component: RoomFormPage }],
          withComponentInputBinding(),
        ),
        {
          provide: CurrentUser,
          useValue: { can: (action: string) => allowed && action === 'leasing.room.create' },
        },
      ],
    });
    const harness = await RouterTestingHarness.create('/workbench/rooms/new' + query);
    const root = harness.routeNativeElement!;
    const stable = () => harness.fixture.whenStable();
    const http = TestBed.inject(HttpTestingController);
    const load = (page: number) =>
      http.expectOne(
        (req) =>
          req.url === '/api/v1/properties' &&
          req.params.get('status') === 'managed' &&
          req.params.get('page') === String(page),
      );
    load(1).flush({
      items: [
        { id: hill, displayName: '山景大樓', status: 'managed', allowedActions },
        { id: ended, displayName: '舊大樓', status: 'ended', allowedActions: [] },
      ],
      page: 1,
      pageSize: 2,
      total: 4,
    });
    load(2).flush({
      items: [
        { id: park, displayName: '大安花園', status: 'managed', allowedActions },
        { id: 'restricted', displayName: '河岸', status: 'managed', allowedActions: [] },
      ],
      page: 2,
      pageSize: 2,
      total: 4,
    });
    const facilities = (page: number) =>
      http.expectOne(
        (req) =>
          req.url === '/api/v1/facilities' &&
          req.params.get('category') === 'room' &&
          req.params.get('status') === 'active' &&
          req.params.get('page') === String(page),
      );
    return { facilities, stable, root, harness, http };
  }

  const air = {
    id: '0193f0a0-0000-7000-8000-000000000011',
    name: '冷氣',
    category: 'room',
    status: 'active',
  };
  const desk = { ...air, id: '0193f0a0-0000-7000-8000-000000000012', name: '書桌' };

  async function open(query = '', allowed = true, empty = false) {
    const { facilities, stable, root, harness, http } = await loadProperties(query, allowed);
    if (empty) {
      facilities(1).flush({ items: [], page: 1, pageSize: 100, total: 0 });
    } else {
      facilities(1).flush({ items: [air], page: 1, pageSize: 1, total: 2 });
      facilities(2).flush({ items: [desk], page: 2, pageSize: 1, total: 2 });
    }
    await stable();
    const component = harness.routeDebugElement!.query(By.directive(RoomForm))
      .componentInstance as RoomForm;
    const form = component['form'];
    const create = () => http.expectOne({ method: 'POST', url: collection });
    const navigate = vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);
    const success = vi.spyOn(TestBed.inject(NzMessageService), 'success');
    const save = () => root.querySelector<HTMLButtonElement>('button[type=submit]')!.click();
    const fill = () => form.patchValue({ ...valid, rents: [...valid.rents] });
    const field = (id: string) => root.querySelector('#' + id)!.closest('nz-form-item')!;
    return { component, form, create, navigate, success, save, stable, fill, field, root };
  }

  async function reject(title: string, fields: [string, string][]) {
    const { fill, save, create, stable, root } = await open();
    fill();
    await stable();
    save();
    await stable();
    create().flush(
      {
        type: 'about:blank',
        title,
        status: 422,
        code: 'invalid',
        errors: fields.map(([field, message]) => ({ field, message, code: 'invalid' })),
      },
      { headers, status: 422, statusText: 'Invalid' },
    );
    await stable();
    return root;
  }

  it('focuses the first input in screen order and shows a matching title only there', async () => {
    const title = '房號重複';
    const root = await reject(title, [
      ['floor', '樓層有誤'],
      ['number', title],
    ]);
    expect(document.activeElement).toBe(root.querySelector('#number'));
    expect(root.querySelector('#number')!.closest('nz-form-control')?.textContent).toContain(title);
    expect(root.querySelector('nz-alert')).toBeNull();
  });

  it('focuses the first select and keeps a distinct title', async () => {
    const root = await reject('無法新增房間', [
      ['number', '房號重複'],
      ['propertyId', '物業有誤'],
    ]);
    expect(document.activeElement?.id).toBe('propertyId');
    expect(root.querySelector('nz-alert')?.textContent).toContain('無法新增房間');
    expect(root.querySelector('nz-select')!.closest('nz-form-control')?.textContent).toContain(
      '物業有誤',
    );
  });

  for (const field of ['rents', 'missing']) {
    it(`scrolls to the ${field === 'rents' ? 'rent group tip' : 'unmatched error above the form'}`, async () => {
      const scroll = vi.fn();
      const original = Element.prototype.scrollIntoView;
      Element.prototype.scrollIntoView = scroll;
      try {
        const root = await reject('租金有誤', [[field, '租金有誤']]);
        const target = root.querySelector(field === 'rents' ? 'form [role=alert]' : 'nz-alert');
        expect(target?.textContent).toContain('租金有誤');
        expect(scroll.mock.contexts).toEqual([target]);
        if (field === 'rents') {
          expect(root.querySelector('form :is(input, select, textarea):focus')).toBeNull();
        }
        expect(root.textContent.split('租金有誤')).toHaveLength(2);
      } finally {
        Element.prototype.scrollIntoView = original;
      }
    });
  }

  function noMeter(root: HTMLElement) {
    const label = Array.from(root.querySelectorAll('label')).find(
      (item) => item.textContent.trim() === '未設電表',
    );
    const checkbox = label?.querySelector<HTMLInputElement>('input[type=checkbox]');
    expect(checkbox).toBeTruthy();
    return checkbox!;
  }

  for (const type of ['suite', 'shared', 'apartment', 'house', 'parking'] as const) {
    it(`LEASE-051 defaults the meter for ${type} on create`, async () => {
      const { form, root, save, create, stable } = await open('?property=' + hill);
      form.patchValue({ number: valid.number, type, rents: [...valid.rents] });
      await stable();
      expect(noMeter(root).checked).toBe(type === 'parking');
      save();
      expect(create().request.body.hasMeter).toBe(type !== 'parking');
    });
  }

  it('LEASE-051 follows type changes until the user checks no meter', async () => {
    const { form, root, save, create, stable } = await open('?property=' + hill);
    form.patchValue({ number: valid.number, type: 'suite', rents: [...valid.rents] });
    await stable();
    const checkbox = noMeter(root);
    expect(checkbox.checked).toBe(false);
    form.controls.type.setValue('parking');
    await stable();
    expect(checkbox.checked).toBe(true);
    form.controls.type.setValue('suite');
    await stable();
    expect(checkbox.checked).toBe(false);
    checkbox.click();
    await stable();
    expect(checkbox.checked).toBe(true);
    form.controls.type.setValue('house');
    await stable();
    expect(checkbox.checked).toBe(true);
    save();
    expect(create().request.body).toMatchObject({ type: 'house', hasMeter: false });
  });

  it('LEASE-051 keeps a manually enabled meter when returning to parking', async () => {
    const { form, root, save, create, stable } = await open('?property=' + hill);
    form.patchValue({ number: valid.number, type: 'parking', rents: [...valid.rents] });
    await stable();
    const checkbox = noMeter(root);
    expect(checkbox.checked).toBe(true);
    checkbox.click();
    await stable();
    expect(checkbox.checked).toBe(false);
    form.controls.type.setValue('suite');
    await stable();
    form.controls.type.setValue('parking');
    await stable();
    expect(checkbox.checked).toBe(false);
    save();
    expect(create().request.body).toMatchObject({ type: 'parking', hasMeter: true });
  });

  it('LEASE-003 offers active room facilities unchecked and sends an empty list on create', async () => {
    const { form, root, save, create } = await open('?property=' + hill);
    expect(root.textContent).not.toContain('刪除');
    expect(form.get('facilityIds')?.value).toStrictEqual([]);
    const group = root.querySelector('nz-checkbox-group[formControlName="facilityIds"]')!;
    expect(group).not.toBeNull();
    expect(
      Array.from(group.querySelectorAll('label'), (label) => label.textContent.trim()),
    ).toStrictEqual(['冷氣', '書桌']);
    expect(group.querySelectorAll('input:checked')).toHaveLength(0);
    form.patchValue({ number: valid.number, type: valid.type, rents: [...valid.rents] });
    save();
    expect(create().request.body.facilityIds).toStrictEqual([]);
  });

  it('shows all required errors on the first empty save and focuses property', async () => {
    const { save, stable, field, root } = await open();
    save();
    await stable();
    expect(field('propertyId').textContent).toContain('請選擇物業');
    expect(field('number').textContent).toContain('請填寫房號');
    expect(field('type').textContent).toContain('請選擇房型');
    expect(root.querySelector('app-rent-input')?.textContent).toContain('至少填一種繳法');
    expect(document.activeElement?.id).toBe('propertyId');
    TestBed.inject(HttpTestingController).expectNone(collection);
  });

  it('starts with a null property and focuses it before number', async () => {
    const { form, save, stable, field } = await open();
    expect(form.controls.propertyId.value).toBeNull();
    save();
    await stable();
    expect(field('propertyId').textContent).toContain('請選擇物業');
    expect(document.activeElement?.id).toBe('propertyId');
    form.controls.propertyId.setValue(hill);
    save();
    await stable();
    expect(document.activeElement?.id).toBe('number');
    expect(field('number').textContent).toContain('請填寫房號');
  });

  it('starts with a null type and focuses it before rents', async () => {
    const { form, save, stable, field } = await open('?property=' + hill);
    expect(form.controls.type.value).toBeNull();
    form.controls.number.setValue('601');
    save();
    await stable();
    expect(field('type').textContent).toContain('請選擇房型');
    expect(document.activeElement?.id).toBe('type');
  });

  it('uses the room number limit on blur and blocks saving', async () => {
    const { fill, form, save, stable, field, root } = await open();
    fill();
    form.controls.number.setValue('1'.repeat(21));
    root.querySelector('#number')!.dispatchEvent(new Event('focusout', { bubbles: true }));
    await stable();
    expect(field('number').textContent).toContain('房號最多 20 字');
    save();
    TestBed.inject(HttpTestingController).expectNone(collection);
  });

  it('accepts twenty code points surrounded by spaces and sends the filled optional fields', async () => {
    const { fill, form, save, create } = await open();
    fill();
    const number = '　' + '𠮷'.repeat(20) + ' ';
    form.patchValue({ number, floor: '3', areaHundredths: 123, note: '備註' });
    save();
    expect(create().request.body).toStrictEqual({
      ...valid,
      number,
      floor: '3',
      areaHundredths: 123,
      note: '備註',
    });
  });

  it('loads all pages and only offers managed properties', async () => {
    const { component, form } = await open('?property=' + park.toUpperCase());
    expect(component.properties().map((option) => option.value)).toEqual([hill, park]);
    expect(form.controls.propertyId.value).toBe(park);
    expect(component['types'].map((option) => option.label)).toEqual([
      '套房',
      '雅房',
      '公寓',
      '透天',
      '車位',
    ]);
  });

  it.each([ended, 'unknown'])('ignores unavailable property %s', async (id) => {
    const { form } = await open('?property=' + id);
    expect(form.controls.propertyId.value).toBeNull();
  });

  it('calls checkForSave and stops on missing or fractional rents', async () => {
    const check = vi.spyOn(RentInput.prototype, 'checkForSave');
    const { fill, form, save, stable, root } = await open();
    fill();
    form.controls.rents.setValue([]);
    save();
    await stable();
    expect(check).toHaveReturnedWith(false);
    expect(document.activeElement).toBe(root.querySelector('app-rent-input input'));
    expect(root.textContent).toContain('至少填一種繳法');
    form.controls.rents.setValue([{ ...valid.rents[0], monthlyRent: 8001 }]);
    save();
    await stable();
    expect(root.textContent).toContain('每期應繳須為整數元');
    TestBed.inject(HttpTestingController).expectNone(collection);
    check.mockRestore();
  });

  it.each([
    ['all', '', null],
    ['same', '?property=' + hill, hill],
    ['different', '?property=' + park, hill],
  ])('selects the saved room in the correct scope: %s', async (_, query, property) => {
    const { fill, save, success, navigate, create } = await open(query!);
    fill();
    save();
    const post = create();
    expect(post.request.body).toStrictEqual(valid);
    expect(post.request.headers.get('Idempotency-Key')).toBeTruthy();
    post.flush(saved, { status: 201, statusText: 'Created' });
    expect(success).toHaveBeenCalledWith('已儲存');
    expect(navigate).toHaveBeenCalledWith(['/workbench'], {
      queryParams: { property, room: saved.id },
    });
  });

  it('keeps the original choices in the back link', async () => {
    const query = '?property=' + hill + '&room=previous';
    const { root, fill } = await open(query);
    fill();
    expect(root.querySelector('form a')?.getAttribute('href')).toBe('/workbench' + query);
  });

  it('hides save and locks all controls without permission', async () => {
    const { root, form } = await open('', false);
    expect(root.querySelector('button[type=submit]')).toBeNull();
    expect(form.disabled).toBe(true);
  });

  it('locks while saving and resends the same body and key after losing the reply', async () => {
    const { fill, save, stable, create, root, form, success } = await open();
    fill();
    save();
    save();
    const pending = create();
    await stable();
    expect(form.disabled).toBe(true);
    TestBed.inject(HttpTestingController).expectNone(collection);
    pending.error(new ProgressEvent('error'));
    await stable();
    expect(root.querySelectorAll('form input:enabled')).toHaveLength(0);
    root.querySelector<HTMLButtonElement>('.ant-alert button')!.click();
    const retry = create();
    expect(retry.request.body).toStrictEqual(pending.request.body);
    expect(retry.request.headers.get('Idempotency-Key')).toBe(
      pending.request.headers.get('Idempotency-Key'),
    );
    retry.flush(saved);
    expect(success).toHaveBeenCalledWith('已儲存');
  });

  it('unlocks after operationRefused on resend and uses a fresh key after correction', async () => {
    const { fill, save, stable, create, root, form, field } = await open();
    fill();
    form.controls.number.setValue('101');
    save();
    const first = create();
    first.error(new ProgressEvent('error'));
    await stable();
    root.querySelector<HTMLButtonElement>('.ant-alert button')!.click();
    const code = 'leasing.room_number_taken';
    create().flush(
      {
        type: 'about:blank',
        title: '無法新增房間',
        code,
        status: 409,
        operationRefused: true,
        errors: [{ field: 'number', code, message: '這個物業已有相同的房號' }],
      },
      { headers, status: 409, statusText: 'Conflict' },
    );
    await stable();
    expect(field('number').textContent).toContain('這個物業已有相同的房號');
    expect(form.enabled).toBe(true);
    form.controls.number.setValue('602');
    save();
    const corrected = create();
    expect(corrected.request.body.number).toBe('602');
    expect(corrected.request.headers.get('Idempotency-Key')).not.toBe(
      first.request.headers.get('Idempotency-Key'),
    );
  });

  it('shows the generated rent limit and blocks the request', async () => {
    const { fill, form, save, stable, root } = await open();
    fill();
    form.controls.rents.setValue([{ ...valid.rents[0], monthlyRent: 2147483648 }]);
    save();
    await stable();
    expect(root.textContent).toContain('不可大於 2147483647');
    TestBed.inject(HttpTestingController).expectNone(collection);
  });

  it('shows indexed rent errors above the form', async () => {
    const { fill, save, stable, create, root } = await open();
    fill();
    save();
    create().flush(
      {
        status: 422,
        type: 'about:blank',
        title: '無法新增房間',
        code: 'invalid',
        errors: [{ field: 'rents[0].monthlyRent', code: 'invalid', message: '租金有誤' }],
      },
      { headers, status: 422, statusText: 'Invalid' },
    );
    await stable();
    expect(root.querySelector('app-form-page')?.textContent).toContain('租金有誤');
    expect(root.querySelector('form')?.textContent).not.toContain('租金有誤');
  });
  it('loads only active room facilities in page order and sends checked ids', async () => {
    const { root, fill, save, create, stable } = await open();
    fill();
    await stable();
    const group = root.querySelector('nz-checkbox-group')!;
    expect(
      Array.from(group.querySelectorAll('label'), (label) => label.textContent.trim()),
    ).toEqual(['冷氣', '書桌']);
    group.querySelectorAll('input')[1].click();
    await stable();
    save();
    const body = create().request.body;
    expect(body.facilityIds).toStrictEqual([desk.id]);
    expect(body).not.toHaveProperty('areaHundredths');
  });

  it('allows saving without equipment options', async () => {
    const { root, fill, save, create } = await open('', true, true);
    expect(root.textContent).toContain('沒有可勾選的設備');
    expect(root.querySelector('nz-checkbox-group')).toBeNull();
    fill();
    save();
    expect(create().request.body).toStrictEqual(valid);
  });

  it('replaces the page when the second facilities page fails', async () => {
    const { facilities, root, stable } = await loadProperties();
    facilities(1).flush({ items: [air], page: 1, pageSize: 1, total: 2 });
    facilities(2).flush(
      { status: 500, type: 'about:blank', title: '無法載入設備', code: 'internal' },
      { headers, status: 500, statusText: 'Error' },
    );
    await stable();
    expect(root.querySelector('nz-alert')?.textContent).toContain('無法載入設備');
    expect(root.querySelector('form')).toBeNull();
  });

  it('checks the floor on blur and focuses floor before area before rent', async () => {
    const { root, form, fill, save, stable, field } = await open();
    fill();
    form.patchValue({ floor: '𠮷'.repeat(11), rents: [] });
    root.querySelector('#floor')!.dispatchEvent(new Event('focusout', { bubbles: true }));
    await stable();
    expect(field('floor').textContent).toContain('樓層最多 10 字');
    const area = root.querySelector<HTMLInputElement>('#areaHundredths')!;
    area.value = '0.001';
    area.dispatchEvent(new Event('input'));
    save();
    await stable();
    expect(document.activeElement?.id).toBe('floor');
    expect(field('areaHundredths').textContent).toContain('坪數須為大於 0 的數字，最多兩位小數');
    form.controls.floor.setValue('　' + '𠮷'.repeat(10) + ' ');
    save();
    await stable();
    expect(document.activeElement).toBe(area);
    area.value = '0.29';
    area.dispatchEvent(new Event('input'));
    save();
    await stable();
    expect(document.activeElement).toBe(root.querySelector('app-rent-input input'));
    TestBed.inject(HttpTestingController).expectNone(collection);
  });

  it.each(['blur', 'save'])('waits for %s before showing an area error', async (action) => {
    const { root, fill, save, stable, field } = await open();
    fill();
    const input = root.querySelector<HTMLInputElement>('#areaHundredths')!;
    const item = field('areaHundredths');
    const message = '坪數須為大於 0 的數字，最多兩位小數';
    input.focus();
    input.value = '0';
    input.dispatchEvent(new Event('input', { bubbles: true }));
    await stable();
    expect(item.textContent).not.toContain(message);
    expect(item.matches('.ant-form-item-has-error')).toBe(false);
    if (action === 'blur') input.blur();
    else save();
    await stable();
    expect(item.textContent).toContain(message);
    expect(item.matches('.ant-form-item-has-error')).toBe(true);
    input.value = '0.29';
    input.dispatchEvent(new Event('input', { bubbles: true }));
    await stable();
    expect(item.textContent).not.toContain(message);
    TestBed.inject(HttpTestingController).expectNone(collection);
  });

  it('reports the upper limit in ping and blocks oversized areas', async () => {
    const { root, fill, save, stable, field, create } = await open();
    fill();
    const input = root.querySelector<HTMLInputElement>('#areaHundredths')!;
    input.value = '30000000';
    input.dispatchEvent(new Event('input'));
    save();
    await stable();
    expect(field('areaHundredths').textContent).toContain('坪數不可大於 21,474,836.47');
    TestBed.inject(HttpTestingController).expectNone(collection);
    input.value = '21,474,836.47';
    input.dispatchEvent(new Event('input'));
    save();
    expect(create().request.body.areaHundredths).toBe(2147483647);
  });

  it('blocks invalid area alone and omits it after clearing', async () => {
    const { root, fill, save, stable, create } = await open();
    fill();
    const area = root.querySelector<HTMLInputElement>('#areaHundredths')!;
    area.value = '0';
    area.dispatchEvent(new Event('input'));
    save();
    await stable();
    expect(document.activeElement).toBe(area);
    TestBed.inject(HttpTestingController).expectNone(collection);
    area.value = '';
    area.dispatchEvent(new Event('input'));
    save();
    expect(create().request.body).not.toHaveProperty('areaHundredths');
  });

  it('keeps inputs after rejection and shows indexed facility errors above the form', async () => {
    const { root, fill, form, save, create, stable, field } = await open();
    fill();
    const note = root.querySelector<HTMLTextAreaElement>('textarea#note')!;
    expect(note.maxLength).toBe(2000);
    const values = {
      floor: '2',
      areaHundredths: 825,
      facilityIds: [air.id],
      note: '第一行\n第二行',
    };
    form.patchValue(values);
    save();
    const post = create();
    expect(post.request.body).toStrictEqual({ ...valid, ...values });
    post.flush(
      {
        status: 422,
        type: 'about:blank',
        title: '無法新增房間',
        code: 'invalid',
        errors: [
          { field: 'facilityIds[0]', code: 'invalid', message: '設備已停用' },
          { field: 'floor', code: 'invalid', message: '樓層有誤' },
          { field: 'areaHundredths', code: 'invalid', message: '坪數有誤' },
          { field: 'note', code: 'invalid', message: '備註有誤' },
        ],
      },
      { headers, status: 422, statusText: 'Invalid' },
    );
    await stable();
    expect(root.querySelector('app-form-page')?.textContent).toContain('設備已停用');
    expect(root.querySelector('form')?.textContent).not.toContain('設備已停用');
    expect(field('floor').textContent).toContain('樓層有誤');
    expect(field('areaHundredths').textContent).toContain('坪數有誤');
    expect(field('note').textContent).toContain('備註有誤');
    expect(form.getRawValue()).toStrictEqual({ ...valid, ...values });
    expect(note.value).toBe(values.note);
  });

  it('locks all optional fields while pending and after losing the response', async () => {
    const { root, fill, save, create, stable } = await open();
    fill();
    const fields = root.querySelectorAll<HTMLInputElement>(
      '#floor, #areaHundredths, nz-checkbox-group input, #note',
    );
    expect(fields).toHaveLength(5);
    expect([...fields].every((field) => !field.disabled)).toBe(true);
    save();
    const post = create();
    await stable();
    expect([...fields].every((field) => field.disabled)).toBe(true);
    post.error(new ProgressEvent('error'));
    await stable();
    expect([...fields].every((field) => field.disabled)).toBe(true);
  });

  it('returns from due to the newly created room without a view filter', async () => {
    const { fill, save, create, navigate } = await open('?view=due');
    fill();
    save();
    create().flush(saved, { status: 201, statusText: 'Created' });
    expect(navigate).toHaveBeenCalledWith(['/workbench'], {
      queryParams: { property: null, room: saved.id, view: undefined, lease: undefined },
    });
  });

  it('returns from creation with the view and without the previous lease', async () => {
    const { fill, save, create, navigate } = await open(
      '?property=' + hill + '&view=expiring&lease=' + park + '&room=' + hill,
    );
    fill();
    save();
    create().flush(saved, { status: 201, statusText: 'Created' });
    expect(navigate).toHaveBeenCalledWith(['/workbench'], {
      queryParams: { property: hill, view: 'expiring', room: saved.id, lease: undefined },
    });
  });
});
