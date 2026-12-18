import { ChangeDetectionStrategy, Component, input } from '@angular/core';
import { NzFlexModule } from 'ng-zorro-antd/flex';
import { NzTypographyModule } from 'ng-zorro-antd/typography';

import { ViewState } from '../../core/view-state';
import { ViewStateDisplay } from '../view-state/view-state';

/**
 * The outer frame of every page after login: a header with the title (the
 * page's only `<h1>`), then the page's body.
 *
 * Slots, by attribute on the projected element:
 *
 * - `pageScope`: left of the title, for what the page covers (e.g. which
 *   property); no page uses it yet.
 * - `pageActions`: right of the header, for the page's primary actions.
 * - anything else: the body.
 *
 * While `state` is not ready the frame shows it in place of the body, and
 * the header stays. The body is still created with the page, only not
 * shown: Angular creates projected content whether or not it is displayed.
 * So a binding in the body must not assume the data has loaded; guard it,
 * e.g. `@if (person.hasValue()) { ... }`.
 */
@Component({
  selector: 'app-page-frame',
  imports: [NzFlexModule, NzTypographyModule, ViewStateDisplay],
  templateUrl: './page-frame.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class PageFrame {
  readonly title = input.required<string>();
  /** Shown beside the title, outside the `<h1>`; e.g. a count such as `(42/44)`. */
  readonly subtitle = input<string>();
  readonly state = input<ViewState>({ kind: 'ready' });
}
