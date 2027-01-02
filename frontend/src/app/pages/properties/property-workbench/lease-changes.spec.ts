import { TestBed } from '@angular/core/testing';
import { leaseDetails, tabReplies } from '../../../../../e2e/ui-shots/fixtures';
import type { LeaseChange, LeaseDetails } from '../../../api/generated/client/model';
import { LeaseData } from './lease-data';

describe('lease rent and changes', () => {
  const row = tabReplies['GET /api/v1/workbench-rows'](new URLSearchParams('page=1')).json.items[0];
  const lease = leaseDetails(row.lease!, row.room);
  const renewal: LeaseChange = {
    kind: 'renewal',
    changedAt: '2026-12-22T16:00:00Z',
    previousEndDate: '2026-12-31',
    newEndDate: '2027-12-31',
    previousMonthlyRent: 5800,
    newMonthlyRent: 6000,
    changedByName: '林雅琪',
  };

  async function render(overrides: Partial<LeaseDetails>) {
    const fixture = TestBed.createComponent(LeaseData);
    const root: HTMLElement = fixture.nativeElement;
    fixture.componentRef.setInput('state', 'ready');
    fixture.componentRef.setInput('blocked', false);
    fixture.componentRef.setInput('refresh', async () => true);
    async function show(data: Partial<LeaseDetails>) {
      fixture.componentRef.setInput('lease', { ...lease, ...data });
      await fixture.whenStable();
    }
    await show(overrides);
    return {
      show,
      text: () => root.textContent,
      expand: () =>
        [...root.querySelectorAll('button')].find((b) => b.textContent.trim() === '顯示全部'),
      stable: () => fixture.whenStable(),
    };
  }

  it('shows only the current amount and hides empty history', async () => {
    const view = await render({ changes: [] });
    expect(view.text()).toContain('$5,800');
    expect(view.text()).not.toContain('$5,800（');
    expect(view.text()).not.toContain('異動紀錄');
  });

  it('formats the next rent and both kinds of change on the Taipei date', async () => {
    const view = await render({
      nextRent: { startDate: '2027-07-01', monthlyRent: 6000 },
      changes: [
        renewal,
        { ...renewal, newMonthlyRent: 5800 },
        { ...renewal, kind: 'rent', effectiveStart: '2027-07-01' },
      ],
    });
    expect(view.text()).toContain('$5,800（2027-07-01 起 $6,000）');
    expect(view.text()).toContain(
      '2026-12-23 續約：到期日 2026-12-31 改為 2027-12-31，月租金 $5,800 改為 $6,000，林雅琪',
    );
    expect(view.text()).toContain('2026-12-23 續約：到期日 2026-12-31 改為 2027-12-31，林雅琪');
    expect(view.text()).toContain(
      '2026-12-23 調整租金：自 2027-07-01 起，$5,800 改為 $6,000，林雅琪',
    );
    expect(view.expand()).toBeUndefined();
  });

  it('shows three initially and resets expansion when the lease changes', async () => {
    const changes = ['甲', '乙', '丙', '丁'].map((name) => ({
      ...renewal,
      changedByName: name + '同事',
    }));
    const view = await render({ changes });
    expect(view.text()).toMatch(/甲同事.*乙同事.*丙同事/s);
    expect(view.text()).not.toContain('丁同事');
    view.expand()!.click();
    await view.stable();
    expect(view.text()).toContain('丁同事');
    expect(view.expand()).toBeUndefined();
    await view.show({ id: 'other', changes });
    expect(view.text()).not.toContain('丁同事');
  });
});
