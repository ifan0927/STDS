import { ChangeDetectionStrategy, Component, computed, inject, input } from '@angular/core';
import { rxResource } from '@angular/core/rxjs-interop';
import { ActivatedRoute, Router } from '@angular/router';
import { NzMessageService } from 'ng-zorro-antd/message';
import { map } from 'rxjs';
import { LeasingService } from '../../../api/generated/client';
import type { Room } from '../../../api/generated/client/model';
import {
  GetRoomParams,
  listFacilitiesQueryPageSizeMax,
  listPropertiesQueryPageSizeMax,
} from '../../../api/generated/zod/leasing/leasing.zod';
import { CurrentUser } from '../../../core/current-user';
import { UrlValue } from '../../../core/list-query';
import { loadAllPages } from '../../../core/load-all-pages';
import { checkedPathParam } from '../../../core/path-param';
import { savedMessage } from '../../../core/saved-message';
import { pageNames } from '../../../core/shared-text';
import { ViewState, viewStateFor } from '../../../core/view-state';
import { PageBody } from '../../../templates/page-frame/page-body';
import { PageFrame } from '../../../templates/page-frame/page-frame';
import { propertyOption } from '../property-workbench/workbench-items';
import { inactiveFacility } from '../room-labels';
import { RoomForm } from './room-form';

const invalidAddress = { title: '找不到此房間', description: '網址中的房間識別碼不正確。' };

@Component({
  selector: 'app-room-form-page',
  imports: [PageBody, PageFrame, RoomForm],
  templateUrl: './room-form-page.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class RoomFormPage {
  readonly view = input<UrlValue>();
  readonly lease = input<UrlValue>();
  readonly property = input<UrlValue>();
  protected readonly pageNames = pageNames;
  private readonly user = inject(CurrentUser);
  private readonly router = inject(Router);
  private readonly message = inject(NzMessageService);
  private readonly api = inject(LeasingService);
  private readonly forbidden = inject(ActivatedRoute).snapshot.data['forbidden'] === true;
  private readonly param = checkedPathParam('id', GetRoomParams.shape.id);
  protected readonly isNew = computed(() => this.param().status === 'absent');
  protected readonly room = rxResource({
    params: () => {
      const param = this.param();
      return !this.forbidden && param.status === 'valid' ? param.value : undefined;
    },
    stream: ({ params }) => this.api.getRoom(params),
  });
  protected readonly canSave = computed(() =>
    this.isNew()
      ? this.user.can('leasing.room.create')
      : this.room.hasValue() && this.room.value().allowedActions.includes('leasing.room.update'),
  );
  protected readonly options = rxResource({
    params: () => (this.forbidden || !this.isNew() ? undefined : {}),
    stream: () =>
      loadAllPages((page) =>
        this.api.listProperties({
          page,
          pageSize: listPropertiesQueryPageSizeMax,
          status: 'managed',
        }),
      ).pipe(
        map((items) =>
          items
            .filter((item) => item.allowedActions.includes('leasing.room.create'))
            .map(propertyOption),
        ),
      ),
  });
  private readonly facilities = rxResource({
    params: () => (this.forbidden || this.param().status === 'invalid' ? undefined : this.param()),
    stream: () =>
      loadAllPages((page) =>
        this.api.listFacilities({
          page,
          pageSize: listFacilitiesQueryPageSizeMax,
          category: 'room',
          ...(this.isNew() ? { status: 'active' as const } : {}),
        }),
      ),
  });
  protected readonly devices = computed(() => {
    const original = new Set(this.room.value()?.facilities.map(({ id }) => id));
    return (this.facilities.value() ?? [])
      .filter(
        (item) => item.category === 'room' && (item.status === 'active' || original.has(item.id)),
      )
      .map(({ id, name, status }) => ({
        value: id,
        label: status === 'inactive' ? name + inactiveFacility : name,
      }));
  });
  protected readonly state = computed<ViewState>(() =>
    this.forbidden
      ? { kind: 'forbidden' }
      : viewStateFor({
          invalidAddress: this.param().status === 'invalid' ? invalidAddress : undefined,
          resources: [this.room, this.options, this.facilities],
        }),
  );
  protected readonly initial = computed(() => {
    const id = this.property();
    return typeof id === 'string'
      ? (this.options.value()?.find((option) => option.value.toLowerCase() === id.toLowerCase())
          ?.value ?? null)
      : null;
  });

  protected deleted() {
    void this.router.navigate(['/workbench'], {
      queryParams: { property: this.property(), view: this.view() },
    });
  }

  protected saved(room: Room) {
    this.message.success(savedMessage);
    void this.router.navigate(['/workbench'], {
      queryParams: {
        property: this.property() === undefined ? null : room.propertyId,
        view: this.isNew() && this.view() === 'due' ? undefined : this.view(),
        lease: this.isNew() ? undefined : this.lease(),
        ...(!this.isNew() && this.lease() ? { tab: 'room' } : {}),
        room: room.id,
      },
    });
  }
}
