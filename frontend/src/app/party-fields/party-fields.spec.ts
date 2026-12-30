import { Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { FormGroup, ReactiveFormsModule } from '@angular/forms';
import { provideNzDateFnsAdapter } from 'ng-zorro-antd/core/time';
import { zhTW } from 'date-fns/locale/zh-TW';
import { showProblemOnForm } from '../core/problem';
import { PartyFields } from './party-fields';
import { PartyFieldsModel } from './party-fields-model';

@Component({
  imports: [ReactiveFormsModule, PartyFields],
  template: `
    <form [formGroup]="form" (ngSubmit)="fields.save(send)">
      <app-party-fields #fields prefix="tenant-" [model]="party" [requireContact]="mandatory()" />
      <button type="submit">送出</button>
    </form>
  `,
})
class Host {
  readonly party = new PartyFieldsModel();
  readonly form = new FormGroup({ tenant: this.party.form });
  readonly mandatory = signal(false);
  readonly send = vi.fn();
}

describe('PartyFields in another form', () => {
  async function mount() {
    TestBed.configureTestingModule({ providers: [provideNzDateFnsAdapter({ locale: zhTW })] });
    const fixture = TestBed.createComponent(Host);
    await fixture.whenStable();
    const root = fixture.nativeElement as HTMLElement;
    const submit = async () => {
      root.querySelector<HTMLButtonElement>('button[type=submit]')!.click();
      await fixture.whenStable();
    };
    const host = fixture.componentInstance;
    return { fixture, root, host, submit, controls: host.party.form.controls };
  }

  it('LEASE-004 focuses the prefixed name and checks the phone format', async () => {
    const { root, host, controls, submit } = await mount();
    controls.phones.at(0).setValue('---');
    await submit();
    expect(document.activeElement).toBe(root.querySelector('#tenant-name'));
    expect(root.textContent).toContain('請填寫名稱');
    expect(root.textContent).toContain('電話格式不正確');
    expect(host.send).not.toHaveBeenCalled();
  });

  it('LEASE-005 maps a nested submitted index past a blank phone row', async () => {
    const { root, host, controls, submit, fixture } = await mount();
    controls.name.setValue('林小華');
    const phones = host.party.phones;
    phones.push([phones.createRow(), phones.createRow()]);
    phones.setValue(['02-1234', ' ', '0912']);
    await submit();
    expect(host.send).toHaveBeenCalledWith(
      expect.objectContaining({ phones: ['02-1234', '0912'] }),
    );
    showProblemOnForm(host.form, {
      message: '資料有誤',
      fieldErrors: [{ field: 'tenant.phones[1]', message: '請確認電話' }],
    });
    await fixture.whenStable();
    expect(
      root.querySelector('#tenant-phones-2')?.closest('nz-form-control')?.textContent,
    ).toContain('請確認電話');
    expect(phones.at(1).errors).toBeNull();
  });

  it('requireContact requires a type, number and nonblank phone only when requested', async () => {
    const { root, host, controls, submit, fixture } = await mount();
    controls.name.setValue('林小華');
    await submit();
    expect(host.send).toHaveBeenCalledOnce();
    host.send.mockClear();
    host.mandatory.set(true);
    await fixture.whenStable();
    controls.phones.at(0).setValue(' ');
    await submit();
    expect(root.textContent).toContain('請選擇證號類別');
    expect(root.textContent).toContain('請填寫電話');
    expect(root.querySelectorAll('.ant-form-item-required')).toHaveLength(4);
    controls.identityType.setValue('passport');
    await fixture.whenStable();
    controls.phones.at(0).setValue('0912');
    await submit();
    expect(root.textContent).toContain('請填寫證號');
    expect(host.send).not.toHaveBeenCalled();
    controls.identityNumber.setValue('TEST0042');
    controls.phones.clear();
    await submit();
    expect(root.textContent).toContain('請填寫電話');
    expect(host.send).not.toHaveBeenCalled();
    host.party.phones.push(host.party.phones.createRow());
    controls.phones.at(0).setValue('0912');
    await submit();
    expect(host.send).toHaveBeenCalledOnce();
  });

  it('never writes the typed identity number to localStorage or sessionStorage', async () => {
    const writes = vi.spyOn(Storage.prototype, 'setItem');
    const { root, host, controls, fixture, submit } = await mount();
    controls.name.setValue('林小華');
    controls.identityType.setValue('passport');
    await fixture.whenStable();
    const input = root.querySelector<HTMLInputElement>('#tenant-identityNumber')!;
    input.value = 'TEST0042';
    input.dispatchEvent(new Event('input'));
    await submit();
    expect(host.send).toHaveBeenCalledWith(expect.objectContaining({ identityNumber: 'TEST0042' }));
    fixture.destroy();
    expect(JSON.stringify(writes.mock.calls)).not.toContain('TEST0042');
    writes.mockRestore();
  });

  it('LEASE-034 focuses the missing type inside the host even with a duplicate ID', async () => {
    const { root, controls, host, fixture, submit } = await mount();
    controls.name.setValue('林小華');
    host.mandatory.set(true);
    await fixture.whenStable();
    const decoy = document.createElement('input');
    decoy.id = 'tenant-identityType';
    root.before(decoy);
    try {
      await submit();
      expect(document.activeElement).toBe(root.querySelector('#tenant-identityType'));
      expect(root.textContent).toContain('請填寫電話');
      expect(host.send).not.toHaveBeenCalled();
    } finally {
      decoy.remove();
    }
  });

  it('LEASE-034 focuses whitespace-only identity before a malformed phone in one save', async () => {
    const { root, controls, host, fixture, submit } = await mount();
    host.mandatory.set(true);
    controls.name.setValue('林小華');
    controls.identityType.setValue('passport');
    controls.identityNumber.setValue(' 　');
    controls.phones.at(0).setValue('---');
    await fixture.whenStable();
    await submit();
    expect(root.textContent).toContain('請填寫證號');
    expect(root.textContent).toContain('電話格式不正確');
    expect(document.activeElement).toBe(root.querySelector('#tenant-identityNumber'));
    expect(host.send).not.toHaveBeenCalled();
  });

  it('LEASE-034 focuses a blank phone or the add button after removing every row', async () => {
    const { root, controls, host, fixture, submit } = await mount();
    host.mandatory.set(true);
    controls.name.setValue('林小華');
    controls.identityType.setValue('passport');
    controls.identityNumber.setValue('TEST0042');
    controls.phones.at(0).setValue('　');
    await fixture.whenStable();
    await submit();
    expect(document.activeElement).toBe(root.querySelector('#tenant-phones-0'));
    controls.phones.clear();
    await fixture.whenStable();
    await submit();
    expect(document.activeElement).toBe(root.querySelector('app-repeatable-rows button'));
    expect(document.activeElement?.textContent).toContain('新增電話');
    expect(root.textContent).toContain('請填寫電話');
    expect(host.send).not.toHaveBeenCalled();
  });

  it('renders programmatic category, identity and phone row changes', async () => {
    const { root, controls, host, fixture } = await mount();
    controls.category.setValue('company');
    controls.identityType.setValue('business_id');
    controls.phones.push(host.party.phones.createRow());
    controls.phones.at(1).setValue('02-1234');
    await fixture.whenStable();
    expect(root.querySelector('#tenant-birthDate')).toBeNull();
    expect(root.querySelector('#tenant-identityNumber')).not.toBeNull();
    expect(root.querySelector<HTMLInputElement>('#tenant-phones-1')?.value).toBe('02-1234');
  });
});
