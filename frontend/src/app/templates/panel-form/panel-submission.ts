import { computed, DestroyRef, inject, linkedSignal, signal } from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { CanDeactivateFn } from '@angular/router';
import { NzMessageService } from 'ng-zorro-antd/message';
import { defer, finalize, first, Observable } from 'rxjs';

import { FormSubmission, FormSubmissionOptions, Resendable } from '../../core/form-submission';

const savingWarning = '正在儲存，請稍候';
const leaveWhileSaving = '正在儲存，仍要離開此頁面嗎？';
const switchWarning = '請先確認這筆是否已儲存';
const leaveWarning = '無法確認這筆是否已儲存，仍要離開此頁面嗎？';

interface PanelOptions<Result, Reloaded> extends FormSubmissionOptions<Result> {
  idempotent: Resendable<Result>;
  reload: () => Observable<Reloaded>;
  reloaded?: (value: Reloaded) => void;
  saved: (result: Result) => void;
}

/** One per panel. Check trySwitch before changing the selection or hiding this form. */
export class PanelSubmission<Result, Reloaded = unknown> {
  private readonly messages = inject(NzMessageService);
  private readonly destroyRef = inject(DestroyRef);
  private readonly entry = signal(0);
  private readonly generation = computed(() => [this.options.record(), this.entry()]);
  private readonly confirmed = linkedSignal({ source: this.generation, computation: () => false });
  readonly submission: FormSubmission<Result>;
  readonly reloading = signal(false);
  readonly reloadFailed = signal(false);
  readonly canSwitch = computed(() => !this.busy() && !this.submission.outcomeUnknown());
  readonly busy = computed(
    () => this.reloading() || (this.submission.saving() && !this.confirmed()),
  );

  constructor(readonly options: PanelOptions<Result, Reloaded>) {
    this.submission = new FormSubmission({ ...options, record: this.generation });
    // FormSubmission keeps saving true after success. Allow restart from saved onward.
    this.options = {
      ...options,
      saved: (result) => {
        this.confirmed.set(true);
        options.saved(result);
      },
    };
  }

  trySwitch(): boolean {
    if (this.canSwitch()) return true;
    this.messages.warning(this.submission.outcomeUnknown() ? switchWarning : savingWarning);
    return false;
  }

  canLeave(): boolean {
    if (this.canSwitch()) return true;
    return window.confirm(this.submission.outcomeUnknown() ? leaveWarning : leaveWhileSaving);
  }

  resend(): void {
    if (this.busy()) return;
    this.reloadFailed.set(false);
    this.submission.resend(this.options.saved);
  }

  /** Call after a confirmed save to enter another record in this panel. */
  restart(): void {
    if (!this.canSwitch() || this.busy()) return;
    this.resetEntry();
  }

  private resetEntry(): void {
    this.reloadFailed.set(false);
    this.options.idempotent.forget();
    this.options.form.reset();
    this.entry.update((value) => value + 1);
  }

  reload(): void {
    if (this.busy() || this.canSwitch()) return;
    const generation = this.generation();
    this.reloading.set(true);
    this.reloadFailed.set(false);
    defer(() => this.options.reload())
      .pipe(
        first(),
        takeUntilDestroyed(this.destroyRef),
        finalize(() => this.reloading.set(false)),
      )
      .subscribe({
        next: (value) => {
          if (this.generation() !== generation) return;
          this.resetEntry();
          this.options.reloaded?.(value);
        },
        error: () => this.reloadFailed.set(true),
      });
  }
}

// Pair with runGuardsAndResolvers: 'always' for query changes and browser Back.
export const guardPanel: CanDeactivateFn<{
  panel: Pick<PanelSubmission<unknown>, 'trySwitch' | 'canLeave'>;
}> = (page, current, _state, next) => {
  let target = next.root;
  while (target.firstChild) {
    target = target.firstChild;
    if (target.routeConfig === current.routeConfig) return page.panel.trySwitch();
  }
  return page.panel.canLeave();
};
