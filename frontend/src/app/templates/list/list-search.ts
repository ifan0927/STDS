import { ChangeDetectionStrategy, Component, input, output } from '@angular/core';
import { NzButtonModule } from 'ng-zorro-antd/button';
import { NzFlexModule } from 'ng-zorro-antd/flex';
import { NzInputModule } from 'ng-zorro-antd/input';

import { common } from '../../core/shared-text';
import { FilterWidth } from './filter-width';

/**
 * Enter and `搜尋` emit trimmed text through `searched`. `清除` empties the
 * field, including unsubmitted text, and emits `cleared`. The page supplies
 * its filters, resets the conditions and owns the URL. This template never
 * reads or writes the URL.
 */
@Component({
  selector: 'app-list-search',
  imports: [FilterWidth, NzButtonModule, NzFlexModule, NzInputModule],
  template: `
    <div nz-flex nzGap="small" nzWrap="wrap" nzAlign="center">
      <input
        #field
        nz-input
        appFilterWidth="md"
        type="search"
        [attr.aria-label]="common.search + placeholder()"
        [placeholder]="placeholder()"
        [value]="value()"
        [attr.maxlength]="searchMaxLength()"
        (keyup.enter)="searched.emit(field.value.trim())"
      />
      <ng-content />
      <button nz-button type="button" (click)="searched.emit(field.value.trim())">
        {{ common.search }}
      </button>
      <button nz-button type="button" (click)="clear(field)">{{ common.clear }}</button>
    </div>
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class ListSearch {
  readonly placeholder = input.required<string>();
  readonly value = input.required<string>();
  readonly searchMaxLength = input.required<number>();
  readonly searched = output<string>();
  readonly cleared = output<void>();

  protected readonly common = common;

  protected clear(field: HTMLInputElement): void {
    // The applied value may already be empty while the field has an unsubmitted draft.
    field.value = '';
    this.cleared.emit();
  }
}
