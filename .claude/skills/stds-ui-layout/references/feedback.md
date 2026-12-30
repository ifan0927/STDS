# Feedback, dialogs and errors

One mechanism per purpose. If a situation is not in these tables, ask before inventing a new way to say something.

## Which mechanism

| Situation | Use | Why |
|---|---|---|
| An action succeeded | `NzMessageService.success('已儲存')`: top of the window, gone in a few seconds | a confirmation, nothing to do |
| A payment or move-out was saved and the next step follows from it | `nz-alert nzType="success"` above the panel with buttons for the next step; stays until the person selects another record | the person needs the receipt or statement next |
| A field's value is not accepted | text under that field (`nzErrorTip`) | next to its cause |
| A save failed for a reason not tied to one field | `nz-alert nzType="error" nzShowIcon` above the form, inside the panel; stays | the person reads it while fixing |
| It is unknown whether a save happened | `nz-alert nzType="warning"` above the form with the two ways on; fields locked | see `IdempotentSubmission` |
| A page, list or panel table failed to load | the state in place of the content (`app-view-state`, or the `error` input of `app-list` or `app-panel-table`) | nothing else to show |
| Other records block an authorized action | `app-action-button` with the backend reason | explain the obstacle before an attempt |
| A row action failed | `NzMessageService.error(readProblem(error).message)` | there is no form to put it on |
| Before something that cannot be undone, or that affects another person | `ConfirmDialog` (`templates/confirm-dialog/`) | worth one interruption |
| Something finished in the background (an import, an export) | `NzNotificationService`, top right | the person is doing something else. No screen has this yet: do not use notifications for anything else |

Never: an error in a message that disappears when the person must act on it; a success in an alert that stays (except the payment and move-out case above); a dialog that only says something failed; two mechanisms for one event.

Working pictures of each: `user-form-field-errors`, `user-form-form-error`, `user-form-outcome-unknown`, `people-list-action-failed`, `people-list-error`, `people-list-confirm` in `frontend/ui-shots/latest/`.

## Blocked actions (ADR 0035)

Hide actions the person lacks permission for. When the opposite action applies,
show only that direction. For an authorized action blocked by other records,
pass the backend reason unchanged. It matches the error on execution.
Hover or focus shows the tooltip. Leaving, losing focus or pressing Escape
dismisses it. A single tab stop exposes the name, disabled state and reason.
The backend checks again on execution, so keep normal failure handling.
Use `disabled` alone for a page-controlled in-flight or read-only state.
It adds no tooltip. Always use `reason` for blocks by other records, even when
`disabled` is also set. Save follows the form rules below.

## Confirming

- Always `ConfirmDialog` (`templates/confirm-dialog/`; usage in `templates.md`), never `NzModalService.confirm` in a page. Not `nz-popconfirm`: it has no room for the consequence and puts the confirming button next to the one just clicked.
- Title: a question naming the object, ending in a full-width `？`: `確定要停用 王小明 嗎？`, `是否停用 王小明？`. Content: the consequence in one sentence: `停用後此人會立即被登出。`.
- OK button: the verb (`停用`), with `destructive: true` only for irreversible actions or actions that immediately affect others. Use `destructive: false` for reversible deactivation. Never use `確定`. Cancel: `取消`.
- Do not confirm what can be undone or what merely navigates. Exception: changing the status of a facility, room or property (`停用`, `恢復`, `結束代管`) keeps its confirmation.

## Page, dialog or drawer

| Use | When |
|---|---|
| A page (the default) | Required for creation above the four-field limit below and for edits of more than four fields. Use a page for a task that needs its own link or history entry. |
| An in-panel form | Create a record without leaving the workbench when the user must fill in at most four fields. Exclude prefilled and optional fields from this count. |
| A dialog with a form | at most four fields, changes an existing record, and the person returns to exactly where they were: 指派角色, 改備註, 指派負責人 |
| A drawer | Show secondary information read-only or offer one form for a secondary action within the same four-field limit as an in-panel form. |

For in-panel forms and drawers (ADR 0033):

