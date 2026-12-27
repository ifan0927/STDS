# Layout spec

Values marked (ng-zorro) come from ng-zorro-antd 22.2.1 and are there without any CSS (sizes are its defaults; colours are set by `src/theme.less`, see `color.md`); do not restate them in CSS. Values marked (template) are set in the named template's CSS. Everything is in CSS pixels at a 1280x720 window, the size the screenshots use; the content area is then 1032px wide and a full-width panel's inside is 982px after padding and borders.

## Contents

Shell · Page header · Spacing · Panels · Grid · Filters · Table · Descriptions · Forms · Dialogs and messages (see feedback.md) · States · Composing other layouts · What needs the reviewer

## Shell (`templates/shell/`)

The frame is light: sider and top bar in the surface colour, content on the page background. ng-zorro's dark sider and `nz-header` are not used; the reviewer found the dark navy heavy.

| Part | Value |
|---|---|
| Sider | 200px, `nzTheme="light"`, collapsible to 80px (ng-zorro); right border `1px solid var(--stds-line)` (template). The menu is the default light inline menu. |
| System name | 48px high, 16px/600, the normal text colour, starts 24px from the left like the menu entries; folded: `STDS`, centred (template) |
| Top bar | a plain `<header>` element, not `nz-header` (which is always dark): 48px, padding `0 24px`, background `var(--stds-surface)`, bottom border `1px solid var(--stds-line)` (template) |
| Top bar right | person icon + display name as plain text, then the logout button with `nzType="text"`; 16px apart (`nzGap="middle"`) |
| Content | padding 24px (template), page background (theme) |

- Only the top bar and the selectable list below use theme backgrounds in templates. Keep the top bar plain: no accent colour, no shadow, no gradient.
- Nothing in the top bar is a filled or outlined box: name as text, logout as a text button. Reserve filled buttons for primary actions.
- Do not set `nzTheme="dark"` on the sider or the menu, and do not use `nz-header`.
- Icons in the menu come from `app.config.ts`; register an icon there before using it.

## Page width

The page frame centres the header and body together within the shell's content padding. Use the full available width up to 690px for standalone one-column forms, 1048px for a form with its read-only result beside it (16 + 8), 1200px for lists and other pages by default, or 1440px for workbenches. Keep the same width while loading and when showing errors or permission messages. There is currently no page width for two-column form pages, so ask the owner before building one.

## Page header (`templates/page-frame/`)

| Part | Value |
|---|---|
| Row | `nz-flex`, `space-between`, `nzAlign="center"`, 16px gap; 16px below it (template) |
| `<h1>` | 20px, weight 600, line-height 32px, margin 0 (template). The line-height equals a default button's height, so title and actions share a centre line. |
| Subtitle | `subtitle` input: 14px secondary text beside the title. A fact only: `共 44 筆`, `42/44`. |
| Scope | `pageScope` slot left of the title, for the property select (`appFilterWidth="md"` or an `nz-select` 200px wide) |
| Actions | `pageActions` slot, right. Use an icon, a verb and a noun. |

When users select on the left and act on the right, allow at most one primary button per right-hand panel. On other screens, allow at most one per screen.

ng-zorro's stylesheet gives a bare `h1` no size, only `margin-bottom: .5em`; the browser's 28px applies and the margin pushes centred actions 7px low. That is why the template sets both.

## Spacing

Only these three steps appear between things you lay out.

