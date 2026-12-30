import { InjectionToken, computed, inject, signal } from '@angular/core';
import { Example, Payment, example, properties } from './walkthrough-data';
export type { Example, Payment } from './walkthrough-data';
import { of } from 'rxjs';
import { LeasingService } from '../../../api/generated/client';
import type { ListWorkbenchRowsParams } from '../../../api/generated/client/model';
import { CurrentUser } from '../../../core/current-user';
import { formatDateTime, formatMoney } from '../../../core/format';
import { Charge, Collection, balance, dueStatus } from '../../../lease-fields/collection';
import { taipeiToday } from '../../../lease-fields/deposit-fields-model';
import { roomItem } from './workbench-items';

export const preview = new InjectionToken<boolean>('collection preview');

export function scheduleStatus(charge: Charge) {
  if (charge.amount === 0) return '免收';
  if (charge.settled && charge.paid < charge.amount) return '已結清';
  if (balance(charge) === 0) return '已收';
  const today = taipeiToday();
  if (charge.due < today) return '逾期';
  if (charge.paid > 0) return '部分已收';
  return charge.due === today ? '今日到期' : '未到期';
}

export function pendingItem(entry: Example) {
  const item = roomItem(entry.row, 'search', true);
  item.secondary = entry.row.room.propertyDisplayName;
  const due = entry.charges.filter((c) => balance(c) && c.due <= taipeiToday());
  const days = (Date.parse(taipeiToday()) - Date.parse(due[0].due)) / 86400000;
  const name =
    days > 30 ? '逾期超過 30 天' : days > 7 ? '逾期 8 至 30 天' : '今日到期或逾期 7 天內';
  item.group = { id: name, name };
  item.status = dueStatus(days);
  item.secondary += ' ' + formatMoney(due.reduce((sum, c) => sum + balance(c), 0));
  return item;
}

export class Walkthrough {
  readonly entries = Array.from({ length: 201 }, (_, i) => example(i + 5));
  readonly revision = signal(0);
  readonly pending = computed(() => {
    this.revision();
    return this.entries
      .filter((e) => e.row.lease && e.charges.some((c) => balance(c) && c.due <= taipeiToday()))
      .sort((a, b) => a.charges.find(balance)!.due.localeCompare(b.charges.find(balance)!.due));
  });
  find(lease?: string) {
    return this.entries.find((e) => e.detail.id === lease);
  }
  listProperties() {
    return of({ items: properties, total: properties.length, page: 1, pageSize: 100 });
  }
  listWorkbenchRows({
    propertyId,
    roomId,
    q,
    view,
    page = 1,
    pageSize = 100,
  }: ListWorkbenchRowsParams) {
    const rows = this.entries
      .map((e) => e.row)
      .filter(
        ({ room, lease }) =>
          (!propertyId || propertyId === room.propertyId) &&
          (!roomId || roomId === room.id) &&
          (roomId || q || !lease?.hasNext) &&
          (!q || [room.number, lease?.tenantName, '0912-345-678'].some((s) => s?.includes(q))) &&
          (!view || (view === 'vacant' ? !lease : lease && lease.daysToEnd <= 60)),
      );
    return of({
      items: rows.slice((page - 1) * pageSize, page * pageSize),
      total: rows.length,
      page,
      pageSize,
    });
  }
  getRoom(key: string) {
    return of(this.entries.find((e) => e.row.room.id === key)!.row.room);
  }
  getLease(key: string) {
    return of(this.refreshSchedule(this.find(key)!));
  }
  refreshSchedule(entry: Example) {
    const detail = entry.detail;
    detail.deposit.receivedAmount = entry.charges.find((c) => !c.period)?.paid ?? 0;
    detail.rentCharges = entry.charges
      .filter((c) => c.period)
      .map((c) => ({
        startDate: c.due,
        endDate: c.period.slice(-10),
        dueDate: c.due,
        amountDue: c.amount,
      }));
    detail.rentTotalAmount = detail.rentCharges.reduce((sum, c) => sum + c.amountDue, 0);
    return detail;
  }
  collect(entry: Example, form: Collection) {
    for (const row of form.selected) {
      const amount = Number(row.value);
      row.charge.paid += amount;
      row.charge.settled = row.settle;
      entry.records.unshift({
        charge: row.charge,
        amount,
        settle: row.settle,
        date: form.date,
        method: form.method,
      });
    }
    this.revision.update((v) => v + 1);
  }
  voidPayment(payment: Payment, reason: string) {
    if (!reason.trim() || payment.reason) return;
    payment.reason = reason.trim();
    payment.voided = formatDateTime(new Date().toISOString());
    payment.charge.paid -= payment.amount;
    payment.charge.settled = false;
    this.revision.update((v) => v + 1);
  }
}

export function demoProvider() {
  return inject(preview, { optional: true }) && inject(CurrentUser).can('leasing.lease.view')
    ? new Walkthrough()
    : null;
}

export function workbenchService() {
  return inject(Walkthrough) ?? inject(LeasingService, { skipSelf: true });
}
