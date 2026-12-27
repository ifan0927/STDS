---
name: stds-ui-layout
description: Layout, colour, spacing, table, form, state and zh-TW copy rules for STDS admin screens (Angular 22 + ng-zorro-antd 22, one project theme file), plus the screenshot loop for checking them. Use when creating or editing anything under frontend/src/app/templates/, frontend/src/app/pages/ or frontend/src/app/layout/, when adding or reading UI screenshots (make ui-shots), or when a screen is described as misaligned, cramped, generic or AI-looking.
---

# STDS UI layout

STDS is an internal operations system for a Taiwanese property and leasing company: desktop, data-dense, Traditional Chinese. Screens are built from ng-zorro components as they come; the project sets their colours in one theme file and nothing else about their look. A screen is good when it looks like someone designed it for this work: one clear hierarchy, three spacing steps, real content, formal and concise Taiwanese wording. It is not meant to look distinctive.

Reference files (read the ones the task needs):

- `references/color.md`: where colours come from, what each is for, contrast.
- `references/feedback.md`: which message, dialog or error display to use, and when a field may show an error.
- `references/layout-spec.md`: every number: shell, page header, spacing, filters, table, descriptions, form, dialogs, states.
- `references/templates.md`: what each template offers and how a page uses it, with code.
- `references/screenshot-loop.md`: how to take screenshots, add a screen, and measure.
- `references/screenshot-rubric.md`: what to check in a screenshot, and the anti-generic checklist.
- `references/zh-tw-copy.md`: Traditional Chinese typography and wording.

## Project rules

For ADRs 0004 and 0019, `make check` runs these checks in `frontend/` alongside Prettier and type checking.

- `scripts/check-dependencies.mjs` checks direct dependencies in `package.json`, including npm aliases, against lists of other UI libraries, state libraries and extra HTTP clients.
- ESLint (`eslint.config.js`) checks explicit `any`, selector prefixes and template accessibility. In hand-written `src/` code it restricts formatter imports and calls (`toLocale*String` and `Intl` calls or access outside `core/format.ts`). Outside specs it also restricts `HttpClient` imports, `fetch`, `XMLHttpRequest`, `window.fetch` and `globalThis.fetch`, and limits TypeScript files to 250 lines.
- In pages and layout, ESLint bans component styles, inline styles, `NzModalService` and `NzNotificationService`. It requires replacements for `nz-table`, `nz-card`, `nz-layout`, `nz-header` and `nz-popconfirm`. It rejects `nz-row` and `nz-col` outside `form` or `app-form-page`. It rejects `app-panel`, `app-list`, `app-grid` and `app-form-page` anywhere inside either form or an element with `nz-form`, `formGroup` or `nz-flex`. It also rejects `app-form-page` inside `app-panel`.
- In pages, layout, templates and core outside specs, ESLint (`no-restricted-syntax`) rejects strings and template literals containing Chinese characters or full-width punctuation inside TypeScript class bodies. See `references/zh-tw-copy.md` for placement.
- `scripts/check-ui-rules.mjs` rejects style files in pages and layout, global CSS in `src/styles.css`, and CSS colour patterns, `::ng-deep`, `.ant-*` and `!important` in app style files (`.css`, `.scss`, `.less`) and `src/styles.css`. It scans hand-written `src/app/` TypeScript strings and HTML for colour codes and functions, checks hash-prefixed `nzColor` in HTML, and flags screen copy patterns. It rejects duplicate page names and common labels as described in `references/zh-tw-copy.md`. It checks page location, recognized route imports, matching HTML files and the outer `app-page-frame` (login and pending are exempt from the frame).
- `node --test scripts/*.test.mjs` runs violating samples against the real ESLint config and scripts and checks the expected diagnostics. It also checks that both scripts pass silently on clean fixtures.

Check manually that each form page has only one `app-form-page`. For a template declared outside a form but rendered inside it, check the rendered form for nested panels. ESLint only sees the ancestors at the declaration.

Check named colours manually in inline styles, `nzColor` and CSS. In `templates/`, inspect component `styles` for `::ng-deep`, `.ant-*` and `!important`. The TypeScript string scan still checks colour codes and functions there.

Check Tailwind and unlisted dependencies manually, along with what `src/theme.less` sets, whether a class needs CSS, and whether template CSS and block placement follow rules 4 and 5 beyond the patterns above. Rules 8 and 9 require reviewer input. Use “Self-check” for a quick manual cross-check.

