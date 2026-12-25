import { ChangeDetectionStrategy, Component, computed, inject } from '@angular/core';
import { ActivatedRoute, Router } from '@angular/router';
import { NzMessageService } from 'ng-zorro-antd/message';
import { rxResource } from '@angular/core/rxjs-interop';
import { LeasingService } from '../../../api/generated/client';
import { EMPTY, expand, reduce } from 'rxjs';
import type { Facility } from '../../../api/generated/client/model';
import {
  GetPropertyParams,
  listFacilitiesQueryPageSizeMax,
} from '../../../api/generated/zod/leasing/leasing.zod';
import { checkedPathParam } from '../../../core/path-param';
import { viewStateFor, ViewState } from '../../../core/view-state';
import { CurrentUser } from '../../../core/current-user';
import { savedMessage } from '../../../core/saved-message';
import { pageNames } from '../../../core/shared-text';
import { PageBody } from '../../../templates/page-frame/page-body';
import { PageFrame } from '../../../templates/page-frame/page-frame';
import { PropertyForm } from './property-form';

const invalidAddress = { title: '找不到此物業', description: '網址中的物業識別碼不正確。' };

@Component({
  selector: 'app-property-form-page',
  imports: [PageBody, PageFrame, PropertyForm],
  templateUrl: './property-form-page.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class PropertyFormPage {
  protected readonly pageNames = pageNames;
  private readonly api = inject(LeasingService);
  private readonly route = inject(ActivatedRoute);
  private readonly router = inject(Router);
  private readonly message = inject(NzMessageService);
  private readonly user = inject(CurrentUser);
  private readonly param = checkedPathParam('id', GetPropertyParams.shape.id);
  protected readonly isNew = computed(() => this.param().status === 'absent');
  private readonly forbidden = this.route.snapshot.data['forbidden'] === true;
  private readonly id = computed(() => {
    const param = this.param();
    return param.status === 'valid' ? param.value : undefined;
  });
  protected readonly property = rxResource({
    params: () => (this.forbidden ? undefined : this.id()),
    stream: ({ params }) => this.api.getProperty(params),
  });
  protected readonly facilities = rxResource({
    params: () =>
      this.forbidden || this.param().status === 'invalid' ? undefined : (this.id() ?? 'new'),
    stream: () => {
      const load = (page: number) =>
        this.api.listFacilities({
          category: 'public',
          page,
          pageSize: listFacilitiesQueryPageSizeMax,
        });
      return load(1).pipe(
        expand(({ page, pageSize, total }) => (page * pageSize < total ? load(page + 1) : EMPTY)),
        reduce((all: Facility[], { items }) => all.concat(items), []),
      );
    },
  });
  protected readonly state = computed<ViewState>(() =>
    this.forbidden
      ? { kind: 'forbidden' }
      : viewStateFor({
          invalidAddress: this.param().status === 'invalid' ? invalidAddress : undefined,
          resources: [this.property, this.facilities],
        }),
  );
  private readonly actions = computed(() =>
    this.property.hasValue() ? this.property.value().allowedActions : [],
  );
  protected readonly canSave = computed(() =>
    this.isNew()
      ? this.user.can('leasing.property.create')
      : this.actions().includes('leasing.property.update'),
  );
  protected saved() {
    this.message.success(savedMessage);
    void this.router.navigate(['/properties'], { queryParamsHandling: 'preserve' });
  }
}
