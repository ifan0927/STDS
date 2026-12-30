# Templates and how pages use them

All paths are under `frontend/src/app/`. Each template's doc comment is the authority; this file shows the usage and the reasons that are easy to get wrong. Examples use `@if`/`@for`, `input()`, signals and standalone imports, as the code base does.

| Template | Selector | Gives |
|---|---|---|
| `templates/shell/` | `app-shell` | sider, header, content padding |
| `templates/page-frame/` | `app-page-frame`, `*appPageBody` | page header, and the state in place of the body |
| `templates/panel/` | `app-panel`, `*appPanelActions` | the surface, its width, its title and actions, 16px between blocks |
| `templates/record-select/` | `app-record-select` | search for and pick one record in a form |
| `templates/repeatable-rows/` | `app-repeatable-rows` | add and remove fields in a form list |
| `templates/field-errors/` | `app-field-errors` | contract hint and backend messages for one control inside `nzErrorTip` |
| `templates/panel-form/` | `app-panel-form`, `PanelSubmission` | short create form inside an existing panel |
| `templates/form-page/` | `app-form-page`, `*appFormFields`, `[formActions]`, `app-form-section` | form panel, alerts, section headings and buttons |
| `templates/grid/` | `app-grid`, `app-grid-item` | blocks side by side, 24px apart, equal height |
| `templates/list/` | `app-list`, `app-list-search`, `*appListTable`, `appFilterWidth`, `app-row-actions` | filters + server-paged table in a panel |
| `templates/selectable-list/` | `app-selectable-list` | pick one record in a left-hand panel |
| `templates/panel-table/` | `app-panel-table`, `*appListTable` | all detail rows of one record inside a panel |
| `templates/view-state/` | `app-view-state` | loading, not found, forbidden, error |
| `templates/action-button/` | `app-action-button` | action with an optional blocking reason |
| `templates/confirm-dialog/` | none: the `ConfirmDialog` service | the question before a row or record action, then its request and its message |
| `templates/dialog-form/` | `app-dialog-form`, and the `DialogForm` service | a small form in a dialog: alert area, loading state, footer, closing |

Import `pageNames` and `common` from `core/shared-text.ts` as needed. Expose them to HTML with `protected readonly pageNames = pageNames;` and `protected readonly common = common;`.

## Page frame

```html
<app-page-frame [title]="pageNames.users" [subtitle]="countText()" [state]="state()">
  <a pageActions nz-button nzType="primary" routerLink="/users/new">
    <nz-icon nzType="plus" />
    {{ pageNames.createUser }}
  </a>
  <ng-container *appPageBody>
    <!-- templates only: app-list, app-panel -->
  </ng-container>
</app-page-frame>
```

- The frame centres the header, body and state panels together. Set `width="form"` for a standalone one-column form (690px), `width="formWithResult"` for a form with its read-only result beside it (1048px, 16 + 8), or `width="workbench"` for a workbench (1440px). The default is `width="list"` (1200px). Each limit applies only when enough space is available.
- `title` is the page's only `<h1>`. `subtitle` is a count or scope. Build a sentence that includes a count in a named function at the top of the page file.
- `state` comes from `viewStateFor(...)` in `core/view-state.ts`; while it is not `ready` the frame shows it in a panel and the body does not exist.
- Two or more actions: wrap them in one element so they project together: `<div pageActions nz-flex nzGap="small">…</div>`.
- The body's direct children are templates: `app-list`, `app-panel`, `app-grid`, `app-form-page`. The frame stacks them 24px apart. Text, alerts and descriptions go inside an `app-panel`.

## Panel

```html
<app-panel title="基本資料">
  <nz-descriptions [nzColumn]="{ xxl: 3, xl: 2, lg: 2, md: 1, sm: 1, xs: 1 }">
    <nz-descriptions-item nzTitle="承租人">{{ lease().tenantName }}</nz-descriptions-item>
    <nz-descriptions-item nzTitle="月租金">{{ formatMoney(lease().rent) }}</nz-descriptions-item>
    <nz-descriptions-item nzTitle="地址" [nzSpan]="2">{{ lease().address }}</nz-descriptions-item>
  </nz-descriptions>
</app-panel>
<app-panel title="繳款紀錄">…</app-panel>
```

