import { NgTemplateOutlet } from '@angular/common';
import {
  afterNextRender,
  ChangeDetectionStrategy,
  ChangeDetectorRef,
  Component,
  contentChild,
  effect,
  ElementRef,
  inject,
  Injector,
  input,
  output,
  TemplateRef,
  viewChild,
  viewChildren,
} from '@angular/core';
import { NzButtonModule } from 'ng-zorro-antd/button';
import { NzFormModule } from 'ng-zorro-antd/form';
import { NzTypographyModule } from 'ng-zorro-antd/typography';

import { serverErrors } from '../../core/problem';
import { RowList } from '../../core/row-list';
import { common } from '../../core/shared-text';
import { FieldErrors } from '../field-errors/field-errors';

/** Supply an ng-template with let-row and bind the field to [formControl]="row". */
@Component({
  selector: 'app-repeatable-rows',
  imports: [FieldErrors, NgTemplateOutlet, NzButtonModule, NzFormModule, NzTypographyModule],
  templateUrl: './repeatable-rows.html',
  styleUrl: './repeatable-rows.css',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class RepeatableRows<T> {
  readonly rows = input.required<RowList<T>>();
  readonly showRequired = input(false);
  readonly label = input.required<string>();
  readonly addText = input.required<string>();
  readonly max = input.required<number>();
  readonly rowBlur = output<number>();

  protected readonly common = common;
  protected readonly serverErrors = serverErrors;
  protected readonly field = contentChild.required(TemplateRef);
  private readonly fields = viewChildren<unknown, ElementRef<HTMLElement>>('fieldHost', {
    read: ElementRef,
  });
  private readonly addButton = viewChild.required<unknown, ElementRef<HTMLButtonElement>>(
    'addButton',
    { read: ElementRef },
  );
  private readonly injector = inject(Injector);
  private readonly changeDetector = inject(ChangeDetectorRef);

  constructor() {
    effect((cleanup) => {
      const subscription = this.rows().events.subscribe(() => this.changeDetector.markForCheck());
      cleanup(() => subscription.unsubscribe());
    });
  }

  focus(index: number): void {
    const field = this.fields()[index];
    field?.nativeElement
      .querySelector<HTMLElement>(
        'input:not([disabled]), textarea:not([disabled]), select:not([disabled]), [tabindex="0"]',
      )
      ?.focus();
  }

  protected add(): void {
    const rows = this.rows();
    if (rows.disabled || rows.length >= this.max()) {
      return;
    }
    rows.push(rows.createRow());
    rows.markAsDirty();
    this.focusAfterRender(rows.length - 1);
  }

  protected remove(index: number): void {
    const rows = this.rows();
    if (rows.disabled) {
      return;
    }
    rows.removeAt(index);
    rows.markAsDirty();
    this.focusAfterRender(index);
  }

  private focusAfterRender(index: number): void {
    afterNextRender(
      () => {
        if (index < this.rows().length) {
          this.focus(index);
        } else {
          this.addButton().nativeElement.focus();
        }
      },
      { injector: this.injector },
    );
  }
}
