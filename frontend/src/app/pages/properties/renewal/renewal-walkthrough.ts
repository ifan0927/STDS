import { HttpErrorResponse, HttpHeaders } from '@angular/common/http';
import { addMonths, endOfMonth } from 'date-fns';
import { of, throwError } from 'rxjs';
import { calendarDate } from '../../../core/format';
import type { ViewState } from '../../../core/view-state';
import type { RentComparison } from '../rent-comparison/rent-comparison-panel';

export interface Renewal {
  endDate: string;
  monthlyRent: number;
}

export function walkthrough(id: string, room?: string, subtitle = '和安大樓 A05 王小明') {
  const partial = ['paid', 'merge', 'blocked'].includes(id);
  const waived = id === 'waived';
  const state: ViewState = { kind: 'ready' };
  const lease = {
    state: state as ViewState,
    subtitle,
    exampleEnd: id === 'long' ? '2031-12-31' : undefined,
    exampleRent: id === 'raised' ? 6000 : undefined,
    startDate: '2026-01-01',
    endDate: partial ? '2026-03-11' : waived ? '2026-01-30' : '2026-12-31',
    price: 5800,
    monthlyRent: waived ? 5815 : 5800,
    query: {
      room: room ?? '00000000-0000-4000-8000-000000000005',
      lease: room ? id : '00000000-0000-4000-8000-000000000006',
      tab: 'lease',
    },
  };
  if (id === 'missing') lease.state = { kind: 'notFound', title: '找不到租約' };
  if (id === 'error') lease.state = { kind: 'error', message: '無法讀取租約，請稍後再試。' };

  let attempted: string | undefined;
  let failed = false;
  function preview({
    endDate,
    monthlyRent,
  }: Renewal): { error: string } | { failure: string } | { comparison: RentComparison } {
    if (id === 'failure' && !failed) {
      failed = true;
      return { failure: '無法讀取對照，請修改欄位後再試。' };
    }
    if (endDate <= lease.endDate) return { error: '新到期日必須晚於目前到期日' };
    if (id === 'overlap' && endDate >= '2027-07-01')
      return { error: '與下一份租約重疊，請將新到期日改為 2027-06-30 或更早。' };

    const raised = monthlyRent === 6000;
    const periods: RentComparison['periods'][number][] = [];
    function months(first: number, count: number) {
      for (let i = first; i < first + count; i++) {
        const date = addMonths(new Date(2026, 0, 1), i);
        periods.push({
          startDate: calendarDate(date),
          endDate: calendarDate(endOfMonth(date)),
          before: null,
          after: monthlyRent,
        });
      }
    }
    function result(totalAmount: number) {
      return { comparison: { periods, totalAmount, paidPeriods: 'unchanged' } as RentComparison };
    }

    const unsupported = {
      failure:
        id === 'overlap'
          ? '走查範例請使用 2027-06-30，月租金 5,800 元。'
          : waived
            ? '走查範例請使用 2027-01-30，月租金 5,815 元。'
            : '走查範例請使用預設日期，月租金 5,800 或 6,000 元。',
    };
    const supplement = '補足本期，依原租金';
    if (waived && endDate === '2027-01-30' && monthlyRent === 5815) {
      periods.push({
        startDate: '2026-01-31',
        endDate: '2026-01-31',
        before: null,
        after: 0,
        note: supplement,
      });
      months(1, 11);
      periods.push({ startDate: '2027-01-01', endDate, before: null, after: 5815 });
      return result(75595);
    }
    if (waived || (!raised && monthlyRent !== 5800)) return unsupported;
    if (partial && endDate === '2027-03-11') {
      const paid = id === 'paid' || !!attempted;
      periods.push({
        startDate: paid ? '2026-03-12' : '2026-03-01',
        endDate: '2026-03-31',
        before: paid ? null : 2000,
        after: paid ? 3677 : 5800,
        note: paid ? supplement : '併為完整一期，原手動調整為 $2,000，不保留',
      });
      months(3, 11);
      periods.push({ startDate: '2027-03-01', endDate, before: null, after: raised ? 2200 : 2123 });
      if (id === 'blocked' && paid) return result(raised ? 85477 : 83200);
      return result(raised ? 85600 : 83323);
    }
    if (!partial && !waived) {
      if (endDate === '2027-06-30') {
        months(12, 6);
        return result(raised ? 105600 : 104400);
      }
      if (endDate === '2027-12-31') {
        months(12, 12);
        return result(raised ? 141600 : 139200);
      }
      if (endDate === '2031-12-31') {
        months(12, 60);
        return result(raised ? 429600 : 417600);
      }
    }
    return unsupported;
  }

  function save(body: Renewal, key: string) {
    if (attempted && (id !== 'unknown' || key === attempted)) return of(body);
    attempted = key;
    if (id === 'unknown') return throwError(() => new HttpErrorResponse({ status: 0 }));
    if (id !== 'blocked') return of(body);
    const title = '已有新的收款，請確認更新後的對照再儲存。';
    return throwError(
      () =>
        new HttpErrorResponse({
          status: 409,
          headers: new HttpHeaders({ 'Content-Type': 'application/problem+json' }),
          error: { type: 'about:blank', status: 409, title, code: 'conflict' },
        }),
    );
  }
  return { ...lease, preview, save };
}
