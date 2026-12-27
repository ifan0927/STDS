import { CreateReminderAlert } from '../create-reminder/create-reminder-alert';
import { NgTemplateOutlet } from '@angular/common';
import { ChangeDetectionStrategy, Component, computed, contentChild, input } from '@angular/core';
import { NzFlexModule } from 'ng-zorro-antd/flex';
import { NzTypographyModule } from 'ng-zorro-antd/typography';

import { ViewState } from '../../core/view-state';
import { Panel } from '../panel/panel';
import { ViewStateDisplay } from '../view-state/view-state';
import { PageBody } from './page-body';

const pageWidths = { form: 690, formWithResult: 1048, list: 1200, workbench: 1440 };

/**
 * The outer frame of every page after login: a header with the title (the
 * page's only `<h1>`), then the page's body.
 *
 * - `pageScope` (attribute on a projected element): left of the title, for
 *   what the page covers (e.g. which property); no page uses it yet.
 * - `pageActions` (attribute on a projected element): right of the header,
 *   for the page's primary actions.
 * - `*appPageBody` (PageBody): the body, required.
 *
 * While `state` is not ready the frame shows it in place of the body, and
 * the header stays. The body is created only when the state is ready, and
 * destroyed when it no longer is: nothing in it runs (no binding, no
 * request of a child component) while the frame shows a state instead.
 */
@Component({
  selector: 'app-page-frame',
  imports: [
    CreateReminderAlert,
    NgTemplateOutlet,
    NzFlexModule,
    NzTypographyModule,
    Panel,
    ViewStateDisplay,
  ],
  templateUrl: './page-frame.html',
  styleUrl: './page-frame.css',
  host: { '[style.max-width.px]': 'maxWidth()' },
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class PageFrame {
  /** The same limit applies to the header, the body and every fallback state. */
  readonly width = input<keyof typeof pageWidths>('list');
  protected readonly maxWidth = computed(() => pageWidths[this.width()]);

  readonly title = input.required<string>();
  /** Shown beside the title, outside the `<h1>`; e.g. a count such as `(42/44)`. */
  readonly subtitle = input<string>();
  readonly state = input<ViewState>({ kind: 'ready' });

  protected readonly body = contentChild.required(PageBody);
}
