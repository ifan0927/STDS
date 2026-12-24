import { TestBed } from '@angular/core/testing';
import { provideRouter, Router } from '@angular/router';
import { RouterTestingHarness } from '@angular/router/testing';
import { NzMessageService } from 'ng-zorro-antd/message';
import { CurrentUser } from '../../../core/current-user';
import { PropertyFormPage } from './property-form-page';
import { PropertyWalkthrough } from './property-walkthrough';

const landlordId = '0193f0a0-0000-7000-8000-000000000000';
const otherId = '0193f0a0-0000-7000-8000-000000000001';
const noPhone = '0193f0a0-0000-7000-8000-000000000002';
const required = { name: '安和大樓', address: '安和路一段 12 號', landlordId };

describe('PropertyFormPage', () => {
  async function open(actions = ['leasing.party.list']) {
    TestBed.configureTestingModule({
      providers: [
        provideRouter([{ path: 'properties/new', component: PropertyFormPage }]),
        { provide: CurrentUser, useValue: { can: (action: string) => actions.includes(action) } },
      ],
    });
    const harness = await RouterTestingHarness.create('/properties/new?status=ended&page=2');
    const root = harness.routeNativeElement!;
    const page = harness.routeDebugElement!.componentInstance as PropertyFormPage;
    const form = page['form'];
    const api = harness.routeDebugElement!.injector.get(PropertyWalkthrough);
    const create = vi.spyOn(api, 'create');
    const navigate = vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);
    const success = vi.spyOn(TestBed.inject(NzMessageService), 'success');
    const save = () => root.querySelector<HTMLButtonElement>('button[type=submit]')!.click();
    const stable = () => harness.fixture.whenStable();
    const field = (id: string) => root.querySelector('#' + id)!.closest('nz-form-item')!;
    return { root, form, save, stable, create, navigate, success, field };
  }

  it('starts with null IDs and focuses each missing field in screen order', async () => {
    const { root, form, save, stable, create, field } = await open();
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
    expect(create).not.toHaveBeenCalled();
  });

  it('omits an unselected contact and preserves both multiline notes verbatim', async () => {
    const { root, form, save, create, navigate, success } = await open();
    const notes = { note: ' 前段\n後段 ', facilityNote: '電梯\n車位' };
    expect(Array.from(root.querySelectorAll('textarea'), (el) => el.maxLength)).toEqual([
      2000, 2000,
    ]);
    form.patchValue({ ...required, ...notes });
    save();
    expect(create.mock.calls[0][0]).toStrictEqual({ ...required, shortName: '', ...notes });
    expect(create.mock.calls[0][1]).toBeTruthy();
    expect(Object.values(form.controls).every((control) => control.disabled)).toBe(true);
    save();
    expect(create).toHaveBeenCalledTimes(1);
    await vi.waitFor(() => expect(success).toHaveBeenCalledWith('已儲存'));
    expect(navigate).toHaveBeenCalledWith(['/properties'], { queryParamsHandling: 'preserve' });
  });

  it('allows the landlord as contact and follows a change of landlord', async () => {
    const { form, save, create, navigate } = await open();
    form.patchValue({ ...required, contactId: landlordId });
    form.controls.landlordId.setValue(otherId);
    expect(form.controls.contactId.value).toBeNull();
    form.controls.contactId.setValue(otherId);
    save();
    expect(create.mock.calls[0][0]).toMatchObject({ landlordId: otherId, contactId: otherId });
    await vi.waitFor(() => expect(navigate).toHaveBeenCalled());
  });

  it('shows all field errors and uses a fresh key after correction', async () => {
    const { form, field, save, create, navigate } = await open();
    form.patchValue({ ...required, name: '幸福大樓', contactId: noPhone });
    save();
    await vi.waitFor(() => expect(field('name').textContent).toContain('物業名稱重複'));
    expect(field('contactId').textContent).toContain('聯絡人沒有電話');
    form.patchValue({ name: required.name, contactId: otherId });
    save();
    expect(create.mock.calls[1][1]).not.toEqual(create.mock.calls[0][1]);
    expect(create.mock.calls[1][0].contactId).toBe(otherId);
    await vi.waitFor(() => expect(navigate).toHaveBeenCalled());
  });

  it('keeps every field locked until the identical keyed retry succeeds', async () => {
    const { root, form, save, create, navigate } = await open();
    form.patchValue({ ...required, name: '結果未知', contactId: otherId });
    save();
    await vi.waitFor(() => expect(root.textContent).toContain('無法確認是否已新增'));
    expect(Object.values(form.controls).every((control) => control.disabled)).toBe(true);
    expect(root.querySelector('button[type=submit]')).toBeNull();
    root.querySelector<HTMLButtonElement>('nz-alert button')!.click();
    expect(create.mock.calls[1]).toEqual(create.mock.calls[0]);
    await vi.waitFor(() => expect(navigate).toHaveBeenCalled());
  });

  it('keeps the list query and hides party creation without its grant', async () => {
    const { root } = await open();
    expect(root.querySelector('a[href="/parties/new"]')).toBeNull();
    expect(root.querySelector('a[href="/properties?status=ended&page=2"]')).toBeTruthy();
  });

  it('opens party creation separately with its own grant', async () => {
    const { root } = await open(['leasing.party.list', 'leasing.party.create']);
    expect(root.querySelector('a[href="/parties/new"][target="_blank"]')).toBeTruthy();
  });
});
