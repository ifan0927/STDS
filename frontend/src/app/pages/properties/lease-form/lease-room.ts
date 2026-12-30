import { inject, signal } from '@angular/core';
import { ParamMap } from '@angular/router';
import { catchError, EMPTY, forkJoin, of, switchMap } from 'rxjs';

import { LeasingService } from '../../../api/generated/client';
import type { Room, WorkbenchLease } from '../../../api/generated/client/model';
import {
  GetRoomParams,
  listWorkbenchRowsQueryPageSizeMax,
} from '../../../api/generated/zod/leasing/leasing.zod';
import { readProblem } from '../../../core/problem';
import { checkedQueryParam } from '../../../core/list-query';
import { loadAllPages } from '../../../core/load-all-pages';
import { ViewState } from '../../../core/view-state';

export const noPrices = '此房間尚無繳法定價，請先編輯房間';

function blocked(id: string, room?: Room, ended = false) {
  if (!id) return '請先從工作台選擇房間';
  if (!room) return '找不到此房間';
  if (ended) return '此物業已結束代管，不能新增租約';
  if (room.status === 'inactive') return '此房間已停用，不能新增租約';
  return room.rents.length ? '' : noPrices;
}

export class LeaseRoom {
  private readonly api = inject(LeasingService);
  readonly state = signal<ViewState>({ kind: 'loading' });
  readonly room = signal<Room | undefined>(undefined);
  readonly reason = signal('');
  readonly last = signal<WorkbenchLease | undefined>(undefined);

  load(params: ParamMap) {
    const raw = params.getAll('room');
    const id = checkedQueryParam(raw.length === 1 ? raw[0] : raw, GetRoomParams.shape.id);
    this.room.set(undefined);
    if (!id) {
      this.reason.set(blocked(raw.join()));
      this.state.set({ kind: 'ready' });
      return EMPTY;
    }
    this.state.set({ kind: 'loading' });
    return this.api.getRoom(id).pipe(
      catchError((error) => {
        this.reason.set(error.status === 404 ? blocked(id) : readProblem(error).message);
        this.state.set({ kind: 'ready' });
        return EMPTY;
      }),
      switchMap((room) =>
        forkJoin({
          room: of(room),
          property: this.api.getProperty(room.propertyId),
          rows: loadAllPages((page) =>
            this.api.listWorkbenchRows({
              roomId: id,
              page,
              pageSize: listWorkbenchRowsQueryPageSizeMax,
            }),
          ),
        }),
      ),
      catchError((error) => {
        this.reason.set(readProblem(error).message);
        this.state.set({ kind: 'ready' });
        return EMPTY;
      }),
      switchMap(({ room, property, rows }) => {
        this.state.set({ kind: 'ready' });
        this.room.set(room);
        this.reason.set(blocked(id, room, property.status === 'ended'));
        if (this.reason()) return EMPTY;
        const last = rows.find((row) => row.lease && !row.lease.hasNext)?.lease;
        this.last.set(last);
        return of(room);
      }),
    );
  }
}
