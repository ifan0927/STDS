import { HttpErrorResponse } from '@angular/common/http';
import type { CreateReceiptsBody, LeaseDetails } from '../../../api/generated/client/model';
import { formatDate, formatMoney } from '../../../core/format';
import { cycles } from '../../../core/room-rent';

export function isDuplicate(error: unknown) {
  if (!(error instanceof HttpErrorResponse) || error.status !== 409) return false;
  return error.error?.code === 'leasing.receipt_possible_duplicate';
}

export function duplicatePrompt(body: CreateReceiptsBody, lease?: LeaseDetails) {
  const amounts = new Set(body.items.map((item) => item.amount));
  const matches = lease?.receipts.filter(
    (r) =>
      !r.voidedAt &&
      r.receivedDate === body.receivedDate &&
      r.method === body.method &&
      amounts.has(r.amount),
  );
  const lines = matches?.map((r) => {
    const charge = lease?.charges.find((c) => c.id === r.chargeId);
    const item =
      charge?.kind === 'rent'
        ? `${cycles[lease!.cycle]}租金 ${formatDate(charge.startDate)} 至 ${formatDate(charge.endDate)}`
        : charge
          ? '押金'
          : '—';
    const method = r.method === 'cash' ? '現金' : '匯款';
    return `已有 ${formatDate(r.receivedDate)} ${item} ${method} ${formatMoney(r.amount)}（${r.handlerName} 登記）`;
  });
  return {
    question: '可能重複收款，仍要記錄嗎？',
    consequence: lines?.length
      ? (`${lines.join('。')}。` as const)
      : '已有相同日期、金額與方式的收款。',
    verb: '仍要記錄',
    destructive: false,
  } as const;
}
