import { inject, signal } from '@angular/core';
import { ActivatedRoute, Router } from '@angular/router';
import { NzMessageService } from 'ng-zorro-antd/message';
import { catchError, switchMap, tap, throwError } from 'rxjs';
import { LeasingService } from '../../../api/generated/client';
import type { Lease, NewLease, Room } from '../../../api/generated/client/model';
import { leaseErrors } from '../../../lease-fields/lease-errors';
import { IdempotentSubmission } from '../../../core/idempotency-key';
import { pageNames } from '../../../core/shared-text';

const description = '租約可能已新增。請以相同內容重新送出，或回到工作台確認。';

export function leaseSave(refresh: (room: Room) => void, findTenant: () => void) {
  const api = inject(LeasingService);
  const route = inject(ActivatedRoute);
  const router = inject(Router);
  const message = inject(NzMessageService);
  const missingTenantData = signal(false);
  const creation = new IdempotentSubmission(
    { name: pageNames.createLease, listName: pageNames.workbench, list: '/workbench' },
    (body: NewLease, key: string) =>
      api.createLease(body, { 'Idempotency-Key': key }).pipe(
        catchError((error: unknown) => {
          const {
            reload,
            response,
            missingTenantData: missing,
            duplicateIdentity,
          } = leaseErrors(error);
          if (body.newTenant && duplicateIdentity) findTenant();
          // A new tenant rejection must preserve the hidden customer's repair link.
          if (body.tenantId) missingTenantData.set(missing);
          const rejected = throwError(() => response);
          if (!reload) return rejected;
          return api.getRoom(body.roomId).pipe(
            tap(refresh),
            catchError(() => rejected),
            switchMap(() => rejected),
          );
        }),
      ),
  );
  function saved(lease: Lease) {
    message.success('已新增租約');
    const { property, view } = route.snapshot.queryParams;
    void router.navigate(['/workbench'], {
      queryParams: {
        property,
        view: view === 'due' ? undefined : view === 'vacant' ? 'all' : view,
        room: lease.roomId,
        lease: lease.id,
      },
    });
  }
  return { creation, missingTenantData, recovery: { description, saved } };
}
