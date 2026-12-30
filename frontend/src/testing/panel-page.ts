import { HttpErrorResponse, HttpHeaders } from '@angular/common/http';
import { Component, inject, signal } from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { FormControl, FormGroup, ReactiveFormsModule } from '@angular/forms';
import { ActivatedRoute } from '@angular/router';
import { NzFormModule } from 'ng-zorro-antd/form';
import { NzInputModule } from 'ng-zorro-antd/input';
import { Subject } from 'rxjs';

import { setEditable } from '../app/core/form-submission';
import { IdempotentSubmission } from '../app/core/idempotency-key';
import { serverErrors } from '../app/core/problem';
import { FormFields } from '../app/templates/form-page/form-page-frame';
import { Panel } from '../app/templates/panel/panel';
import { PanelForm } from '../app/templates/panel-form/panel-form';
import { PanelSubmission } from '../app/templates/panel-form/panel-submission';

export function failure(status: number, field = false, refused = false) {
  const title = field ? '備註過長' : '無法處理要求';
  return new HttpErrorResponse({
    status,
    headers: new HttpHeaders({ 'Content-Type': 'application/problem+json' }),
    error: {
      type: 'about:blank',
      title,
      status,
      code: 'test.failure',
      ...(refused && { operationRefused: true }),
      ...(field && { errors: [{ field: 'note', code: 'test.invalid', message: title }] }),
    },
  });
}

@Component({
  imports: [Panel, PanelForm, FormFields, ReactiveFormsModule, NzFormModule, NzInputModule],
  template: `
    <app-panel width="form" title="新增備註">
      <app-panel-form [panel]="panel" [saveLabel]="label()" (save)="save()">
        <nz-form-item *appFormFields>
          <nz-form-label nzFor="note">備註</nz-form-label>
          <nz-form-control [nzErrorTip]="tip">
            <input nz-input id="note" formControlName="note" />
          </nz-form-control>
        </nz-form-item>
      </app-panel-form>
    </app-panel>
    <ng-template #tip let-control>{{ serverErrors(control).join('，') }}</ng-template>
  `,
})
export class PanelPage {
  readonly label = signal('確認新增 $17,250');
  readonly serverErrors = serverErrors;
  readonly canSave = signal(true);
  readonly record = toSignal(inject(ActivatedRoute).queryParams, { requireSync: true });
  readonly form = new FormGroup({ note: new FormControl('', { nonNullable: true }) });
  readonly attempts: { body: string; key: string; answer: Subject<string> }[] = [];
  readonly reads: Subject<string | void>[] = [];
  readonly creation = new IdempotentSubmission(
    { name: '新增備註', listName: '備註', list: '/panel-form-test' },
    (body: string, key) => {
      const answer = new Subject<string>();
      this.attempts.push({ body, key, answer });
      return answer;
    },
  );
  saved?: string;
  readonly panel = new PanelSubmission({
    form: this.form,
    canSave: this.canSave,
    record: this.record,
    applyEditable: (editable) => setEditable(this.form, editable),
    idempotent: this.creation,
    saved: (result: string) => (this.saved = result),
    reloaded: (note) => {
      if (typeof note === 'string') this.form.patchValue({ note });
    },
    reload: () => {
      const read = new Subject<string | void>();
      this.reads.push(read);
      if (this.record()['failure'] === 'reload-error') read.error(failure(500));
      return read;
    },
  });

  save(): void {
    this.panel.submission.send(
      () => this.creation.submit(this.form.getRawValue().note),
      this.panel.options.saved,
    );
    switch (this.record()['failure']) {
      case 'field':
        this.attempts[0].answer.error(failure(422, true));
        break;
      case 'form':
        this.attempts[0].answer.error(failure(409));
        break;
      case 'reloading':
      case 'reload-error':
      case 'unknown':
        this.attempts[0].answer.error(failure(500));
        break;
    }
  }
}