- Inputs: `title?: string`, `width: 'full' | 'form' | 'form-wide'` (default `full`). `form` and `form-wide` limit the panel itself to 690px and 1010px respectively. The page frame centres standalone one-column forms. There is currently no page width for two-column form pages, so ask the owner before building one.
- Panels are spaced by what holds them (the page frame's body, or a grid); a page adds nothing between them.
- Actions of one panel, right of its title:

```html
<app-panel title="租約 A-1024">
  <ng-container *appPanelActions>
    <a nz-button nzType="link" nzSize="small" [routerLink]="['/leases', lease().id, 'edit']">{{ common.edit }}</a>
  </ng-container>
  <nz-descriptions [nzColumn]="2">…</nz-descriptions>
</app-panel>
```
- For more than two actions, use one small default button to open a named dropdown menu. Put destructive actions last.

```html
<ng-container *appPanelActions>
  <button nz-button nzSize="small" type="button" nz-dropdown [nzDropdownMenu]="leaseActions">租約操作</button>
  <nz-dropdown-menu #leaseActions="nzDropdownMenu">
    <ul nz-menu aria-label="租約操作">
      <li nz-menu-item (click)="edit(lease())">編輯</li>
      <li nz-menu-item (click)="renew(lease())">續約</li>
      <li nz-menu-item nzDanger (click)="confirmTerminate(lease())">終止</li>
    </ul>
  </nz-dropdown-menu>
</ng-container>
```

- The panel's body is a one-column grid with `minmax(0, 1fr)`. Keep it: with a flex column, a wide table grows past the panel.

## Grid

```html
<ng-container *appPageBody>
  <app-grid>
    <app-grid-item [span]="6">
      <app-panel title="房間">…</app-panel>
    </app-grid-item>
    <app-grid-item [span]="18">
      <app-panel title="租約 A-1024">…</app-panel>
    </app-grid-item>

    <app-grid-item [span]="8"><app-panel title="承租人">…</app-panel></app-grid-item>
    <app-grid-item [span]="8"><app-panel title="出租人">…</app-panel></app-grid-item>
    <app-grid-item [span]="8"><app-panel title="代管人員">…</app-panel></app-grid-item>
  </app-grid>

  <app-panel title="繳款紀錄">…</app-panel>
</ng-container>
```

- `span` is one of 6, 8, 12, 16, 18, 24 (`GridSpan`); anything else does not compile. Items wrap to the next row when a row is full.
- Use one or two panels or one `app-list` per item. With two panels, the first fits its content and the second fills the remaining height after a 24px gap. The panel inside a grid item keeps `width="full"`.
- The page imports `Grid`, `GridItem`, `Panel` (and `PanelActions` when used).
- The grid collapses to one column by its own width (a container query at 880px), not the window's, so it behaves the same with the menu folded or unfolded. Do not add breakpoints in pages.
- A page that uses the grid has shots at 1280 and at about 1000 wide, to show both arrangements. Example: `frontend/e2e/ui-shots/property-workbench.shots.ts`.

## List

```html
<app-list
  [rows]="rows()"
  [total]="total()"
  [page]="query().page"
  [pageSize]="query().pageSize"
  [loading]="leases.isLoading()"
  [error]="leases.error()"
  emptyText="沒有符合條件的租約"
  (pageChange)="goToPage($event)"
>
  <app-list-search listFilters placeholder="承租人或門牌"
    [value]="query().q" [searchMaxLength]="searchMaxLength"
    (searched)="search($event)" (cleared)="clear()">
    <nz-select
      appFilterWidth="sm"
      nzAllowClear
      nzPlaceHolder="狀態"
      aria-label="狀態"
      [nzOptions]="statusOptions"
      [ngModel]="query().status"
      (ngModelChange)="filterByStatus($event)"
    />
  </app-list-search>

  <ng-container *appListTable>
    <thead>
      <tr appListColumns>
        <th appColumn="person">承租人</th>
        <th appColumn="freeText" nzEllipsis>地址</th>
        <th appColumn="status">狀態</th>
        <th appColumn="date">起租日</th>
        <th appColumn="amount" nzAlign="right">月租金</th>
        <th appColumn="twoActions">操作</th>
      </tr>
    </thead>
    <tbody>
      @for (lease of rows(); track lease.id) {
        <tr>
          <td nzEllipsis [title]="lease.tenantName">{{ lease.tenantName }}</td>
          <td nzEllipsis [title]="lease.address">{{ lease.address }}</td>
          <td>
            <nz-tag [nzColor]="statusColors[lease.status]">{{ statusLabels[lease.status] }}</nz-tag>
          </td>
          <td>{{ formatDate(lease.startDate) }}</td>
          <td nzAlign="right">{{ formatMoney(lease.rent) }}</td>
          <td>
            <app-row-actions>
              @if (allows(lease, 'leasing.lease.update')) {
                <a nz-button nzSize="small" [routerLink]="['/leases', lease.id, 'edit']">{{ common.edit }}</a>
              }
              @if (allows(lease, 'leasing.lease.terminate')) {
                <button nz-button nzSize="small" nzDanger type="button" (click)="confirmTerminate(lease)">
                  終止
                </button>
              }
            </app-row-actions>
          </td>
        </tr>
      }
    </tbody>
  </ng-container>
</app-list>
```

(The lease fields are an illustration; `pages/users/user-list/` is the real, working example.)

- `app-list` brings its own panel: do not wrap it in `app-panel`.
- Use `ListSearch` from `templates/list/list-search.ts` for lists with search. Project the filters inside it. Enter and `搜尋` emit trimmed text through `searched`. The `清除` button empties the field and emits `cleared` so the page can reset its query and URL. `appFilterWidth` goes on the control itself.
- Import `ListColumns` and `ListColumn` from `templates/list/list-columns.ts`. Choose a data type first so the template supplies the width. Free text takes spare width, otherwise the last visible column does. Give the `name` type an ellipsis and the full value in `title`.
- Both list and panel tables provide drag handles through `appColumn`. Pages must not implement dragging or save widths. Resizing takes space from the flexible column to the right, otherwise from the next column. The minimum is 72px, or the default width for actions. Changes last until the user leaves, reloads the page, changes the window width or gains or loses columns. For other changes in available width, the column that takes the remaining space absorbs the difference. Reset to defaults if that would take it below its minimum.
- Override only when no default fits. Give a specific reason as static text on the same header, for example `<th appColumn="code" [appColumnWidth]="200" appColumnReason="Includes a site prefix">`. If no type describes the data, use `<th appColumn [appColumnWidth]="200" appColumnReason="Two references per cell">`. The spare width rule still applies. When a third page needs the same override, add a shared type instead.
- The page imports `ListSearch`, `FilterWidth`, `RowActions`, `List`, `ListTable` and the ng-zorro modules it uses (`NzTagModule`, `NzSelectModule`…).
- Format functions are exposed as fields: `protected readonly formatMoney = formatMoney;`.
- Status colours sit next to the labels, typed by the status:

```ts
export const leaseStatusColors: Record<LeaseStatus, 'success' | 'warning' | 'error' | 'default'> = {
  active: 'success',
  pendingSignature: 'warning',
  ended: 'default',
};
```

- `app-row-actions` keeps buttons on one line with 8px gaps. Align the first border with the left edge of the `操作` header text. For two-character labels, choose `oneAction`, `twoActions` or `threeActions`.
- Use `nz-button` with `nzSize="small"` and omit `nzType` to keep the default border. Use `<a>` for navigation, `app-action-button` for actions that other records can block and `<button type="button">` for remaining actions. Put destructive actions last. Use `nzDanger` only for irreversible actions or actions that immediately affect others. Use the default button for reversible deactivation.
- More than three actions:

```html
<app-row-actions>
  <a nz-button nzSize="small" [routerLink]="['/leases', lease.id]">檢視</a>
  <button nz-button nzSize="small" type="button" nz-dropdown [nzDropdownMenu]="more">更多</button>
</app-row-actions>
<nz-dropdown-menu #more="nzDropdownMenu">
  <ul nz-menu>
    <li nz-menu-item (click)="renew(lease)">續約</li>
    <li nz-menu-item nzDanger (click)="confirmTerminate(lease)">終止</li>
  </ul>
</nz-dropdown-menu>
```

## Selectable list

Place `SelectableList` inside the left `Panel` of a 6/18 grid, or 8/16 for two-line items with filters. Keep the
selected ID in the URL. The page handles searches, filters and selection.

```ts
readonly items: SelectableItem[] = [
  { id: 'a', text: '101', group: { id: 'west', name: '西區' } },
  {
    id: 'b',
    text: '102',
    secondary: '山景大樓 2 樓',
    group: { id: 'west', name: '西區' },
    status: { text: '已停用', color: 'default' },
  },
];
```

```html
<app-grid>
  <app-grid-item [span]="8">
    <app-panel title="房間">
      <app-selectable-list
        label="房間清單"
        searchLabel="搜尋房間"
        [items]="items"
        [selectedId]="selectedId()"
        [loading]="loading()"
        loadingText="正在讀取房間"
        emptyText="沒有符合條件的房間"
        [error]="errorMessage()"
        (searchChange)="search($event)"
        (selectedIdChange)="selectRoom($event)"
      >
        <label listFilters nz-checkbox [ngModel]="includeInactive()" (ngModelChange)="filter($event)">
          包含已停用
        </label>
      </app-selectable-list>
    </app-panel>
  </app-grid-item>
  <app-grid-item [span]="16">
    <app-panel title="房間資料">…</app-panel>
    <app-panel title="租約紀錄">…</app-panel>
  </app-grid-item>
</app-grid>
```

- Give each item a unique string ID and text. Optional `secondary` text adds a full-width second line (54px row instead of 36px). Group and status are optional. Adjacent items with the same group ID share a heading. Supply items in display order, keeping each group together for a single heading.
- Omit `searchLabel` to hide search. The list waits 300 ms after typing or IME composition ends and emits trimmed text only if it differs from the last search. Enter always submits immediately outside composition. The page supplies matching items. Put optional filters below search with `listFilters`. Both fill the list width, so omit `appFilterWidth`.
- Pass a message for `error` or `undefined` on success. Loading, error and empty states replace only the rows, keeping the controls and unfinished input. If a row has focus when the list enters one of these states, focus leaves the list. Focus also leaves the list if a refresh keeps the list visible but removes the focused ID.
- Tab enters at the selected row or the first available row. Arrow keys, Home and End move focus. Enter, Space and clicks emit the ID. A missing ID leaves all rows unselected without emitting.

## Panel table

Put `PanelTable` inside `Panel` for the detail rows of one record. Import `PanelActions` for one optional small link button beside the title. The table shows all rows without pagination or URL state. Set `emptyText` to name the missing records.

Bind `loading` and `error` as for `app-list`. Loading keeps existing rows under an overlay and shows loading text in place of `emptyText` when there are no rows. Pass `undefined` for no error. A failure replaces the table with `app-view-state` and leaves the panel header in place.

Reuse `ListColumns`, `ListColumn`, `ListTable`, `RowActions` and `NzTableModule` from the list example. Loop over the same array you pass to `rows`. Follow the list rules for widths, alignment, status tags and up to three visible row actions.

```html
<app-panel title="…">
  <button *appPanelActions nz-button nzType="link" nzSize="small" type="button" (click)="add()">…</button>
  <app-panel-table [rows]="rows()" [loading]="details.isLoading()" [error]="details.error()" emptyText="…">
    <ng-container *appListTable>
      <thead>
        <tr appListColumns>
          <th appColumn="name" nzEllipsis>…</th>
          <th appColumn="amount" nzAlign="right">…</th>
          <th appColumn="oneAction">…</th>
        </tr>
      </thead>
      <tbody>
        @for (row of rows(); track row.id) {
          <tr>
            <td nzEllipsis [title]="row.name">{{ row.name }}</td>
            <td nzAlign="right">{{ formatMoney(row.amount) }}</td>
            <td>
              <app-row-actions>
                <button nz-button nzSize="small" type="button" (click)="edit(row)">…</button>
              </app-row-actions>
            </td>
          </tr>
        }
      </tbody>
    </ng-container>
  </app-panel-table>
</app-panel>
```

## Forms

For a one-column form, set `width="form"` on the outer `app-page-frame`. Put one `app-form-page` in `*appPageBody`. Put all fields and section headings in one `*appFormFields` slot. The template ignores siblings without `formActions`. Include the following in the page component's `imports`.

- Import `FieldErrors` from `templates/field-errors/field-errors`. Share one error tip across the fields.
- Import `PageFrame` and `PageBody` for the frame, `FormPage` and `FormFields` for the form, and `FormSection` for section headings.
- Import `ReactiveFormsModule` on the page too. Since `[formGroup]` is in the template, the page compiles without this import, but `formControlName` is then just an attribute and the values typed never reach the form.
- Import `NzFormModule` and `NzInputModule` for form items and inputs. The default is one column. For two columns, add `NzGridModule`.

There is currently no page width for two-column form pages, so ask the owner before building one. The following example shows only the two-column panel.

```html
<app-form-page [form]="form" [submission]="submission" [canSave]="canSave()"
  listLink="/leases" [columns]="2" [recovery]="null" (save)="save()">
  <ng-container *appFormFields>
    <app-form-section>…</app-form-section>
    <div nz-row [nzGutter]="24">
      <div nz-col [nzSpan]="12">
        <nz-form-item>
          <nz-form-label nzFor="startDate" nzRequired>起租日</nz-form-label>
          <nz-form-control [nzErrorTip]="errors">
            <input nz-input id="startDate" formControlName="startDate" />
          </nz-form-control>
        </nz-form-item>
      </div>
      <div nz-col [nzSpan]="12">…</div>
    </div>
    <app-form-section>…</app-form-section>
    <div nz-row [nzGutter]="24">
      <div nz-col [nzSpan]="24">
        <nz-form-item>
          <nz-form-label nzFor="note">備註</nz-form-label>
          <nz-form-control [nzErrorTip]="errors"><textarea nz-input id="note" rows="3" formControlName="note"></textarea></nz-form-control>
        </nz-form-item>
      </div>
    </div>
  </ng-container>
</app-form-page>
<ng-template #errors let-control>
  <app-field-errors [control]="control" />
</ng-template>
```

- The page creates a `FormSubmission` with the same `form` and `canSave` it passes to the template. Keep `formControlName` and `nzErrorTip` on the fields. Call `submission.send(...)` on save. The template owns the panel, alerts and left-hand group of buttons. Read-only forms hide save and keep the link back with the list query parameters.
- For an optional action on the right of the button row, put `<ng-container formActions>` after `*appFormFields` as a sibling. Inside it, use the action button below for actions that other records can block. The template projects it even when read-only, saving or the outcome is unknown. The page decides when to hide or disable it.
- `recovery` is required. A page that only sends PUT passes `null` explicitly. For a create, pass `{ description, saved }`. The description names the record that may have been created and explains both ways forward. The callback receives the result of a successful resend. When `submission.outcomeUnknown()` is true, the template shows the warning and the resend button. Pressing it calls `submission.resend(saved)`. See `core/form-submission.ts` for the locking and resend rules and `pages/users/user-form/` for a working example.

### Search for one record

Import `RecordSelect` and `ReactiveFormsModule`. Bind a `FormControl<string | null>` to
`app-record-select`. The control holds the ID alone. For edits, pass the matching
`RecordOption` as `current` so the label is available before the first search.
Use the same `fieldId` as the label's `nzFor`. Set the required `placeholder`
to tell users which fields they can search. Optionally place a link or other
content inside the component. It appears below `沒有符合的資料` only after a
successful search with no matches. The component keeps the selected ID when
a user clicks the link. Open the link in a new tab with `target="_blank"` as
shown below because navigating away in the same tab leaves the form and
discards unsaved input. When the user returns, the open dropdown immediately
repeats the current search so a new matching record appears.

```ts
readonly landlord = new FormControl<string | null>(null);
readonly picker = viewChild.required(RecordSelect);
readonly existing = signal<RecordOption | null>(null);
readonly search: RecordSearch = (query, limit) => {
  const matches = this.records.filter(item => item.primary.includes(query));
  return of({ items: matches.slice(0, limit), hasMore: matches.length > limit });
};
```

```html
<nz-form-item (focusout)="checks.blur('landlord')">
  <nz-form-label nzFor="landlord" nzRequired>房東</nz-form-label>
  <nz-form-control [nzErrorTip]="errors">
    <app-record-select fieldId="landlord" [formControl]="landlord"
      placeholder="輸入名稱搜尋" [current]="existing()" [search]="search">
      <a href="/parties/new" target="_blank" rel="noopener">新增客戶</a>
    </app-record-select>
  </nz-form-control>
</nz-form-item>
```

For a walkthrough, supply fixed `records` with `id`, `primary` and `secondary` strings.
For live data, return the generated client's observable mapped to the same
`{ items, hasMore }` shape. Include category and phone in the secondary line
to distinguish customers with identical names. Opening requests 20 records with an empty query.
Typing cancels the previous request and waits 300 ms before searching again.

Call `this.picker().focus()` from the contract check's focus callback. Disable the
control through `FormSubmission` for read-only, saving and unknown outcomes.
For optional fields set `[allowClear]="true"`. With an empty search box, Backspace
or Delete clears the ID to `null`. Use arrow keys and Enter to select.

### Date input

Import `DateInput` from `templates/date-input/date-input`. Give each field a unique
`fieldId` and its own non-nullable `FormControl<string>` initialized before rendering.
Use the page's error template and run contract checks on focus out as for other fields.
Set `[requiredMark]="true"` to show the required asterisk on the label (off by default).

```html
<app-date-input
  fieldId="birthDate"
  [label]="labels.birthDate"
  [control]="form.controls.birthDate"
  [errorTip]="tip"
  [latest]="{ exceeded: afterToday, message: '生日不可晚於今天' }"
  (focusout)="checks.blur('birthDate')"
/>
```

Omit `latest` for an unrestricted date. Its predicate returns true for dates
after the last allowed day. Use `afterToday` from `core/format` for today in Taiwan.
In the page class, declare `private readonly birthday = viewChild(DateInput);`.
Before saving, call `this.birthday()?.check()` and focus the input by ID if it
returns false. To preserve a displayed limit error across conditional rendering,
bind `[(tooLate)]` to a boolean signal on the page initialized to false.
If the date component is not rendered when the page saves, the page must set
the bound `tooLate` signal to false itself, as `party-form.ts` does, to prevent
a stale error from appearing when the field is shown again.

Keep the same `control` instance for the lifetime of the component. Changing the
value in code with `setValue()`, `patchValue()` or `reset()` updates the field and
calendar and clears the previous latest-date error. Leave value change events
enabled so the component receives the update. Call `check()` before saving to
validate the new date.

When setting the value in code, use only `YYYY-MM-DD` or an empty string.
If code sets unrecognized text, the control keeps it but the editable field
does not display it.

The control holds `YYYY-MM-DD`, an empty string, or unrecognized text for contract
validation. Disabling the control displays its value as read-only text.

### Repeatable rows

Import `RepeatableRows`, `ReactiveFormsModule` and the field's widget module.
Set the required `max` input on `app-repeatable-rows` to cap the row count. `stds/page-layout` allows this input only on this component and still checks other validation attributes.

Put a `RowList` from `core/row-list` in the page's form. Its factory creates one
control per add. The second argument opts into omitting null, empty and
whitespace-only values from both contract checks and the request.
The list starts empty. For an initial blank row, call `this.phones.push(this.phones.createRow())`.

```ts
readonly phones = new RowList(() => new FormControl('', { nonNullable: true }), true);
readonly form = new FormGroup({ phones: this.phones });
readonly phoneRows = viewChild.required(RepeatableRows);
readonly checks = contractChecks(
  requestSchema, this.form.controls, { phones: '電話' },
  (_, index) => this.phoneRows().focus(index!),
);
```

```html
<app-repeatable-rows [rows]="phones" label="電話" addText="新增電話" [max]="5"
  (rowBlur)="checks.blur('phones', $event)">
  <ng-template let-row let-i="index">
    <input nz-input [formControl]="row" [attr.aria-label]="'電話 ' + (i + 1)" />
  </ng-template>
</app-repeatable-rows>
```

For an edit form, rebuild the controls to match the incoming record before
resetting values. `FormArray.reset` alone never adds or removes controls.
Keep the page's locking rules in one method, including any field-specific
locks. Pass `applyEditable: (editable) => this.applyEditable(editable)` to
`FormSubmission`. After rebuilding the rows, call the same page method with
the current permission and submission state so the new controls inherit
those locks.

```ts
this.checks.reset();
const phones = record.phones ?? [];
this.phones.clear();
this.phones.push(phones.map(() => this.phones.createRow()));
this.form.reset({ phones });
this.applyEditable(
  this.canSave() && !this.submission.saving() && !this.submission.outcomeUnknown(),
);
```

Use the generated request schema. In a mixed form, route focus by field name
and pass the visible index to the matching list. Supply one focusable field
per row. The template owns error tips, the visible row limit and focus after edits.
Use `setEditable(this.phones, editable)` inside the page method for the list.
Inside `checks.save`, build the body with `phones: this.phones.requestValues()`
in the request callback. This records which controls were sent so indexed
server errors reach the right rows. Keep the same body for a resend.

## In-panel forms

Import `PanelForm`, `FormFields`, `ReactiveFormsModule` and the field modules.
Place this inside one `app-panel`. Follow the field and error rules above.

```html
<app-panel-form [panel]="panel" [saveLabel]="saveLabel()" (save)="save()">
  <ng-container *appFormFields>
    <nz-form-item>…</nz-form-item>
  </ng-container>
</app-panel-form>
```

Create one `PanelSubmission` with the same options as `FormSubmission`, including
an `IdempotentSubmission`. Add `saved` for a successful send or resend and
`reload` for checking records on this screen. Call
`panel.submission.send(() => creation.submit(body), panel.options.saved)`.
After a successful save the form stays locked. To start another entry in
the same panel, call `panel.restart()` from `saved` or later when the page is ready.
It does nothing while saving, reloading or waiting for a definite outcome.
It forgets the key, resets the fields and starts a fresh submission.

Have `reload` emit once after refreshing the records, or error on failure.
Completion without a value counts as a failed reload. On success the template
resets the form before passing the emitted value to the optional
`reloaded: (value) => …` callback. The hook runs before fields unlock, so only set values there and leave locking to the template through `applyEditable`.
Keep typed fields empty initially. The warning and retry controls belong to the template.

`panel.canSwitch()` is false while saving or awaiting confirmation of an unknown
outcome. Success or a definite refusal allows switching immediately. Call `panel.trySwitch()` before any local
selection, search, filter, property or lease change or closing the panel.
Return immediately on false. For URL changes, expose `panel` on the routed
component and set `canDeactivate: [guardPanel], runGuardsAndResolvers: 'always'`
on its route. This also checks Back and prompts before in-app navigation away
while switching is blocked. Browser close and reload prompt only for an unknown outcome.

## Action button

Import `ActionButton` from `templates/action-button/action-button`. The page looks
up the action in the response. Render it without a reason for `allowedActions` and pass
the matching `blockedActions` entry's `reason` for a blocked action. Hide it
when absent from both lists. Never infer a reason from record fields.

```html
<ng-container formActions>
  @if (canDelete() || blockedDelete()) {
    <app-action-button text="刪除" [danger]="true" [reason]="blockedDelete()?.reason"
      [disabled]="submission.saving()" (activate)="confirmDelete()" />
  }
</ng-container>
```

Use the same component inside `app-row-actions` with `size="small"`.
Size defaults to `default` and danger to `false`. Bind the action to `activate`.
Use `disabled` (default `false`) only for in-flight or read-only states the page
already controls. On its own it disables the native button without a tooltip.
Always pass `reason` when other records block the action. It takes precedence
over `disabled`. With a reason, the template wraps a disabled button in a focusable element
and controls one tooltip for mouse and keyboard. See `feedback.md` for
dismissal and the separate save rules.

## Confirm

`templates/confirm-dialog/` is a service, not a component: the page provides `ConfirmDialog` and imports `NzModalModule`. Never call `NzModalService.confirm` in a page.

```ts
const deactivateConsequence = '停用後此人會立即被登出。';

function deactivateQuestion(displayName: string) {
  return `確定要停用 ${displayName} 嗎？` as const;
}

function deactivateSuccess(displayName: string) {
  return `已停用 ${displayName}` as const;
}

@Component({ imports: [NzModalModule], providers: [ConfirmDialog] })
export class UserListPage {
  private readonly confirmDialog = inject(ConfirmDialog);

  protected confirmDeactivate(user: User): void {
    this.confirmDialog.open({
      question: deactivateQuestion(user.displayName),
      consequence: deactivateConsequence,
      verb: common.deactivate,
      destructive: true,
      request: () => this.api.deactivateUser(user.id),
      success: deactivateSuccess(user.displayName),
      done: () => this.users.reload(),
    });
  }
}
```

- The dialog closes on OK. `ConfirmDialog` sends the request and shows the success or failure message; the page does not.
- `pages/users/user-list/` is the working example.

## Dialog form

When a form belongs in a dialog: `feedback.md`, "Page, dialog or drawer". The page provides `DialogForm`, imports `NzModalModule`, and opens a content component:

```ts
import { savedMessage } from '../../../core/saved-message';

function assignRolesTitle(displayName: string) {
  return `指派角色：${displayName}` as const;
}

@Component({ imports: [NzModalModule], providers: [DialogForm] })
export class UserListPage {
  private readonly dialogForm = inject(DialogForm);

  protected assignRoles(user: User): void {
    this.dialogForm.open({
      title: assignRolesTitle(user.displayName),
      content: UserRolesDialog,
      // Only the id: the dialog loads the person afresh (UserRolesDialog).
      data: { id: user.id },
      saved: () => {
        this.message.success(savedMessage);
        this.users.reload();
      },
    });
  }
}
```

The content extends `DialogFormContent<Data, Result>`, sends through a `FormSubmission` named `submission`, and closes with `closeAfterSave`:

```ts
export class UserRolesDialog extends DialogFormContent<UserRolesDialogData, User> {
  protected readonly submission = new FormSubmission({
    record: this.id,
    form: this.form,
    canSave: this.canSave,
    applyEditable: (editable) => setEditable(this.form, editable),
  });

  protected save(): void {
    const roles = this.form.getRawValue();
    this.submission.send(
      () => this.api.assignUserRoles(this.data.id, roles),
      (person) => this.closeAfterSave(person),
    );
  }
}
```

Its template is `app-dialog-form` (import `DialogFormFrame`) around the fields:

```html
<app-dialog-form [submission]="submission" [canSave]="canSave()" [state]="state()" (save)="save()">
  <form nz-form nzLayout="vertical" [formGroup]="form" (ngSubmit)="save()">…</form>
</app-dialog-form>
```

- The frame shows the form errors and the footer buttons; the content has only its fields. `state` is for what the dialog loads itself, from `viewStateFor(...)`; leave it out when it loads nothing.
- A form that replaces a whole set (PUT) loads the record afresh in the dialog. A list row may be out of date, and saving from it would undo someone else's change.
- The success message and the reload go in the page's `saved`, which runs only after a save.
- As the dialog starts to close without a save, `DialogForm` calls `submission.abandon()`: it cancels the request in flight, drops its answer and refuses to send again. Do not call it in the content. Destroying the component is too late: that comes after the closing animation, and an answer in between would still show.
- `pages/users/user-roles/` is the working example, opened from `pages/users/user-list/`.

## ng-zorro 22 facts that bite

Checked against ng-zorro-antd 22.2.1's type definitions and stylesheet.

- `nz-flex`'s `nzAlign` has no `baseline`; the build fails. Use `center`.
- The dropdown module is `NzDropdownModule` (lower-case d). `nz-input-group` is gone: use `nz-input-search` or `nz-input-wrapper`.
- Both `app-list` and `app-panel-table` support `nzEllipsis` by setting `nzTableLayout="fixed"`.
- `nzFrontPagination` defaults to true; `app-list` sets it false. Do not use a bare `nz-table` for backend-paged data.
- A bare `h1` gets no font size from ng-zorro, only a bottom margin.
- `nz-spin` with `nzSimple` does not show `nzTip`.
- `nz-card` has `nzBordered` and `nzSize`, no `nzVariant`.
- Icons render only if registered in `app.config.ts` (`provideNzIcons`); an unregistered icon is an empty gap in the screenshot and an error in the console.
- Date pickers need a date adapter (`provideNzDateFnsAdapter()` and the `date-fns` package). The project has neither yet: the first date picker needs the reviewer's approval for the dependency.
- Components are OnPush: state a template reads must be signals (or inputs).