1. Only ng-zorro-antd. No other UI library, no state library, no Tailwind.
2. Colours, the two corner radii and the dimming behind dialogs come only from `src/theme.less` (`references/color.md`); it sets nothing else. Everywhere else: no colour values, and never change how a component looks: no radius, font size, shadow or border overrides on `.ant-*`, no `::ng-deep`, no global CSS in `src/styles.css`.
3. Custom CSS and inline styles live only under `src/app/templates/`. Under `src/app/pages/` and `src/app/layout/`: no `.css` file, no `styles`/`styleUrl`, no `style=""`, `[style.x]`, `[ngStyle]`, and no `class` that needs CSS.
4. Template CSS may do layout only: display, flex/grid, gap, margin, padding, width, max-width, alignment, and the text styles of the template's own elements (the page `<h1>`, the system name). The shell's plain top bar and the selectable list's sticky group headings use `--stds-surface`. The selected row uses `--stds-selected` (primary-100). No other template backgrounds are allowed. Regions are separated by a 1px line in `--stds-line`, never by a shadow; a template that draws that line rounds it with `--stds-radius`.
5. A page's body is made of templates. Every block sits in one `app-panel` (or a template that brings one, such as `app-list`); nothing sits straight on the grey background; no panel inside a panel. Panels side by side go in an `app-grid`; a page never arranges blocks with its own rows, columns or flex.
6. No `any`. Backend calls only through the generated client. Dates, times and amounts only through `core/format.ts`.
7. A component file stays under about 250 lines.
8. `frontend/package.json` is protected: ask the reviewer before adding any dependency.
9. If a requirement seems to need a new colour, a theme variable beyond colour, or a component override, stop and ask the reviewer; say exactly which property and why.

Choose an `appColumn` data type first. The template supplies the width. Only override it for a specific reason when none of the defaults fits. Write the reason on the header. When a third page needs the same override, add a shared type instead.

In pages, ESLint bans `nzWidth` and `width` on table columns. An empty `appColumn` requires `[appColumnWidth]`. Every override requires a non-blank static `appColumnReason`. Other ng-zorro inputs such as `nzAlign`, `nzEllipsis`, `nzSize`, `nzGap`, `nzColumn` and `nzSpan` remain available.

## Workflow

### Before changing a screen

1. Read `references/layout-spec.md` for the kind of screen, and the template's own doc comment.
2. Decide whether the change belongs in a page or a template. Width, spacing, alignment or a container: template. Columns, fields, wording, which actions: page.
3. If a page needs layout no template offers, add an input or a small template under `templates/`; do not work around it in the page.
4. Write down the values you expect to see (for example "filters to table 16px, amount column right-aligned").
- When you change a shared template, list every page that uses it and attach before and after screenshots of each to the PR.

### After changing it

Run, in this order:

1. `cd frontend && npm run lint && npm run typecheck && npm test`
2. The self-check commands below.
3. `cd frontend && npx ng build --configuration development`
4. `make ui-shots`: from the repository root, as a command on its own (no `cd`, no `&&`). Details and failure cases: `references/screenshot-loop.md`.
5. Read every PNG the change can affect in `frontend/ui-shots/latest/` and score it with `references/screenshot-rubric.md`.

A new screen or a new state needs a new shot first (`references/screenshot-loop.md`). Shoot every state the screen has: ready, empty, loading, error, not found, forbidden; for forms: field errors, form error, outcome unknown; for row actions: the confirm and the failure.

If you changed a template, tell the reviewer that the Docker baselines (`make e2e-update-snapshots`) need regenerating. Never write those baselines from ui-shots pictures.

### When reading a screenshot

- Go through the rubric item by item. For each item, say where on the picture you looked and what you saw ("title baseline and `新增人員` centre both at y=104"). "Aligned" without a location does not count.
- When an item is about a few pixels (alignment, gaps, widths), measure it in a shot test instead of estimating (`references/screenshot-loop.md`, "Measuring").
- Compare with the previous picture of the same screen if one exists: anything that moved without being asked to is a finding.
- Report what is wrong first, then what you fixed, then what you left and why.

### Reporting

Every layout claim in your summary names a screenshot file and a place in it. List separately: rules you could not satisfy, anything that would need a token or override, and screens or states you did not shoot.

## Self-check

Run from the repository root. Each must print nothing.

