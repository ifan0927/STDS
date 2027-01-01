import type { LeaseCharge, LeaseDetails } from '../../src/app/api/generated/client/model';
import { leaseDetails, tabReplies } from './fixtures';

export function collectionLease(): LeaseDetails {
  const { json } = tabReplies['GET /api/v1/workbench-rows'](new URLSearchParams('page=1'));
  const row = json.items.find((item) => item.room.number === 'A05')!;
  const lease = leaseDetails(row.lease!, row.room);
  lease.charges = lease.rentCharges.map((rent, index): LeaseCharge => ({
    ...rent,
    id: '0193f0a0-0000-7000-8000-' + String(index + 1).padStart(12, '0'),
    kind: 'rent',
    cycle: lease.cycle,
    monthlyRent: lease.monthlyRent,
    originalAmount: rent.amountDue,
    receivedAmount: 0,
    outstandingAmount: rent.amountDue,
    status: index < 2 ? 'overdue' : index === 2 ? 'due_today' : 'upcoming',
    overdueDays: [59, 28][index] ?? 0,
    allowedActions: ['leasing.receipt.create'],
    blockedActions: [],
  }));
  return lease;
}

export function addDeposit(lease: LeaseDetails) {
  lease.deposit.receivedAmount = 0;
  lease.deposit.receipts = [];
  lease.charges.push({
    id: '0193f0a0-0000-7000-8000-000000000100',
    kind: 'deposit',
    originalAmount: lease.deposit.amount,
    amountDue: lease.deposit.amount,
    receivedAmount: 0,
    outstandingAmount: lease.deposit.amount,
    dueDate: lease.startDate,
    status: lease.charges[0].status,
    overdueDays: lease.charges[0].overdueDays,
    allowedActions: ['leasing.receipt.create'],
    blockedActions: [],
  });
}

export function allowUnpaidAdjustments(lease: LeaseDetails) {
  for (const charge of lease.charges) {
    if (!charge.receivedAmount) charge.allowedActions.push('leasing.charge.adjust');
  }
}
