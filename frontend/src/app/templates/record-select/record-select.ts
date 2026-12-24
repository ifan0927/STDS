import {
  ChangeDetectionStrategy,
  Component,
  computed,
  DOCUMENT,
  inject,
  input,
  signal,
  viewChild,
} from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import {
  ControlValueAccessor,
  FormControl,
  NG_VALUE_ACCESSOR,
  ReactiveFormsModule,
} from '@angular/forms';
import { NzSelectComponent, NzSelectModule } from 'ng-zorro-antd/select';
import { catchError, EMPTY, fromEvent, Observable, of, Subject, switchMap, timer } from 'rxjs';

export interface RecordOption {
  id: string;
  primary: string;
  secondary: string;
}

export interface RecordResults {
  items: readonly RecordOption[];
  hasMore: boolean;
}

export type RecordSearch = (query: string, limit: number) => Observable<RecordResults>;

const limit = 20;
const empty: RecordResults = { items: [], hasMore: false };

/** Bind a nullable ID control. Supply the matching current option when editing. */
@Component({
  selector: 'app-record-select',
  imports: [ReactiveFormsModule, NzSelectModule],
  providers: [{ provide: NG_VALUE_ACCESSOR, useExisting: RecordSelect, multi: true }],
  templateUrl: './record-select.html',
  styleUrl: './record-select.css',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class RecordSelect implements ControlValueAccessor {
  readonly fieldId = input.required<string>();
  readonly placeholder = input.required<string>();
  readonly search = input.required<RecordSearch>();
  readonly current = input<RecordOption | null>(null);
  readonly allowClear = input(false);

  private readonly select = viewChild.required(NzSelectComponent);
  private readonly requests = new Subject<{ query: string; delay: boolean } | null>();
  private readonly selected = signal<RecordOption | undefined>(undefined);
  private readonly id = signal<string | null>(null);
  private query: string | null = null;
  private change: (value: string | null) => void = () => undefined;
  protected touched: () => void = () => undefined;
  protected readonly control = new FormControl<string | null>(null);
  protected readonly results = signal(empty);
  protected readonly state = signal<'loading' | 'failed' | 'done'>('done');
  protected readonly hidden = computed(() => {
    const id = this.id();
    if (this.results().items.some((item) => item.id === id)) return undefined;
    return [this.selected(), this.current()].find((item) => item?.id === id);
  });

  constructor() {
    this.control.valueChanges.pipe(takeUntilDestroyed()).subscribe((id) => {
      this.id.set(id);
      this.selected.set(this.results().items.find((item) => item.id === id));
      this.change(id);
    });

    const doc = inject(DOCUMENT);
    fromEvent(doc, 'visibilitychange')
      .pipe(takeUntilDestroyed())
      .subscribe(() => {
        if (doc.visibilityState === 'visible' && this.query !== null) {
          this.requests.next({ query: this.query, delay: false });
        }
      });

    this.requests
      .pipe(
        // Cancel the previous request immediately, even during the typing delay.
        switchMap((request) => {
          if (!request) return EMPTY;
          this.results.set(empty);
          this.state.set('loading');
          return (request.delay ? timer(300) : of(0)).pipe(
            switchMap(() => this.search()(request.query, limit)),
            catchError(() => of(null)),
          );
        }),
        takeUntilDestroyed(),
      )
      .subscribe((result) => {
        this.state.set(result ? 'done' : 'failed');
        if (result) {
          const items = result.items.slice(0, limit);
          const match = items.find((item) => item.id === this.id());
          if (match) this.selected.set(match);
          this.results.set({ items, hasMore: result.hasMore || result.items.length > limit });
        }
      });
  }

  writeValue(id: string | null): void {
    if (id !== this.id()) this.selected.set(undefined);
    this.id.set(id);
    this.control.setValue(id, { emitEvent: false });
  }

  registerOnChange(change: (value: string | null) => void): void {
    this.change = change;
  }

  registerOnTouched(touched: () => void): void {
    this.touched = touched;
  }

  setDisabledState(disabled: boolean): void {
    if (disabled) {
      this.open(false);
      this.control.disable({ emitEvent: false });
    } else {
      this.control.enable({ emitEvent: false });
    }
  }

  focus(): void {
    this.select().focus();
  }

  protected open(open: boolean): void {
    this.query = open ? '' : null;
    this.requests.next(open ? { query: '', delay: false } : null);
  }

  protected type(query: string): void {
    // nz-select also emits an empty query when opening and closing.
    if (this.query === null || query === this.query) return;
    this.query = query;
    this.requests.next({ query, delay: true });
  }

  protected clear(event: KeyboardEvent): void {
    if (event.key !== 'Backspace' && event.key !== 'Delete') return;
    if (this.control.disabled || !this.allowClear() || event.isComposing) return;
    if (event.target instanceof HTMLInputElement && !event.target.value && this.id() !== null) {
      event.preventDefault();
      this.control.setValue(null);
    }
  }
}
