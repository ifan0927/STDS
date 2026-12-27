# Colour and shape

All colours, and the few shape values listed below, come from one file, `frontend/src/theme.less`. It replaces ng-zorro's prebuilt stylesheet in `angular.json` and needs the `less` dev dependency. Nothing else in the project names a colour.

## How the file is built

| Layer | What | Who may use it |
|---|---|---|
| 1. Primitives | `@stds-primary-50…950` (indigo, OKLCH hue 264) and `@stds-neutral-0…950` (13 steps, faintly cool) | only layer 2 |
| 2. Semantic | ng-zorro's own theme variables (`@primary-color`, `@text-color`, `@component-background`, `@border-color-base`…) set from primitives | ng-zorro's components, automatically |
| 3. For templates | CSS custom properties in `:root`: `--stds-surface`, `--stds-selected`, `--stds-line`, `--stds-radius` | template CSS, through `var(...)` |

ng-zorro already has a component layer below its theme variables, so there is no fourth file, no Style Dictionary and no Tailwind.

Steps were computed in OKLCH with even lightness steps and written as hex, because Less cannot compute OKLCH. A step is never adjusted by eye.

## Roles

| Role | Value | Step |
|---|---|---|
| Page background | `#edeff3` | neutral-150 |
| Surface: panels, sider, top bar, inputs, menus | `#f8fafe` | neutral-50 |
| Table header, hover rows | `#f2f4f9` | neutral-100 |
| Border of controls; hairline between regions (`--stds-line`) | `#d5d7db` | neutral-300 |
| Lines inside a component (table rows, dividers) | `#e6e8ec` | neutral-200 |
| Text | `#191b1d` | neutral-900 |
| Headings | `#0c0d10` | neutral-950 |
| Secondary text | `#616367` | neutral-600 |
| Accent: primary button, link, selected menu entry, focus | `#3461c9` | primary-600 |
| Accent hover / pressed | `#5080eb` / `#254ba5` | primary-500 / 700 |
| Selected menu entry background | `#f3f7fe` | primary-50 |
| Selected list row background (`--stds-selected`) | `#e5edfe` | primary-100 |
| Success, warning, error | ng-zorro's defaults | not ours yet |
| Dimming behind a dialog | neutral-950 at 45% | `@modal-mask-bg` |

## Shape

| What | Value |
|---|---|
| Controls, tags, panels, tables (`@border-radius-base`, `--stds-radius`) | 6px |
| Dialogs (`@modal-border-radius`) | 8px |

These two radii are the only non-colour values in the theme. Shadows stay ng-zorro's and appear only on things that float above the page (dialogs, dropdowns, messages); regions of the page itself use the hairline.

The dimming stays at 45%: at that strength the dialog stands about 3:1 against what is behind it, which is what makes the page read as inactive. At 35% it is 2.3:1 and at 25% 1.8:1.


The surface is a soft white, not `#ffffff`, on purpose: people look at these screens all day.

## Proportion

Roughly 60% page background and surface, 30% text and lines, 10% or less accent. Use the accent only for primary buttons, links, the selected menu entry, the selected list row and focus. When users select on the left and act on the right, allow at most one primary button per right-hand panel. On other screens, allow at most one per screen. Flag other uses such as coloured panels, tinted headings or decorative coloured icons.

Row actions use neutral default buttons. Reserve red (`nzDanger` and the matching confirmation) for irreversible actions such as deletion or actions that immediately affect others, such as signing someone out by deactivating their account. Keep reversible facility and room deactivation neutral.

For navigation and status, the accent means "you can act here / you are here", and status colours mean a state (`success` in effect, `warning` waiting or overdue by up to 30 days, `error` failed or overdue by more than 30 days, `processing` running, `default` ended). Never use a colour to decorate or to tell sections apart.

## Rules

1. No colour value (`#hex`, `rgb()`, `hsl()`, `oklch()`, a named colour) anywhere except `src/theme.less`. Template CSS that needs a colour uses a `--stds-*` property; if none fits, stop and ask rather than adding one.
2. `theme.less` sets colours, the two radii above and the dialog dimming. No font size, spacing, shadow depth or animation variables, and no further radii.
3. Do not add a second accent, a brand gradient, or a dark mode. The scales have room for a dark mode; it is a separate decision.
4. Do not pick `nzColor` values outside the five status names, and no preset hues (`magenta`, `geekblue`…) or hex in `nzColor`.
5. A change to any step or mapping needs the reviewer, new screenshots of every screen, and the contrast table below recomputed.

## Contrast (WCAG 2.1)

Normal text needs 4.5:1; large text, control boundaries and focus indicators need 3:1.

| Pair | Ratio | |
|---|---|---|
| Text on surface | 16.5 | pass |
| Headings on page background | 16.9 | pass |
| Secondary text on surface / on page background | 5.8 / 5.2 | pass |
| White on accent (primary button) | 5.7 | pass |
| Accent on surface (links) | 5.4 | pass |
| Accent on selected background (menu) | 5.3 | pass |
| Text on selected list row | 14.7 | pass |
| White on accent pressed | 8.0 | pass |
| White on accent hover | 3.7 | below 4.5 while hovering only |
| Dialog surface against the dimmed page | 3.1 | pass (3:1) |
| Danger link `#ff4d4f` on surface | 3.1 | below 4.5: ng-zorro default |
| Success tag text on its background | 3.4 | below 4.5: ng-zorro default |
| Warning tag text on its background | 2.8 | below 4.5: ng-zorro default |
| Control border on surface | 1.4 | below 3: ng-zorro default |
| Placeholder on surface | 1.8 | below 4.5: ng-zorro default |

The rows marked "ng-zorro default" are known and not yet decided. Do not fix them on your own; do not make them worse (no lighter text, no status meaning carried by colour alone: a tag always has its word).

To check a pair you changed, compute it in a shot test from `getComputedStyle(...).color` and `backgroundColor` rather than judging by eye.