- Once the user has entered anything in a drawer form, clicking the mask must leave it open. Require the close button to dismiss it.
- Match the form page for saving, field errors and form errors.
- While the outcome is unknown (ADR 0018), lock the fields. Allow only a resend with the same content and idempotency key or a check of the result. To check the result, reload the records on the same screen while the form stays locked and keeps its key. Until that reload succeeds or a resend gives a definite outcome, block closing the form or drawer, even with the close button, and switching records, including with Back. Leaving the whole page is allowed after a warning that the outcome is unknown.

For dialogs:

- Never open a dialog from a dialog, or a drawer from a dialog.
- A dialog's title names the action and the object: `指派角色：王小明`. Footer: `取消`, then the primary verb (default `儲存`), ng-zorro's order and alignment.
- Set `saveLabel` on `app-dialog-form` to change the verb. For a destructive action use `saveLabel="作廢" [danger]="true"`.
- Errors inside a dialog follow the same rules as on a page: under the field, or an alert at the top of the dialog's body. The dialog stays open until the save succeeds.
- Width: ng-zorro's defaults (416 for a confirm, 520 for a form). Corner radius and the dimming behind come from the theme; do not set either.
- Always `DialogForm` (`templates/dialog-form/`; usage in `templates.md`), never `NzModalService.create` in a page. It owns the width, alert area, footer and saving state.
- `取消`, the close button and Esc close it; a click on the dimmed page does not. Closing calls the form's `FormSubmission.abandon()` at once: the request in flight is cancelled, its answer is dropped and no message appears. The backend may still have saved.

## Errors on forms

The page passes its `FormSubmission` to `app-form-page`. The page shows field errors. The template shows form errors or the warning when the outcome is unknown. For a create, the page supplies `recovery.description` and `recovery.saved`, and the template calls `submission.resend(recovery.saved)`. An edit-only page passes `[recovery]="null"`.

Who decides what is wrong: the backend, always. The frontend shows the backend's messages where they belong, and may catch a short, fixed list of mistakes earlier.

### The kinds

| # | Kind | Text comes from | Shown | Appears | Goes away |
|---|---|---|---|---|---|
| 1 | Prevented | — | cannot be entered: `maxlength`, input type, a select instead of free text, a disabled option | — | — |
| 2 | Contract check for missing values | `請填寫名稱`, `請選擇類別` | under the field | on save | as soon as filled |
| 3 | Contract check for format or pattern | `名稱格式不正確`, with an example in `nzExtra` | under the field | on blur with a value | as soon as corrected |
| 4 | Contract check for length or range | `名稱至少 2 字`, `名稱最多 100 字`, `數量不可小於 0`, `數量不可大於 5` | under the field | on blur with a value | as soon as corrected |
| 5 | Backend, about a field | the backend (`Problem.errors`) | under the field, focus the first rejected field or scroll to its tip if it has no input | after a save | when the person edits that field |
| 6 | Backend, about the request | the backend (`Problem.title`) | omit only a repeated title, keep locked and unmatched errors above the form, scroll to the first alert if no field has an error | after a save | on the next save |
| 7 | Outcome unknown | fixed text on the page | scroll to the warning above the locked form | after a save with no clear answer | when a resend gets a clear answer |

Rules that hold for all of them:

