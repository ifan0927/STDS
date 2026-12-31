import { TestBed } from '@angular/core/testing';
import { CollectionAmount } from './collection';
import { CollectionAmountField } from './collection-amount';

describe('CollectionAmountField', () => {
  function setup() {
    const row = new CollectionAmount({
      id: 'rent',
      item: '租金',
      period: '2026-01',
      due: '2026-01-01',
      amount: 5800,
      original: 5800,
      paid: 0,
      settled: false,
    });
    row.edit(row.value, true);
    const fixture = TestBed.createComponent(CollectionAmountField);
    const ref = fixture.componentRef;
    ref.setInput('row', row);
    ref.setInput('fieldId', 'amount-0');
    ref.setInput('checked', true);
    ref.setInput('attempted', false);
    fixture.detectChanges();
    const root: HTMLElement = fixture.nativeElement;
    const input = root.querySelector<HTMLInputElement>('#amount-0')!;
    function enter(value: string) {
      input.value = value;
      input.dispatchEvent(new Event('input'));
      fixture.detectChanges();
    }
    return { row, fixture, root, input, enter };
  }

  it('hides errors until blur and clears them on correction', async () => {
    const { fixture, root, input, enter } = setup();
    expect(input.value).toBe('5800');
    enter('');
    await fixture.whenStable();
    expect(root.textContent).not.toContain('請填寫金額');
    input.dispatchEvent(new Event('blur'));
    await fixture.whenStable();
    expect(root.textContent).toContain('請填寫金額');
    enter('5800');
    await fixture.whenStable();
    expect(root.textContent).not.toContain('請填寫金額');
  });

  it('reveals errors on attempted submission even before blur', async () => {
    const { fixture, root, enter } = setup();
    enter('0');
    fixture.componentRef.setInput('attempted', true);
    await fixture.whenStable();
    expect(root.textContent).toContain('金額須為大於 0 的整數');
  });

  it.each(['full payment', 'clearing', 'unchecking'])(
    'hides the shortfall and resets settlement after %s',
    (action) => {
      const { row, fixture, root, enter } = setup();
      expect(root.textContent).not.toContain('以此金額結清');
      enter('5000');
      expect(root.textContent).toContain('以此金額結清');
      expect(root.textContent).toContain('尚差 $800');
      root.querySelector<HTMLInputElement>('input[type=checkbox]')!.click();
      expect(row.settle).toBe(true);

      if (action === 'unchecking') {
        row.edit(row.value, false);
        fixture.componentRef.setInput('checked', false);
        fixture.detectChanges();
      } else {
        enter(action === 'clearing' ? '' : '5800');
      }
      expect(row.settle).toBe(false);
      expect(row.shortfall).toBe(0);
      expect(root.querySelector('input[type=checkbox]')).toBeNull();
      expect(root.textContent).not.toContain('以此金額結清');
      expect(root.textContent).not.toContain('尚差');
    },
  );
});
