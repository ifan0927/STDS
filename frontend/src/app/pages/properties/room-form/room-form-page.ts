import { ChangeDetectionStrategy, Component, computed, inject, input } from '@angular/core';
import { rxResource } from '@angular/core/rxjs-interop';
import { ActivatedRoute, Router } from '@angular/router';
import { NzMessageService } from 'ng-zorro-antd/message';
import { map } from 'rxjs';
import { LeasingService } from '../../../api/generated/client';
import type { Room } from '../../../api/generated/client/model';
import {
  listFacilitiesQueryPageSizeMax,
  listPropertiesQueryPageSizeMax,
} from '../../../api/generated/zod/leasing/leasing.zod';
import { CurrentUser } from '../../../core/current-user';
import { UrlValue } from '../../../core/list-query';
import { loadAllPages } from '../../../core/load-all-pages';
import { savedMessage } from '../../../core/saved-message';
import { pageNames } from '../../../core/shared-text';
import { ViewState, viewStateFor } from '../../../core/view-state';
import { PageBody } from '../../../templates/page-frame/page-body';
import { PageFrame } from '../../../templates/page-frame/page-frame';
import { propertyOption } from '../property-workbench/workbench-items';
import { RoomForm } from './room-form';

@Component({
  selector: 'app-room-form-page',
  imports: [PageBody, PageFrame, RoomForm],
  templateUrl: './room-form-page.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class RoomFormPage {
  readonly property = input<UrlValue>();
  protected readonly pageNames = pageNames;
  protected readonly user = inject(CurrentUser);
  private readonly router = inject(Router);
  private readonly message = inject(NzMessageService);
  private readonly api = inject(LeasingService);
  private readonly forbidden = inject(ActivatedRoute).snapshot.data['forbidden'] === true;
  protected readonly options = rxResource({
    params: () => (this.forbidden ? undefined : {}),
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
  protected readonly facilities = rxResource({
    params: () => (this.forbidden ? undefined : {}),
    stream: () =>
      loadAllPages((page) =>
        this.api.listFacilities({
          page,
          pageSize: listFacilitiesQueryPageSizeMax,
          category: 'room',
          status: 'active',
        }),
      ).pipe(
        map((items) =>
          items
            .filter(({ category, status }) => category === 'room' && status === 'active')
            .map(({ id, name }) => ({ value: id, label: name })),
        ),
      ),
  });
  protected readonly state = computed<ViewState>(() =>
    this.forbidden
      ? { kind: 'forbidden' }
      : viewStateFor({ resources: [this.options, this.facilities] }),
  );
  protected readonly initial = computed(() => {
    const id = this.property();
    return typeof id === 'string'
      ? (this.options.value()?.find((option) => option.value.toLowerCase() === id.toLowerCase())
          ?.value ?? null)
      : null;
  });

  protected saved(room: Room) {
    this.message.success(savedMessage);
    void this.router.navigate(['/workbench'], {
      queryParams: {
        property: this.property() === undefined ? null : room.propertyId,
        room: room.id,
      },
    });
  }
}
