import {
  afterNextRender,
  ChangeDetectionStrategy,
  Component,
  ElementRef,
  inject,
  Injector,
  input,
  OnChanges,
  OnDestroy,
  output,
  Renderer2,
  SimpleChanges,
  viewChild,
} from '@angular/core';
import { NzButtonModule, NzButtonSize } from 'ng-zorro-antd/button';
import { NzTooltipDirective, NzTooltipModule } from 'ng-zorro-antd/tooltip';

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
export class ActionButton implements OnChanges, OnDestroy {
  readonly text = input.required<string>();
  readonly danger = input(false);
  readonly size = input<NzButtonSize>('default');
  readonly reason = input<string | null>();
  readonly disabled = input(false);
  readonly activate = output();

  protected readonly reasonId = `action-reason-${nextId++}`;

  private readonly control = viewChild('control', { read: ElementRef<HTMLElement> });
  private readonly injector = inject(Injector);
  private readonly renderer = inject(Renderer2);
  private unlisten?: VoidFunction;

  ngOnChanges(changes: SimpleChanges): void {
    const reason = changes['reason'];
    if (!reason || !!reason.previousValue === !!reason.currentValue) return;

    this.unlisten?.();
    if (this.control()?.nativeElement.matches(':focus')) {
      afterNextRender(() => this.control()?.nativeElement.focus(), { injector: this.injector });
    }
  }

  ngOnDestroy(): void {
    this.unlisten?.();
  }

  protected watchEscape(visible: boolean, tip: NzTooltipDirective): void {
    this.unlisten?.();
    this.unlisten = undefined;
    if (!visible) return;

    // Hover can open the tooltip while focus remains elsewhere in a dialog.
    this.unlisten = this.renderer.listen(
      'document',
      'keydown',
      (event: KeyboardEvent) => {
        if (event.key !== 'Escape') return;
        this.block(event);
        tip.hide();
      },
      { capture: true },
    );
  }

  protected block(event: Event): void {
    event.preventDefault();
    event.stopPropagation();
  }
}