| Step | Where |
|---|---|
| 24 | content padding; panel padding (ng-zorro card); between two blocks of a page, in both directions (the page frame's body and `app-grid` keep it); form columns' gutter |
| 16 | page header to body; filters to table; between blocks inside a panel (alert, form, descriptions) |
| 8 | between controls of one group: filter controls, buttons in a row, icon and its text |

`nz-flex` gaps: `nzGap="small"` is 8, `"middle"` 16, `"large"` 24. ng-zorro's own internal distances (form item 24px bottom margin, label 8px above its field, table cell padding) stay as they are.

If two neighbouring gaps differ, the bigger one separates less related things. Equal gaps everywhere read as a flat list and are a finding.

## Panels (`templates/panel/`)

- The surface: `nz-card` with `[nzBordered]="false"`, 24px padding, inside a 1px outline in `--stds-line`, rounded with `--stds-radius`, that the panel draws itself.
- Separation between regions is always that one hairline: sider | content, top bar | content, panel | page. Do not add shadows, a second line beside an existing one, or thicker or coloured borders. Inside a panel, ng-zorro's own lighter lines (table rows, `nz-divider`) do the dividing.
- One panel per block of a page. Several panels on a page each get a `title` (16px/500, ng-zorro card head). A page with one panel gives it no title: the page header already says what it is.
- A titled panel may have its own actions at the right of the title (`*appPanelActions`): small link buttons, at most two. When more are needed, use one small default button with a named dropdown menu instead, and put destructive actions last.
- Never a panel in a panel. Group inside a panel with a `nz-divider` or a `nz-descriptions` title instead.
- `width` is for a panel that has the page's column to itself: `full` for tables and descriptions; `form` and `form-wide` make the panel itself only as wide as a form may be (640px or 960px of fields, plus padding and borders). The page frame centres standalone one-column forms. There is currently no page width for two-column form pages, so ask the owner before building one. Inside a grid item, leave `width` at `full`: the item sets the width.
- Panels do not space themselves. What holds them does: the page frame's body stacks blocks 24px apart, and `app-grid` keeps 24px between its items.

## Grid (`templates/grid/`)

For blocks side by side. A row of 24 columns with 24px between items in both directions.

| Split | Spans | Typical use |
|---|---|---|
| Halves | 12 + 12 | two related summaries |
| One third, two thirds | 8 + 16 | a summary beside a wider detail panel |
| Thirds | 8 + 8 + 8 | three parties or three related records |
| One quarter, three quarters | 6 + 18 | a selectable list on the left and the selected record on the right |
| Quarters | 6 + 6 + 6 + 6 | four short summaries |
| Whole row | 24 | rarely needed: a block outside the grid already takes the whole width |

- `span` accepts only 6, 8, 12, 16, 18 and 24. The spans of a row add up to 24; a row that does not fill is a mistake unless the last item is meant to wrap.
- Items of one row are equally tall; the panel inside fills its item. Do not pad a short panel with filler to "balance" it.
- Use 8 + 16 instead of 6 + 18 when the list rows have a second line and the list has filters.
- An item may hold two panels stacked. The template keeps them 24px apart.
- The narrower item goes on the left when it selects what the wider one shows; otherwise order by reading order.
- When the grid itself is narrower than 880px (a small window, or the menu unfolded on one), every item takes a whole row, in source order. So write items in the order they should read top to bottom.
- A full-width table or list goes below or above the grid as its own block, not into a 24-span item.
- One grid per group of related blocks. Do not nest grids; inside a panel use `nz-row`/`nz-col` (forms) or `nz-descriptions` columns.
- A grid is not a dashboard: do not use it to tile statistic cards, and do not split a table's records into a grid of cards.

## Filters (the `listFilters` slot of `templates/list/`)

- One row: `nz-flex nzGap="small" nzWrap="wrap" nzAlign="center"`. It wraps by itself when the window is narrow; never force a second row.
- Widths through `appFilterWidth`: `sm` 160 (select, single date), `md` 240 (search box), `lg` 320 (date range). The selectable list below is the exception to fixed filter widths.
- Every `app-list` with a search field uses `app-list-search` in the `listFilters` slot. It places the 240px field first, followed by the page's filters (selects and dates, then status). The default buttons `搜尋` and `清除` always follow the filters, regardless of their number.
- Up to about five status values: `nz-segmented`. More: `nz-select` with `nzAllowClear` and a placeholder naming the field.
- Every control has an accessible name (`aria-label` or a label), since the row has no visible labels.
- Secondary actions such as 匯出 go to the page header's `pageActions`, not into the filter row.

## Table (`*appListTable` in `app-list` and `app-panel-table`)

| Aspect | Rule |
|---|---|
| Density | `nzSize="middle"` (set by the template): cell padding 12px 8px, single-line row 49px, at least 8 rows visible at 720px height. `small` only for ledgers the reviewer asks to be dense. |
| Layout | Both tables set `nzTableLayout="fixed"`. Use `appListColumns` on the header row and `appColumn` on each `th`. Pages never set `nzWidth` or `width` on columns. |
| Widths | First choose a data type from `templates/list/list-columns.ts` to get its default width. Use `freeText` for addresses, notes and email. Without free text, the last visible column takes the remaining space, even when permissions hide actions. Keep actions left-aligned. |
| Overrides | Only when no default fits, use `[appColumnWidth]` and document the specific reason in a non-blank static `appColumnReason`. If no type describes the data, leave `appColumn` empty and provide both attributes. The remaining space rule still applies. When a third page needs the same override, add a shared type instead. |
| Long text | Use `nzEllipsis` and bind the full value to `[title]` on the cell, including the `name` type. Keep the existing wrapping for `person` on the users list. |
| Numbers | amounts, counts, areas: `nzAlign="right"` on both `th` and `td`. Tabular figures are already on (ng-zorro sets `font-variant: tabular-nums` on `body`). |
| Dates | `formatDate`/`formatDateTime`; never wrap: use the matching date type. |
| Missing | `—` (the format functions return it); for text, write `—` too, never an empty cell where a value is expected. An empty list of things (no roles) stays empty. |
| Status | `nz-tag` with `nzColor`: `success` (in effect), `warning` (waiting for someone, overdue by up to 30 days), `error` (failed, overdue by more than 30 days), `processing` (running), `default` (ended, off). One colour per status value, defined once next to the labels. At most two tags in a row. |
| Sorting | only columns the backend sorts; `nzSortFn`, `nzSortOrder`, `nzSortOrderChange` on `th`. |
| Actions | last column, header `操作`, inside `app-row-actions`. Use default bordered buttons with `nzSize="small"` and no `nzType`. Keep up to three on one line with 8px gaps and the first border aligned with the header text; from the fourth on, a `更多` dropdown (`NzDropdownModule`). Place destructive actions last. Use `nzDanger` only for irreversible actions or those that immediately affect others. Keep reversible deactivation neutral. Show only actions listed in the backend's `allowedActions` or `blockedActions` for that row. Use `app-action-button` with `size="small"` for actions that other records can block (ADR 0035). |
| Empty | `emptyText` says what was looked for: `沒有符合條件的人員`. |
| Pagination | Server-side at the bottom right for `app-list` only. `app-panel-table` shows all rows and scrolls inside the panel beyond 480px, with the header fixed. |

A column squeezed until Chinese text stands one character per line means the column types and available space need checking.

## Selectable list (`templates/selectable-list/`)

- Search and projected filters each fill the list width without `appFilterWidth`. At a 1280px window width the 6-column panel has 190px inside its padding and borders.
- A row is 36px, or 54px when the item has a second line of text. Pages cannot set the height. Keep each line on one line with an ellipsis and show the full text on hover.
- Keep the optional `nz-tag` at the right without shrinking it. Use a short status word and one of the five status colours in `color.md`.
- Only the rows scroll. Keep search and filters above them. At 1280×720, 50 rows must fit without page scrolling in the first titled panel of the grid.
- Pin each group heading to the top of the list on `--stds-surface`. Use `--stds-selected` (primary-100) for the selected row. On opening, reveal that row below the heading without moving the page.

## Descriptions (detail screens)

- `nz-descriptions` inside an `app-panel`; `nzTitle` on the panel, not on the descriptions, unless one panel holds several groups.
- Columns: `[nzColumn]="{ xxl: 3, xl: 2, lg: 2, md: 1, sm: 1, xs: 1 }"` for general records (1280 is `xl`: two columns of about 490px). A short summary above a form: `[nzColumn]="1"`.
- Long values (address, note): `[nzSpan]` equal to the column count so they take a whole row.
- Borderless by default. `nzBordered` with `nzSize="small"` only for ledger-like or contract data that is read across like a table.
- Label wording: nouns without colons (ng-zorro adds the colon).
- Values go through `core/format.ts`; missing values are `—`.
- Record with sections: one panel per section with a `title`, or `nz-tabs` inside one panel when sections are alternatives. A tab holds descriptions or a table directly, not another panel.

## Forms (`templates/form-page/`)

- The owner decided on 2026-12-21 that each standalone form page has one form and one save. All sections share the panel that `app-form-page` provides. A read-only result calculated from the fields may sit in its own titled panel to the right. Use `app-form-section` for each heading (16px, weight 500, 16px below). Form items keep their 24px bottom margin.
- Put fields in `*appFormFields`. The template uses `nz-form` with `nzLayout="vertical"` for labels above fields. Chinese labels vary from two to eight characters, so side labels can misalign or waste width.
- The default width is 640px of fields for up to about eight fields in one column. There is currently no page width for two-column form pages, so ask the owner before building one. For an approved two-column layout, use `[columns]="2"` (960px in all) with `nz-row [nzGutter]="24"` and two `nz-col [nzSpan]="12"` elements. Fields that hold long text take `[nzSpan]="24"`. Use the grid only for fields. Never nest panels.
- Order in a two-column form: read row by row, related fields side by side (起日/迄日, 縣市/區).
- Field size follows content where it matters: an amount or date field need not fill its column, but do not hand-tune widths in pages; put such fields in a 12-column and accept the width.
- Use `nzRequired` on the `nz-form-label` of every field that shows `請填寫…` or `請選擇…` when left empty. Keep the asterisk even when the field is locked. Leave it off read-only text and off fields that are required only when another field is filled in. Mark a field that stays hidden until it applies and must be filled in once shown. Let ng-zorro draw the mark and colon. Hints under a field: `nzExtra`, one sentence.
- Errors: a field's error under that field (`nzErrorTip`); errors not tied to a field in `nz-alert nzType="error" nzShowIcon` above the form, inside the panel. The panel spaces them 16px apart. When a field may show an error, and where its text comes from: `feedback.md`.
- Outcome unknown (the request may or may not have been saved): fields locked, a `nz-alert nzType="warning"` above the form saying what is uncertain and the two ways on; the normal save button hidden.
- Place one button row under the last field, left-aligned with the fields. In the left group (`nz-flex nzGap="small"`), place the primary button `儲存` first, followed by the default button `返回清單`. While saving, disable `儲存` and set `[nzLoading]`.
- The same row uses `nzJustify="space-between"` to place optional `formActions` content such as `刪除` on the right. The page controls visibility and disabled state, including while saving, when read-only and when the outcome is unknown.
- Read-only form (no permission to save): fields disabled, no primary button, the way back stays.

### Action buttons

Hide actions without permission and actions whose opposite applies in the current state.
Keep an action blocked by other records in its usual position with the backend reason
(see `feedback.md`). Use the default size in the right-hand `formActions` slot.
The parent supplies the 8px gap between neighbouring buttons. Keep ng-zorro's
disabled appearance. Reserve `disabled` for in-flight or read-only states controlled
by the page. A backend `reason` takes precedence and keeps the tooltip available.
An incomplete form still allows save.

### Record options

`app-record-select` fills its field. Show the page's required placeholder when
the field is empty and keep the search icon on the right. Place optional page
content on a separate line below `沒有符合的資料` only for a completed search
with no matches. Hide it during loading, on failure and when results exist.
When the tab becomes visible again, immediately repeat the search only if the
dropdown is open. Keep it open and preserve the input and selection. An empty
query requests the first 20 records.

Stack the primary and secondary text on two
left-aligned lines in each option (54px virtual scroll item). Truncate each line
with an ellipsis and expose its full text on hover. Show only the primary text
after selection. When more matches exist, put `僅顯示前 20 筆，請輸入更完整的關鍵字`
below the list, outside the selectable options.

### Repeatable rows

`stds/page-layout` allows `max` only on `app-repeatable-rows` to set the row limit. All other validation restrictions still apply.

- Keep the group label above the list. Leave 8px between rows and 8px between the field and its top-aligned, small bordered `移除` button on the right.
- Show each error directly below its own field in `nzErrorTip`. Each row has its own `nz-form-item` with zero bottom margin. The grid keeps the 8px gap after an error and the outer item keeps its 24px bottom margin.
- Place list-level server errors below all rows and above the actions, with the same 8px gap.
- Left-align the default add button 8px below the last row or list error. Place the limit 8px to its right. Keep both visible at zero rows and at the limit.

## Dialogs and messages

See `feedback.md` for confirmation wording, form errors and how to choose a page, in-panel form, dialog or drawer. Sizes: a confirm is 416px wide and a form dialog 520px (ng-zorro); corners 8px and the dimming behind come from the theme.

## States

| State | Shows |
|---|---|
| Page loading | a panel with a centred spinner (page-frame + view-state) |
| List loading | the table's overlay over the current rows; with no rows yet, the text `載入中`, not the empty text |
| List empty | the table with `emptyText` |
| List failed | the filters stay; an error alert replaces the table |
| Not found | `nz-result` 404 with the backend's title, in a panel |
| Forbidden | `nz-result` 403 |
| Error | `nz-alert` error with the backend's message |

Every screen is shot in each state it can be in. A state that looks broken (text jammed in a corner, a spinner at the left edge, an alert touching the next block) is a finding like any other.

## Composing other layouts

Special layouts are built from the grid, panels and ng-zorro parts inside panels; ask before inventing a new template for a one-off.

- List on the left, record on the right: `app-grid` with spans 6 and 18, one panel in each. Store the selected property, room and tab in the URL so reload and Back restore the corresponding selection.
- Sections of one read-only record: several titled panels, stacked or in a grid; `nz-tabs` inside one panel when the sections are alternatives.
- Totals of a ledger: a summary row at the end of the table, right-aligned like the column, not statistic cards above it.
- For the detail rows of one record, put `app-panel-table` inside a titled `app-panel`. Use the column rules above and supply `emptyText`. The panel may have one small link button in `*appPanelActions`. The table has no pagination or URL state.
- Tables that take amounts or meter readings may hold number inputs. Align them right and show each error below its input.
- Steps, other in-cell editing, rich text and uploads are out of scope for now.

## What needs the reviewer

These cannot be done inside the rules; raise them instead of approximating:

- A dark or coloured frame, a different or second accent, a dark mode, another font or font size scale.
- Tighter or looser table rows than `middle`/`small`, except for the selectable list on the left described above.
- Anything that needs `::ng-deep` or a selector on `.ant-*`.