```sh
# CSS or inline styles outside templates/
find frontend/src/app/pages frontend/src/app/layout -name '*.css' -o -name '*.scss' -o -name '*.less'
grep -rnE 'style=|\[style[.\]]|\[ngStyle\]|styleUrls?:|styles:' frontend/src/app/pages frontend/src/app/layout
# colour values outside theme.less
grep -rnE '#[0-9a-fA-F]{3,8}\b|rgba?\(|hsla?\(|oklch\(' frontend/src/app frontend/src/styles.css --include='*.css' --include='*.less'
grep -rnE 'nzColor="#|\[nzColor\]="\x27#' frontend/src/app --include='*.html'
# component look overrides anywhere
grep -rnE '::ng-deep|\.ant-|!important' frontend/src/app --include='*.css'
# any
grep -rnE ':\s*any\b|<any>|as any\b' frontend/src/app frontend/e2e --include='*.ts' --exclude-dir=generated
# backend calls outside the generated client
grep -rnE '\bfetch\(|HttpClient\b' frontend/src/app/pages frontend/src/app/templates --exclude='*.spec.ts'
# exclamation marks and mainland terms in screen text
grep -rnE '！|默认|默認|保存|信息|用戶|加載|刷新|搜索|菜單|賬號|登錄|設置|創建|字段|激活|獲取' frontend/src/app --include='*.html' --include='*.ts' --exclude-dir=generated --exclude='*.spec.ts'
# emoji in screen text
find frontend/src/app \( -name '*.html' -o -name '*.ts' \) -not -path '*/generated/*' | xargs perl -CSD -ne 'print "$ARGV:$.: $_" if /[\x{1F300}-\x{1FAFF}\x{2600}-\x{27BF}]/'
```

And one that lists files to shorten:

```sh
find frontend/src/app -name '*.ts' -not -path '*/generated/*' -not -name '*.spec.ts' | xargs wc -l | awk '$1 > 250 && $2 != "total"'
```

## The short version of the spec

- Spacing has three steps only: **24** (content padding, panel padding, between panels), **16** (page header to body, filters to table, between blocks in a panel), **8** (between controls in one group).
- Page header: `<h1>` 20px/600, line-height 32px, margin 0; actions vertically centred on it.
- When users select on the left and act on the right, allow at most one primary button per right-hand panel. On other screens, allow at most one per screen.
- List tables: `nz-table` size `middle`, fixed layout; use `appListColumns` and `appColumn` so free text or the last visible column takes the remaining width; amounts and counts right-aligned in both `th` and `td`; statuses are `nz-tag` in status colours; at most three row actions on one line.
- The selectable list on the left may be denser than a `small` table. Its template fixes each row at 36px, or 54px with a second line.
- Filters wrap in one row with fixed widths (160/240/320). The exception is `app-selectable-list`, where search and filters each fill the list width on separate lines.
- The page frame centres the header and body together. Use `width="form"` (690px) for standalone one-column forms, `width="formWithResult"` (1048px) for a form with its read-only result beside it (16 + 8), and `width="workbench"` (1440px) for workbenches. The default is `list` (1200px). Narrower pages fill the available width. There is currently no page width for two-column form pages, so ask the owner before building one.
- Standalone form pages: place labels above fields. On the left, place the primary button `儲存` first, followed by the default button `返回清單`. Place optional `formActions` such as `刪除` on the right. Use one `app-form-page` and one save per page, with `app-form-section` for section headings.
- One accent (indigo `#3461c9`) for primary buttons, links, the selected menu entry, the selected list row and focus; everything else neutral. Surfaces are a soft white on a slightly darker page, each outlined by one hairline; no shadows.
- The frame is light: sider and top bar in the surface colour; no dark surfaces.
- One mechanism per message: success as a short message, field errors under the field, request errors in an alert above the form, confirmation in a dialog.
- Creation may use an in-panel form or a drawer for up to four fields the user must fill in, excluding prefilled and optional fields. Use a standalone page above that limit. Form dialogs are only for edits of up to four fields. See `references/feedback.md` (ADR 0033).
- Corners: 6px on controls and panels, 8px on dialogs, from the theme.
- Blocks stack 24px apart. Side by side only through `app-grid`, in halves, thirds or quarters; narrow windows fall back to one column by themselves.
- Within the centred page frame, left-align content except `nz-result`, `nz-empty`, spinners and the right-hand `formActions` area.
- No emoji, gradients, decorative icons, statistic cards nobody asked for, eyebrow labels, or adjectives in place of facts.