- Use `contractChecks` in `core/contract-checks.ts` for kinds 2 to 4. Pass the generated request schema from `api/generated/zod`, the form controls, field labels in screen order and a focus callback. The helper builds the fixed messages from the labels. Use `<app-field-errors [control]="control" />` in the `nzErrorTip` template. It shows the contract hint first, then each backend message on its own line. It renders no content without errors. Keep the floor area hint in the room form and list-level errors below the rows in `app-repeatable-rows`.
- Only repeat the contract's `minLength`, `maxLength`, `format`, `pattern`, `minimum` and `maximum` checks. Leave `format: email` unchecked (ADR 0031). If the contract does not state a rule, the frontend does not check it. Add it to the contract first. Never write rules in a page. Business rules such as allowed domains and duplicates are kind 5 or 6 only. For the exception limited to room rent and floor area, see the [2026-12-26 addendum to ADR 0031](../../../../docs/adr/0031-%E5%89%8D%E7%AB%AF%E5%90%88%E7%B4%84%E6%AA%A2%E6%9F%A5.md#%E8%A3%9C%E8%A8%982026-12-26).
- A required key only has to be present. Text is required only when the contract specifies a positive minimum length. A pattern or string format alone does not make text required. On save, show `請填寫名稱` for empty text with `minLength: 1` and a length message such as `名稱至少 2 字` for a higher minimum. Leave whitespace for the backend. Keep `maxlength` for ordinary input.
- For a required UUID selection cleared to `null`, show the same save-time hint as for a required choice, e.g. `請選擇房東`. An optional ID may stay empty. Search feedback stays in the dropdown: `搜尋中`, `沒有符合的資料` or `搜尋失敗，請重新輸入`. Keep the selection on failure and retry on the next input.
- Use request-format values in the form. Dates must be `YYYY-MM-DD` strings. Send a cleared optional select, number or date as `null` or omit the key, as the contract allows. The helper does not convert values.
- Bind `(focusout)="checks.blur(name)"` on each field host so the event bubbles from nested inputs. On save, use `save(send)` to check every enabled field, including untouched prefilled values. Skip locked fields. Treat ISO dates and datetimes as non-text fields. Report an empty non-text field (including a select, number or date) on save if the schema rejects all three empty values (`''`, `null` and `undefined`).
- Never show an error on a field the person has not left or tried to save. No message on focus, none while they are still typing the first time.
- Wait until save to show missing values. After a blocked save, keep checking for missing values on edits until a save passes all frontend checks.
- Once a field shows an error, recheck it on every change, so the message disappears the moment it is fixed.
- Save with client-side errors: do not send; move focus to the first field with an error.
- The save button is disabled only while a request is in flight, never because the form is incomplete: pressing save reveals missing fields.
- A message says what to do, in the words of the label: `請填寫顯示名稱`, `名稱格式不正確`. Not `無效的輸入`, not a code.
- An error is always text, with ng-zorro's red border and icon; colour alone never carries it.
- No green ticks on valid fields.
- On a rejected save, `showProblemOnForm` returns the title and any messages for locked or unmatched fields. Both `app-form-page` and `app-dialog-form` omit only the title when its exact text already appears under a field. Always keep a locked or unmatched field error once above the form, even if it matches the title or another field’s tip.
- After rendering, focus the first rejected field in screen order, including selects. Bring its message into view. If that field has no focusable control (such as the rent group), scroll to the message without skipping to another field.
- Without field errors, scroll to the first alert, including the `無法確認是否已新增` warning. The frames handle this once per failed save. Pages need no extra calls. Leave loading, successful saves and contract checks unchanged.

### Why these choices

Usability testing consistently finds that an error shown beside its field, soon after the person finishes the field, is fixed faster than one shown only after submitting, and that the two usual mistakes are showing it too early and not removing it once fixed. One line of studies finds more errors when messages appear the moment a field is left. The split above follows both: checks whose answer the person cannot be expected to know before finishing the form (required) wait for save; checks about the shape of what was just typed (format, range) run when the field is left.

## Shooting these states

A form's shots include one per kind it can show: act in the test (fill, save, answer the request with `problem(status, title, code, errors)`), wait for the element of that state and for no loading button, then shoot. `user-form.shots.ts` is the example.

## Unconfirmed create after sign-in

Show a persistent warning below the page header when a create had an unknown
outcome and its retry received HTTP 401. An initial 401 needs no reminder.
Show it only in the same tab after the same person signs in again. Clear it
on acknowledgement, on going to the list, or when someone else signs in.
Keep only the latest reminder per person in each tab. A new reminder
replaces the previous one even if the person has not acknowledged it.
Use the original submission time in Taiwan time. Each form supplies the
create name, the confirmation page name and its link. Label the button
with the confirmation page name, such as `前往物業工作台` for a room.
Never restore the form or offer another retry here.

```text
有一筆新增尚未確認結果
「新增客戶」於 2026-11-01 14:32 送出後，登入已過期，無法確認是否已儲存。
請先到清單確認，再決定是否重新新增。   [前往客戶]   [知道了]
```
