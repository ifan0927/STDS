import { TestBed } from '@angular/core/testing';
import { describe, expect, it } from 'vitest';

import { common } from '../../../core/shared-text';
import { RentComparisonPanel, type RentComparison } from './rent-comparison-panel';

const period = { startDate: '2026-03-12', endDate: '2026-03-31', before: null, after: 3677 };
const result: RentComparison = { periods: [period], totalAmount: 3677, paidPeriods: 0 };

function render(inputs: { result?: RentComparison; loading?: boolean; failure?: string } = {}) {
  const fixture = TestBed.createComponent(RentComparisonPanel);
  for (const [key, value] of Object.entries(inputs)) fixture.componentRef.setInput(key, value);
  fixture.detectChanges();
  return fixture.nativeElement as HTMLElement;
}

describe('RentComparisonPanel', () => {
  for (const note of [
    '補足本期，依原租金',
    '併為完整一期',
    '原手動調整為 $2,000，不保留',
    '手動調整過，予以保留',
  ]) {
    it(`shows the supplied note: ${note}`, () => {
      const panel = render({ result: { ...result, periods: [{ ...period, note }] } });
      expect(panel.querySelector('tbody td:first-child br + span')?.textContent).toBe(note);
    });
  }

  it('shows a dash for a new period and omits the optional note', () => {
    const panel = render({ result });
    expect(panel.textContent).toContain('變更前後對照');
    expect(Array.from(panel.querySelectorAll('th'), (cell) => cell.textContent.trim())).toEqual([
      '期別',
      '變更前',
      '變更後',
    ]);
    expect(Array.from(panel.querySelectorAll('td'), (cell) => cell.textContent.trim())).toEqual([
      '2026-03-12至 2026-03-31',
      '—',
      '$3,677',
    ]);
  });

  it('labels zero amounts as waived', () => {
    const panel = render({
      result: { ...result, periods: [{ ...period, before: 0, after: 0 }], totalAmount: 0 },
    });
    expect(panel.textContent?.match(/免收/g)).toHaveLength(3);
  });

  it('uses the supplied total and later paid count', () => {
    const panel = render({ result: { ...result, totalAmount: 69600, paidPeriods: 2 } });
    expect(panel.textContent).toContain('變更後合計$69,600');
    expect(panel.textContent).toContain('其後有 2 期已收款，維持不變');
  });

  it('can describe paid periods without a count', () => {
    expect(render({ result: { ...result, paidPeriods: 'unchanged' } }).textContent).toContain(
      '已收款的期別維持不變',
    );
  });

  it('omits the paid line for zero paid periods', () => {
    expect(render({ result }).textContent).not.toContain('已收款');
  });

  it('only prompts before a result is available', () => {
    expect(render().textContent).toContain('填妥後顯示');
    expect(render({ result }).textContent).not.toContain('填妥後顯示');
  });

  it('shows loading instead of the prompt', () => {
    const panel = render({ loading: true });
    expect(panel.querySelector('[role=status]')?.textContent).toBe(common.loading);
    expect(panel.textContent).not.toContain('填妥後顯示');
  });

  it('retains the previous result while loading', () => {
    const panel = render({ loading: true, result });
    expect(panel.textContent).toContain(common.loading);
    expect(panel.textContent).toContain('$3,677');
  });

  it('shows the error alert instead of the prompt', () => {
    const panel = render({ failure: '無法試算' });
    expect(panel.querySelector('.ant-alert-error')?.textContent).toContain('無法試算');
    expect(panel.textContent).not.toContain('填妥後顯示');
  });
});
