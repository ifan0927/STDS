import { inject, signal } from '@angular/core';
import { NzMessageService } from 'ng-zorro-antd/message';
import { finalize, Subscription } from 'rxjs';
import { LeasingService } from '../../../api/generated/client';
import type { Party } from '../../../api/generated/client/model';
import { readProblem } from '../../../core/problem';
import { IdentityInput } from '../../../party-fields/identity-input';

export class ExistingIdentity extends IdentityInput {
  readonly changing = signal(false);
  readonly revealed = signal('');
  readonly loading = signal(false);
  private readonly api = inject(LeasingService);
  private readonly messages = inject(NzMessageService);
  private request?: Subscription;

  override clear() {
    this.change(false);
  }

  change(active: boolean) {
    this.hide();
    super.clear();
    this.changing.set(active);
  }

  hide() {
    this.request?.unsubscribe();
    this.request = undefined;
    this.revealed.set('');
  }

  show(party: Party) {
    if (this.loading() || !party.allowedActions.includes('leasing.party.view_identity')) return;
    this.loading.set(true);
    this.request = this.api
      .getPartyIdentityNumber(party.id)
      .pipe(finalize(() => this.loading.set(false)))
      .subscribe({
        next: (result) => this.revealed.set(result.identityNumber),
        error: (error: unknown) => this.messages.error(readProblem(error).message),
      });
  }
}
