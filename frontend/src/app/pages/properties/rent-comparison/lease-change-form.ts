import { HttpErrorResponse } from '@angular/common/http';
import { computed, Directive, inject, signal } from '@angular/core';
import { takeUntilDestroyed, toObservable } from '@angular/core/rxjs-interop';
import { FormGroup } from '@angular/forms';
import { ActivatedRoute, Router } from '@angular/router';
import { NzMessageService } from 'ng-zorro-antd/message';
import { EMPTY, Observable, catchError, map, of, startWith, switchMap, tap, timer } from 'rxjs';
import { LeasingService } from '../../../api/generated/client';
import type { LeaseDetails, LeasePreview } from '../../../api/generated/client/model';
import { GetLeaseParams } from '../../../api/generated/zod/leasing/leasing.zod';
import { FormSubmission, setEditable } from '../../../core/form-submission';
import { IdempotentSubmission } from '../../../core/idempotency-key';
import { checkedPathParam } from '../../../core/path-param';
import { readProblem, showProblemOnForm } from '../../../core/problem';
import { errorState, ViewState } from '../../../core/view-state';

const missing = '找不到租約';
const back = '返回工作台';
const leave = '內容尚未儲存，仍要離開此頁面嗎？';
const uncertain = '無法確認這筆是否已儲存，仍要離開此頁面嗎？';
const description = '租約可能已變更，請以相同內容重新送出，或回到工作台確認。';

type SaveBody<F extends FormGroup> = ReturnType<F['getRawValue']> & { previewToken: string };

@Directive({ host: { '(window:beforeunload)': 'beforeUnload($event)' } })
export abstract class LeaseChangeForm<F extends FormGroup> {
  protected abstract createForm(): F;
  abstract readonly checks: { reset(): void; canSubmit(): boolean };
  protected abstract defaults(lease: LeaseDetails): void;
  protected abstract previewChange(id: string): Observable<LeasePreview>;
  protected abstract submitChange(
    id: string,
    body: SaveBody<F>,
    key: string,
  ): Observable<LeasePreview>;
  protected abstract savedMessage(): string;
  protected abstract unknownHeading(): string;

  readonly form = this.createForm();
  private readonly route = inject(ActivatedRoute);
  private readonly router = inject(Router);
  protected readonly api = inject(LeasingService);
  private readonly messages = inject(NzMessageService);
  private readonly param = checkedPathParam('id', GetLeaseParams.shape.id);
  readonly state = signal<ViewState>({ kind: 'loading' });
  readonly lease = signal<LeaseDetails | undefined>(undefined);
  readonly subtitle = computed(() => {
    const data = this.lease();
    return data
      ? [data.room.propertyDisplayName, data.room.number, data.tenant.name].join(' ')
      : '';
  });
  readonly returnTo = computed(() => ({
    label: back,
    query: {
      ...this.route.snapshot.queryParams,
      room: this.lease()!.room.id,
      lease: this.lease()!.id,
      tab: 'lease',
    },
  }));
  protected readonly preview = signal<LeasePreview | undefined>(undefined);
  readonly loading = signal(false);
  readonly failure = signal('');
  private expired = false;
  private readonly request = new IdempotentSubmission(null, (body: SaveBody<F>, key) =>
    this.submitChange(this.lease()!.id, body, key).pipe(
      tap({
        error: (error: unknown) => {
          this.expired = error instanceof HttpErrorResponse && error.status === 401;
        },
      }),
    ),
  );
  readonly submission = new FormSubmission({
    record: this.param,
    canSave: computed(() => this.state().kind === 'ready'),
    form: this.form,
    idempotent: this.request,
    applyEditable: (editable) => setEditable(this.form, editable),
  });
  readonly recovery = {
    heading: this.unknownHeading(),
    description,
    saved: () => {
      this.form.markAsPristine();
      this.messages.success(this.savedMessage());
      void this.router.navigate(['/workbench'], { queryParams: this.returnTo().query });
    },
  };

  protected prepare(lease: LeaseDetails) {
    return of(lease);
  }

  constructor() {
    if (this.route.snapshot.data['forbidden']) {
      this.state.set({ kind: 'forbidden' });
      return;
    }
    toObservable(this.param)
      .pipe(
        switchMap((param) => {
          this.preview.set(undefined);
          this.lease.set(undefined);
          if (param.status !== 'valid') {
            this.state.set({ kind: 'notFound', title: missing });
            return EMPTY;
          }
          this.state.set({ kind: 'loading' });
          return this.api.getLease(param.value).pipe(
            switchMap((lease) => this.prepare(lease)),
            switchMap((lease) => {
              this.lease.set(lease);
              this.checks.reset();
              this.defaults(lease);
              this.state.set({ kind: 'ready' });
              return this.form.valueChanges.pipe(
                startWith(null),
                switchMap(() => this.compare()),
              );
            }),
            catchError((error) => {
              this.state.set(errorState(error));
              return EMPTY;
            }),
          );
        }),
        takeUntilDestroyed(),
      )
      .subscribe();
  }

  protected readonly refreshOnError: boolean = false;
  protected acceptPreview(): boolean {
    return true;
  }

  protected showError(error: unknown) {
    const problem = readProblem(error);
    showProblemOnForm(this.form, problem);
    if (!problem.fieldErrors.length) this.failure.set(problem.message);
  }

  protected clearServerErrors(onlySelf: boolean) {
    const form: FormGroup = this.form;
    for (const field of Object.values(form.controls)) {
      if (field.hasError('server')) field.updateValueAndValidity({ onlySelf, emitEvent: false });
    }
  }

  protected canPreview() {
    this.clearServerErrors(true);
    return this.checks.canSubmit();
  }

  private compare() {
    if (this.form.disabled || this.expired) return EMPTY;
    this.preview.set(undefined);
    this.failure.set('');
    this.loading.set(this.canPreview());
    if (!this.loading()) return EMPTY;
    const lease = this.lease()!;
    return timer(300).pipe(
      switchMap(() => this.previewChange(lease.id)),
      map((result) => ({ result, error: undefined })),
      catchError((error: unknown) => {
        if (!this.refreshOnError || (error instanceof HttpErrorResponse && error.status === 401))
          throw error;
        return of({ result: undefined, error });
      }),
      switchMap((preview) =>
        this.api.getLease(lease.id).pipe(map((current) => ({ current, ...preview }))),
      ),
      tap(({ current, result, error }) => {
        this.lease.set(current);
        this.loading.set(false);
        if (error) throw error;
        if (this.acceptPreview()) this.preview.set(result);
      }),
      catchError((error) => {
        this.expired = error instanceof HttpErrorResponse && error.status === 401;
        this.showError(error);
        this.loading.set(false);
        return EMPTY;
      }),
    );
  }

  save() {
    const preview = this.preview();
    if (!preview || this.form.invalid) return;
    const body = { ...this.form.getRawValue(), previewToken: preview.previewToken };
    this.submission.send(() => this.request.submit(body), this.recovery.saved);
  }

  canLeave(url: string) {
    if (url.startsWith('/login')) return true;
    if (this.submission.outcomeUnknown()) return window.confirm(uncertain);
    return !this.form.dirty || window.confirm(leave);
  }

  beforeUnload(event: BeforeUnloadEvent) {
    if (this.submission.outcomeUnknown()) event.preventDefault();
  }
}
