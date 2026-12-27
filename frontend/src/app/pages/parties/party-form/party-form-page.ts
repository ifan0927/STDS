import { ChangeDetectionStrategy, Component, computed, inject } from '@angular/core';
import { rxResource } from '@angular/core/rxjs-interop';
import { ActivatedRoute, Router } from '@angular/router';
import { NzMessageService } from 'ng-zorro-antd/message';
import { LeasingService } from '../../../api/generated/client';
import { GetPartyParams } from '../../../api/generated/zod/leasing/leasing.zod';
import { checkedPathParam } from '../../../core/path-param';
import { CurrentUser } from '../../../core/current-user';
import { savedMessage } from '../../../core/saved-message';
import { pageNames } from '../../../core/shared-text';
import { viewStateFor, ViewState } from '../../../core/view-state';
import { PageBody } from '../../../templates/page-frame/page-body';
import { PageFrame } from '../../../templates/page-frame/page-frame';
import { PartyForm } from './party-form';

const invalidAddress = { title: '找不到此客戶', description: '網址中的客戶識別碼不正確。' };

@Component({
  selector: 'app-party-form-page',
  imports: [PageBody, PageFrame, PartyForm],
  templateUrl: './party-form-page.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class PartyFormPage {
  protected readonly pageNames = pageNames;
  private readonly api = inject(LeasingService);
  private readonly route = inject(ActivatedRoute);
  private readonly router = inject(Router);
  private readonly message = inject(NzMessageService);
  private readonly user = inject(CurrentUser);
  private readonly param = checkedPathParam('id', GetPartyParams.shape.id);
  protected readonly isNew = computed(() => this.param().status === 'absent');
  private readonly forbidden = this.route.snapshot.data['forbidden'] === true;
  private readonly id = computed(() => {
    const param = this.param();
    return param.status === 'valid' ? param.value : undefined;
  });
  protected readonly party = rxResource({
    params: () => (this.forbidden ? undefined : this.id()),
    stream: ({ params }) => this.api.getParty(params),
  });
  protected readonly state = computed<ViewState>(() =>
    this.forbidden
      ? { kind: 'forbidden' }
      : viewStateFor({
          invalidAddress: this.param().status === 'invalid' ? invalidAddress : undefined,
          resources: [this.party],
        }),
  );
  private readonly actions = computed(() =>
    this.party.hasValue() ? this.party.value().allowedActions : [],
  );
  protected readonly canSave = computed(() =>
    this.isNew()
      ? this.user.can('leasing.party.create')
      : this.actions().includes('leasing.party.update'),
  );

  protected saved() {
    this.message.success(savedMessage);
    this.back();
  }

  protected back() {
    void this.router.navigate(['/parties'], { queryParamsHandling: 'preserve' });
  }
}
