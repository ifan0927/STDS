# Screenshot rubric

Score each picture. 2 = meets the standard, 1 = minor miss, 0 = wrong. Any 0 blocks delivery; a screen passes at 20 of 24 or more. For each item write where you looked and what you saw.

| # | Item | Standard for 2 |
|---|---|---|
| 1 | Alignment | Title text and header actions share a centre line. Title and panels start at the centred frame’s left edge. Inside a panel, filters, table and form fields share one left edge. Page actions end where the panels end. |
| 2 | Spacing | Only 24, 16 and 8 between laid-out things; no two blocks touching; no gap larger than 24 between blocks; in a grid, the gaps across and down are both 24 and the items of a row are equally tall and end on the same right edge as the blocks above and below. |
| 3 | Hierarchy | Within two seconds you can identify the page, where data starts and the main action in each working area. When users select on the left and act on the right, allow at most one primary button per right-hand panel. On other screens, allow at most one per screen. Only primary buttons may stand out more than the title. |
| 4 | Container | All content on panels; every region (sider, top bar, each panel) has its one hairline edge and no shadow; nothing straight on the page background; no panel inside a panel; panels end at the same right edge. |
| 5 | Width | Measure the header and panel widths and both margins within the shell. Check equal margins in every state and full available width up to 690px for one-column forms, 1048px for a form with its read-only result beside it (16 + 8), 1200px by default and 1440px for workbenches. No horizontal page scroll. No input or text line wider than 640px in a form (960 for two columns), and a form's panel no wider than the form; filter controls at their fixed widths except in `app-selectable-list`, where search and filters fill the list width; table exactly as wide as its panel's inside; no grid item so narrow that its values wrap or overflow. |
| 6 | Density | A standard list shows at least 8 rows at 720px; rows with ordinary data are one line high; no column wraps short values (dates, statuses, amounts). The selectable list on the left may be denser than a `small` table. Its template fixes each row at 36px, or 54px with a second line. |
| 7 | Numbers | Amounts, counts right-aligned with their header; digits line up in columns; dates `YYYY-MM-DD`, amounts `$12,000`; missing shown as `—`. |
| 8 | Readability | Nothing clipped without an ellipsis; no text one character per line; no overlapping text; Chinese glyphs are Traditional forms. |
| 9 | States | Every state of the screen has a picture, and each looks deliberate: centred spinner, empty text that names what was searched, error with a cause. Loading does not claim "nothing found". Each message uses the mechanism `feedback.md` gives it: field errors under their fields, one alert above the form, no error in a disappearing message when the person must act. |
| 10 | Not generic | The checklist below passes. |
| 11 | Wording | Passes `zh-tw-copy.md`: Taiwanese terms, no exclamation marks, facts rather than adjectives, buttons are verbs. |
| 12 | Claims | Each change you report is visible at a place you can point to in the picture. |

## Not-generic checklist

Each is yes or no; one "yes" on 1–8 or one "no" on 9–15 makes item 10 score 0.

1. Any emoji?
2. Any gradient, coloured shadow, glow, or decorative background?
3. A panel inside a panel, or records shown as a grid of cards where a table fits?
4. Statistic cards or big numbers nobody asked for?
5. A small label above a heading, an all-caps English label, a `→` in a button, or facts strung together with `·`?
6. A centred block inside the page frame other than a result, an empty state or a spinner?
7. An icon that is neither on a control nor showing a status?
8. Does the number of primary buttons exceed the limit in item 3? Does a secondary button use a fill, or does the accent appear outside primary buttons, links, the selected menu entry, the selected list row or focus?
9. Does every tag show a status value, with at most two in a row?
10. Is every subtitle, hint and description a fact (a number, a date, a condition, a consequence)?
11. Are there at least two different gap sizes between blocks, with the larger between less related things?
12. Does the fixture data look like real work (uneven lengths, a missing value, non-round amounts)?
13. Are sections numbered only where order matters?
14. Is every animation ng-zorro's own?
15. Would a person at this company recognise every label as a word they use?

Why these: models left without direction converge on the same safe choices (identical rounded cards, statistic tiles, eyebrow labels, emoji, even spacing, filler copy), and studies of generated interfaces find them usable but interchangeable, with weak hierarchy and grouping, and with stated design reasons that are often not in the result. In this project the theme is fixed, so the generic look can only enter through structure, spacing, content and wording, which is what the list checks.

## Reviewer's version（審閱者 30 秒版）

1. 標題和右上按鈕在同一條水平線上嗎？
2. 內容都在淺色面板裡，沒有直接貼在灰底上嗎？
3. 篩選條件在同一列、沒有拉滿整行嗎？
4. 表格每列是一行高嗎？短欄位（日期、狀態）有沒有被擠成直排？
5. 金額靠右、數字對得整齊嗎？
6. 表單欄位沒有橫跨整個畫面嗎？
7. 有沒有 emoji、統計卡、多餘的圖示或奇怪的用語？靛藍色是不是只出現在主要按鈕、連結、選中的選單和清單選取列？
8. 空資料、載入中、錯誤各有一張圖，而且文字講得出原因嗎？欄位錯誤在欄位下方、其他錯誤在表單上方嗎？
9. agent 說改了的地方，在圖上找得到嗎？
