import { HttpErrorResponse, HttpHeaders, provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { By } from '@angular/platform-browser';
import { provideRouter, Router, withComponentInputBinding } from '@angular/router';
import { RouterTestingHarness } from '@angular/router/testing';
import { NzMessageService } from 'ng-zorro-antd/message';
import { Subject, throwError } from 'rxjs';
import type { Room } from '../../../api/generated/client/model';
import { CurrentUser } from '../../../core/current-user';
import { RentInput } from '../../../templates/rent-input/rent-input';
import { WalkthroughRooms } from '../walkthrough-rooms';
import { RoomForm } from './room-form';
import { RoomFormPage } from './room-form-page';

const hill = '0193f0a0-0000-7000-8000-000000000001';
const park = '0193f0a0-0000-7000-8000-000000000002';
const ended = '0193f0a0-0000-7000-8000-000000000003';
const valid = {
  propertyId: hill,
  number: '601',
  type: 'suite',
  rents: [{ cycle: 'annual', monthlyRent: 8000, billingHalfMonths: 23 }],
} as const;

describe('RoomFormPage', () => {
  afterEach(() => TestBed.inject(HttpTestingController).verify());

  async function open(query = '', allowed = true) {
    TestBed.configureTestingModule({
      providers: [
        provideHttpClient(),
        provideHttpClientTesting(),
        WalkthroughRooms,
        provideRouter(
          [{ path: 'workbench/rooms/new', component: RoomFormPage }],
          withComponentInputBinding(),
        ),
        {
          provide: CurrentUser,
          useValue: { can: (action: string) => allowed && action === 'leasing.room.list' },
        },
      ],
    });
    const harness = await RouterTestingHarness.create('/workbench/rooms/new' + query);
    const root = harness.routeNativeElement!;
    const stable = () => harness.fixture.whenStable();
    const http = TestBed.inject(HttpTestingController);
    const load = (page: number) =>
      http.expectOne(
        (req) => req.url === '/api/v1/properties' && req.params.get('page') === String(page),
      );
    load(1).flush({
      items: [
        { id: hill, displayName: '山景大樓', status: 'managed' },
        { id: ended, displayName: '舊大樓', status: 'ended' },
      ],
      page: 1,
      pageSize: 2,
      total: 3,
    });
    load(2).flush({
      items: [{ id: park, displayName: '大安花園', status: 'managed' }],
      page: 2,
      pageSize: 2,
      total: 3,
    });
    await stable();
    const component = harness.routeDebugElement!.query(By.directive(RoomForm))
      .componentInstance as RoomForm;
    const form = component['form'];
    const create = vi.spyOn(TestBed.inject(WalkthroughRooms), 'create');
    const navigate = vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);
    const success = vi.spyOn(TestBed.inject(NzMessageService), 'success');
    const save = () => root.querySelector<HTMLButtonElement>('button[type=submit]')!.click();
    const fill = () => form.patchValue({ ...valid, rents: [...valid.rents] });
    const field = (id: string) => root.querySelector('#' + id)!.closest('nz-form-item')!;
    return { component, form, create, navigate, success, save, stable, fill, field, root };
  }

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
    const { fill, form, save, stable, field, create, root } = await open();
    fill();
    form.controls.number.setValue('1'.repeat(21));
    root.querySelector('#number')!.dispatchEvent(new Event('focusout', { bubbles: true }));
    await stable();
    expect(field('number').textContent).toContain('房號最多 20 字');
    save();
    expect(create).not.toHaveBeenCalled();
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
    const { fill, form, save, stable, create, root } = await open();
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
    expect(root.textContent).toContain('每期應繳要是整數元');
    expect(create).not.toHaveBeenCalled();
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
    expect(create).toHaveBeenCalledWith(valid, expect.any(String), '山景大樓');
    expect(success).toHaveBeenCalledWith('已儲存');
    expect(navigate).toHaveBeenCalledWith(['/workbench'], {
      queryParams: { property, room: expect.any(String) },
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
    const pending = new Subject<Room>();
    create.mockReturnValueOnce(pending);
    fill();
    save();
    save();
    await stable();
    expect(form.disabled).toBe(true);
    expect(create).toHaveBeenCalledTimes(1);
    pending.error(new HttpErrorResponse({ status: 0 }));
    await stable();
    expect(root.querySelectorAll('form input:enabled')).toHaveLength(0);
    root.querySelector<HTMLButtonElement>('.ant-alert button')!.click();
    expect(create.mock.calls[1]).toEqual(create.mock.calls[0]);
    expect(success).toHaveBeenCalledWith('已儲存');
  });

  it('unlocks after operationRefused on resend and uses a fresh key after correction', async () => {
    const { fill, save, stable, create, root, form, field } = await open();
    create.mockReturnValueOnce(throwError(() => new HttpErrorResponse({ status: 0 })));
    fill();
    form.controls.number.setValue('101');
    save();
    await stable();
    root.querySelector<HTMLButtonElement>('.ant-alert button')!.click();
    await stable();
    expect(field('number').textContent).toContain('這個物業已有相同房號');
    expect(form.enabled).toBe(true);
    form.controls.number.setValue('602');
    save();
    expect(create.mock.calls[2][1]).not.toBe(create.mock.calls[0][1]);
  });

  it('shows indexed rent errors above the form', async () => {
    const { fill, save, stable, create, root } = await open();
    create.mockReturnValueOnce(
      throwError(
        () =>
          new HttpErrorResponse({
            status: 422,
            headers: new HttpHeaders({ 'Content-Type': 'application/problem+json' }),
            error: {
              status: 422,
              type: 'about:blank',
              title: '無法新增房間',
              code: 'invalid',
              errors: [{ field: 'rents[0].monthlyRent', code: 'invalid', message: '租金有誤' }],
            },
          }),
      ),
    );
    fill();
    save();
    await stable();
    expect(root.querySelector('app-form-page')?.textContent).toContain('租金有誤');
    expect(root.querySelector('form')?.textContent).not.toContain('租金有誤');
  });
});
