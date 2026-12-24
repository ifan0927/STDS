import { TestBed } from '@angular/core/testing';
import { provideRouter, Router } from '@angular/router';
import { RouterTestingHarness } from '@angular/router/testing';
import { NEVER, throwError } from 'rxjs';
import { CurrentUser } from '../../../core/current-user';
import { PartyWalkthrough } from '../party-walkthrough';
import { PartyFormPage } from './party-form-page';

describe('PartyFormPage', () => {
  async function open(path: string) {
    TestBed.configureTestingModule({
      providers: [
        provideRouter([
          { path: 'parties/new', component: PartyFormPage },
          { path: 'parties/:id/edit', component: PartyFormPage },
        ]),
        {
          provide: CurrentUser,
          useValue: { can: (action: string) => action === 'leasing.party.list' },
        },
      ],
    });
    const harness = await RouterTestingHarness.create('/parties/' + path);
    await harness.fixture.whenStable();
    const root = harness.routeNativeElement!;
    const save = vi.spyOn(TestBed.inject(PartyWalkthrough), 'save');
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
    const { phones, fill, name, save, click, navigate } = await open('new');
    expect(phones().map((p) => p.value)).toEqual(['']);
    fill(name, '林小華');
    fill(phones()[0], blank);
    await click('儲存');
    expect(save).toHaveBeenCalledWith(
      { category: 'person', name: '林小華', phones: [] },
      expect.any(String),
      expect.any(String),
    );
    expect(navigate).toHaveBeenCalledWith(['/parties'], { queryParamsHandling: 'preserve' });
  });

  it('starts with one blank row for an existing party without phones', async () => {
    const { phones } = await open('empty/edit');
    expect(phones().map((p) => p.value)).toEqual(['']);
  });

  it('loads in order and removes a cleared number on update', async () => {
    const { phones, fill, click, save } = await open('sample/edit');
    expect(phones().map((p) => p.value)).toEqual(['0912-345-678', '02-2345-6789']);
    fill(phones()[0], ' ');
    await click('儲存');
    expect(save).toHaveBeenCalledWith(
      expect.objectContaining({ phones: ['02-2345-6789'] }),
      'sample',
    );
  });

  it('maps phones[1] past a blank middle row, then saves the correction', async () => {
    const { phones, fill, click, save, navigate } = await open('sample/edit');
    await click('新增電話');
    fill(phones()[1], '  ');
    fill(phones()[2], '000');
    await click('儲存');
    expect(save.mock.calls[0][0].phones).toEqual(['0912-345-678', '000']);
    expect(navigate).not.toHaveBeenCalled();
    expect(
      phones().map((p) => p.closest('nz-form-control')?.textContent.includes('請確認電話號碼。')),
    ).toEqual([false, false, true]);
    fill(phones()[2], '0933-222-111');
    await click('儲存');
    expect(save.mock.calls[1][0].phones).toEqual(['0912-345-678', '0933-222-111']);
    expect(navigate).toHaveBeenCalledOnce();
  });

  function expectLocked(root: HTMLElement) {
    const controls = root.querySelectorAll('app-repeatable-rows input, app-repeatable-rows button');
    expect(controls).toHaveLength(5);
    for (const control of controls) expect(control.matches(':disabled')).toBe(true);
  }

  it('locks all loaded rows without update and hides unauthorized actions', async () => {
    const { root, button } = await open('readonly/edit');
    expectLocked(root);
    expect(button('儲存')).toBeUndefined();
    expect(button('刪除')).toBeUndefined();
  });

  it('locks all loaded rows during save', async () => {
    const { root, save, click, button } = await open('sample/edit');
    save.mockReturnValue(NEVER);
    await click('儲存');
    expect(save).toHaveBeenCalledOnce();
    expectLocked(root);
    expect(button('刪除')?.disabled).toBe(true);
  });

  it('locks previously loaded rows if the submission reports an unknown outcome', async () => {
    const { root, page, save, click, navigate } = await open('sample/edit');
    // Only creates normally report this state. Exercise the lock on preloaded controls too.
    vi.spyOn(page['creation'], 'outcomeUnknown').mockReturnValue(true);
    save.mockReturnValue(throwError(() => new Error('offline')));
    await click('儲存');
    expect(page['submission'].outcomeUnknown()).toBe(true);
    expectLocked(root);
    expect(navigate).not.toHaveBeenCalled();
  });

  it('keeps every submitted row locked until retry with the same key and body', async () => {
    const { root, save, click, name, fill, phones, navigate } = await open('new');
    fill(name, '結果未知');
    await click('新增電話');
    fill(phones()[0], '0912-345-678');
    fill(phones()[1], '02-2345-6789');
    await click('儲存');
    expectLocked(root);
    expect(navigate).not.toHaveBeenCalled();
    await click('重新送出');
    expect(save.mock.calls[1]).toEqual(save.mock.calls[0]);
    expect(navigate).toHaveBeenCalledOnce();
  });
});
