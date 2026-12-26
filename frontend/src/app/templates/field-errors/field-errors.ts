import {
  ChangeDetectionStrategy,
  ChangeDetectorRef,
  Component,
  effect,
  inject,
  input,
} from '@angular/core';
import { AbstractControl } from '@angular/forms';

import { serverErrors } from '../../core/problem';

/** Render inside nzErrorTip so the form control still decides when to show errors. */
@Component({
  selector: 'app-field-errors',
  template: `
    @if (control().getError('contract'); as hint) {
      <div>{{ hint }}</div>
    }
    @for (message of serverErrors(control()); track $index) {
      <div>{{ message }}</div>
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class FieldErrors {
  readonly control = input.required<AbstractControl>();
  protected readonly serverErrors = serverErrors;

  constructor() {
    const changeDetector = inject(ChangeDetectorRef);
    // A new error can leave the same control INVALID. Refresh on every status event.
    effect((onCleanup) => {
      const subscription = this.control().statusChanges.subscribe(() =>
        changeDetector.markForCheck(),
      );
      onCleanup(() => subscription.unsubscribe());
    });
  }
}
