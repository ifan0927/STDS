import { ChangeDetectionStrategy, Component, input, output } from '@angular/core';
import { NzButtonModule, NzButtonSize } from 'ng-zorro-antd/button';
import { NzTooltipModule } from 'ng-zorro-antd/tooltip';

let nextId = 0;

/**
 * Place in app-row-actions (size="small") or formActions. The page shows
 * the action only if listed by the backend and passes its blocking reason.
 * Listen to (activate) for the enabled button's action.
 */
@Component({
  selector: 'app-action-button',
  imports: [NzButtonModule, NzTooltipModule],
  templateUrl: './action-button.html',
  styles: ':host, [role="button"] { display: inline-flex; }',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class ActionButton {
  readonly text = input.required<string>();
  readonly danger = input(false);
  readonly size = input<NzButtonSize>('default');
  readonly reason = input<string | null>();
  readonly activate = output();

  protected readonly reasonId = `action-reason-${nextId++}`;

  protected block(event: Event): void {
    event.preventDefault();
    event.stopPropagation();
  }
}
