import { HttpErrorResponse } from '@angular/common/http';
import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';
import { NzAlertModule } from 'ng-zorro-antd/alert';
import { NzResultModule } from 'ng-zorro-antd/result';

import { readProblem } from '../../core/problem';

/**
 * What a page shows instead of its content when loading the content failed:
 *
 * - 403: the person may not see this page.
 * - 404: the record does not exist; the backend's message says which kind.
 * - anything else: the backend's message, or a generic one.
 */
@Component({
  selector: 'app-load-error',
  imports: [NzAlertModule, NzResultModule],
  templateUrl: './load-error.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class LoadError {
  /** The error from the generated client. */
  readonly error = input.required<unknown>();

  protected readonly status = computed(() => {
    const error = this.error();
    return error instanceof HttpErrorResponse ? error.status : null;
  });
  protected readonly message = computed(() => readProblem(this.error()).message);
}
