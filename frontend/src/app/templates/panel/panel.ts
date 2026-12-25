import { ChangeDetectionStrategy, Component, contentChild, input } from '@angular/core';
import { NzCardModule } from 'ng-zorro-antd/card';

import { PanelActions } from './panel-actions';

/** How wide a panel's content may grow; see panel.css. */
export type PanelWidth = 'full' | 'form' | 'form-wide';

/**
 * The white surface a page's content sits on: every block of a page's body
 * is inside one panel, never straight on the grey background, and never a
 * panel inside a panel.
 *
 * - `title`: the block's heading, when a page has several panels.
 * - `*appPanelActions` (PanelActions): the block's own actions, right of
 *   the title.
 * - `width`: `full` (tables, descriptions), `form` (one column of fields,
 *   640px) or `form-wide` (two columns, 960px). These limits include room
 *   for padding and borders around the fields. The page frame centres
 *   the page as a whole.
 *
 * Blocks directly inside a panel (alerts, a form, descriptions) are spaced
 * 16px apart by the panel. Panels are spaced 24px apart by what holds them:
 * the page frame's body, or an app-grid.
 */
@Component({
  selector: 'app-panel',
  imports: [NzCardModule],
  templateUrl: './panel.html',
  styleUrl: './panel.css',
  host: { '[class]': 'width()' },
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class Panel {
  readonly title = input<string>();
  readonly width = input<PanelWidth>('full');

  protected readonly actions = contentChild(PanelActions);
}
