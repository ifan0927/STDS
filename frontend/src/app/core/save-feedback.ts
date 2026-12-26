import {
  afterNextRender,
  afterRenderEffect,
  ElementRef,
  inject,
  Injector,
  Signal,
  signal,
} from '@angular/core';

import { formAlerts } from './problem';

/** Run in each form frame, once per failed submission, after its tips have rendered. */
export function saveFeedback(
  submission: Signal<{ formErrors: Signal<string[]> }>,
  dialogOpened?: Signal<boolean>,
) {
  const host = inject<ElementRef<HTMLElement>>(ElementRef).nativeElement;
  const injector = inject(Injector);
  const alerts = signal<string[]>([]);

  afterRenderEffect(() => {
    const messages = submission().formErrors();
    if (!messages.length) {
      alerts.set([]);
      return;
    }

    // nzErrorTip also covers groups without an input. Row lists render their own alerts.
    const tips = Array.from(host.querySelectorAll<HTMLElement>('form [role="alert"]')).filter(
      (tip) => tip.textContent.trim() && !tip.closest('.ant-form-validate_animation-leave'),
    );
    const shown = new Set<string>();
    for (const tip of tips) {
      const lines = tip.querySelectorAll('app-field-errors > div');
      if (lines.length) {
        lines.forEach((line) => shown.add(line.textContent));
      } else {
        shown.add(tip.textContent);
      }
    }
    alerts.set(formAlerts(messages, shown));
    // The modal schedules initial focus at the end of its opening animation.
    // Show errors immediately, but let that focus run before revealing a field.
    if (tips.length && dialogOpened && !dialogOpened()) return;

    // Wait for the final alert layout before positioning the viewport.
    afterNextRender(
      () => {
        if (submission().formErrors() !== messages) return;
        const first = tips[0];
        if (!first) {
          host.querySelector('nz-alert')?.scrollIntoView?.({ block: 'center' });
          return;
        }
        // The select's internal NgModel applies its disabled state in a microtask.
        queueMicrotask(() => {
          if (first.isConnected && submission().formErrors() === messages) reveal(first);
        });
      },
      { injector },
    );
  });

  return alerts.asReadonly();
}

function reveal(first: HTMLElement): void {
  const control = first
    .closest('nz-form-control')
    ?.querySelector<HTMLElement>(
      'input:enabled:not([type=hidden]), textarea:enabled, select:enabled',
    );
  control?.focus({ preventScroll: true });
  first.scrollIntoView?.({ block: 'center' });
}
