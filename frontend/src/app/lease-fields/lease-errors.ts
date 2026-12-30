import { HttpErrorResponse } from '@angular/common/http';
import { Problem } from '../api/generated/zod/stdsApi.schemas.zod';

export function leaseErrors(error: unknown) {
  if (
    !(error instanceof HttpErrorResponse) ||
    !error.headers.get('Content-Type')?.startsWith('application/problem+json')
  )
    throw error;
  const problem = Problem.safeParse(error.error).data;
  if (!problem || !problem.errors) throw error;
  let reload = false;
  const errors = problem.errors.map((entry) => {
    const stale =
      entry.code === 'leasing.lease_billing_months_changed' ||
      entry.code === 'leasing.lease_cycle_not_priced';
    reload ||= stale;
    // These refer to a group or a price, not an editable field.
    return stale || entry.field === 'deposit.receipt' ? { ...entry, field: 'form' } : entry;
  });
  return {
    reload,
    duplicateIdentity: errors.some(({ code }) => code === 'leasing.party_identity_taken'),
    missingTenantData: errors.some(
      ({ code }) =>
        code === 'leasing.lease_tenant_phone_required' ||
        code === 'leasing.lease_tenant_identity_required',
    ),
    response: new HttpErrorResponse({
      ...error,
      error: { ...problem, errors },
      url: error.url ?? undefined,
    }),
  };
}
