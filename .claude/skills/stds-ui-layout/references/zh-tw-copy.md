# Traditional Chinese typography and wording

## Where screen text belongs

1. Keep labels, titles and hints used on one screen in its HTML. See the email field's `nzExtra` in `user-form-page.html`.
2. Write shared text once in a template, an enum label map or a fixed message in `core/`. Both `UserFormPage` and `UserListPage` use `savedMessage` from `core/saved-message.ts`.
3. Put text needed by page TypeScript in named constants at the top of the file. Use named functions there for sentences with names or numbers. See `deactivateConsequence` and `deactivateQuestion` in `user-list-page.ts`.
4. Do not create a central text resource or add i18n. For example, `user-list-page.html` supplies its own `emptyText` directly to `app-list`.

Use `pageNames` from `core/shared-text.ts` for menu entries, browser tab titles, page headings and buttons that match a page name exactly. Append ` | STDS` only in the route title. Use `common` from the same file for shared controls and loading text. When a second screen needs the same common wording, add it to `common` and update both screens. Keep field labels and whole hints local. Keep enum labels in their feature's map, such as `pages/facilities/facility-labels.ts`.

`scripts/check-ui-rules.mjs` reads these two sets of labels and rejects exact copies in hand-written HTML and TypeScript under `src/app/`, including inline templates, bindings and tab titles after removing the suffix. It ignores comments, tests, generated code and matches inside longer sentences.

ESLint's `no-restricted-syntax` checks class bodies in pages, layout, templates and core for Chinese characters and full-width punctuation in strings and template literals. Specs are exempt.

## Typography

- `index.html` has `lang="zh-Hant-TW"`. Keep it: ng-zorro's font stack names no Chinese font, so the browser picks one by language (PingFang TC on macOS, Microsoft JhengHei on Windows, Noto Sans CJK TC on Linux). Without the tag some characters come out in Simplified or Japanese forms.
- Do not add fonts or change the stack.
- Sizes in use: body 14px with line-height 1.5715 (ng-zorro); page title 20px/600; panel title 16px (ng-zorro card); 12px only where ng-zorro uses it (tags, hints). Do not introduce other sizes.
- Emphasis by weight (600) only. No italics (Chinese has none), no letter-spacing, no all-caps English.
- Digits are tabular already (`font-variant: tabular-nums` on `body`); number columns line up when right-aligned.
- Line length for running text (hints, alert descriptions): about 35 to 45 Chinese characters; the 640px form width gives that.
- Half-width digits and Latin letters; full-width Chinese punctuation（，。、：；？「」（））. No space between Chinese and Latin/digits in labels (`共 44 筆` with spaces around a number is the one house exception, as in existing screens).
- Dates `2026-12-18`, date-times `2026-12-18 11:35`, periods `2026-11-01 至 2027-01-31`, amounts `$12,000`, negative `-$500`: only through `core/format.ts`. No 民國 years on screen (printed documents keep them), no `NT$`, no `元` after an amount unless the reviewer asks.
- Labels are nouns without a trailing colon (ng-zorro adds it in forms and descriptions).
- Lists in a cell use `、` between items.

## Wording

Write like a well-made company form: formal, short, concrete. No small talk, no selling, no technical terms.

- Buttons: a verb, or verb + noun: `儲存`, `新增人員`, `停用`, `返回清單`. Not `確定`, `提交`, `立即…`, `點此…`.
- Titles: the thing or the task: `人員管理`, `編輯人員`. No slogans.
- Subtitles and hints: a fact. `共 44 筆`. `已登入過的人員，email 隨 Google 帳號同步，無法修改`.
- Empty: what was looked for. `沒有符合條件的人員`.
- Rules on a value: `須為`, `不可`, `最多`. `月租金須為大於 0 的整數`, not `要是整數`.
- Errors: what failed, why if known, what to do. Prefer the backend's message.
- Confirm: question with the object, then the consequence.
- Success: `已` + what happened: `已儲存`, `已停用 王小明`.
- `您` at most once in a message, and only where leaving it out reads oddly; `請` once per sentence at most. No `感謝您的耐心`, no apologies.
- No exclamation marks, no `～`, no emoji, no `…` except `載入中` style ng-zorro texts.
- None of: 輕鬆、一鍵、智慧、全方位、高效、便捷、強大、完美、快速上手.

| Place | Do not write | Write |
|---|---|---|
| Subtitle | 輕鬆管理您的所有人員資訊 | 共 44 筆 |
| Empty | 哎呀，這裡空空如也～ | 沒有符合條件的人員 |
| Error | 糟糕！發生了一些問題，請稍後再試！ | 無法載入人員清單，請稍後再試。 |
| Confirm | 您確定要執行此操作嗎？此操作不可逆！ | 確定要停用 王小明 嗎？／停用後此人會立即被登出。 |
| Button | 立即提交 | 儲存 |
| Field hint | 沒填時用名稱顯示 | 未填寫時，以名稱顯示 |
| Unknown outcome | 處理中，請耐心等候… | 無法確認是否已新增 |
| Hint | 請輸入有效的電子郵件地址以便我們聯繫您 | 公司 Google 帳號的 email |

## Taiwan terms

Use the right-hand word. The left-hand ones are mainland usage and read as foreign here.

| Not | Use | Not | Use |
|---|---|---|---|
| 默認 | 預設 | 保存 | 儲存 |
| 信息 | 資訊／訊息 | 提交 | 送出 |
| 數據 | 資料 | 刷新 | 重新整理 |
| 用戶 | 使用者（或具體角色：人員、房客） | 加載 | 載入 |
| 登錄／退出 | 登入／登出 | 搜索 | 搜尋 |
| 設置 | 設定 | 導出／導入 | 匯出／匯入 |
| 創建 | 新增／建立 | 列表 | 清單 |
| 菜單 | 選單 | 彈窗 | 對話框 |
| 文件（file） | 檔案 | 字段 | 欄位 |
| 賬號 | 帳號 | 獲取 | 取得 |
| 服務器 | 伺服器 | 實時 | 即時 |
| 網絡 | 網路 | 激活 | 啟用 |
| 視頻 | 影片 | 打印 | 列印 |
| 質量 | 品質 | 短信 | 簡訊 |
| 地址簿／通訊錄 | 通訊錄 | 返回上一級 | 返回 |

Domain words follow what the company's people say and what existing screens use (人員, 房客, 物業, 租約, 帳務, 代書). When unsure which word the business uses, ask; do not pick a synonym per screen.

One word per meaning. When a screen needs one of these, use this word:

| Meaning | Use |
|---|---|
| Meter reading page | `電表抄錄` |
| How often a meter is read | `抄表週期` |
| This period / the one before | `本期`／`上期` |
| Money not received (no other word for debt) | `未收` |
| Payment status | `未到期`, `今日到期`, `逾期 3 天`, `部分已收`, `已收`, `已結清`, `押金抵扣` |
| Due date of rent / of electricity | `應繳日`／`繳費期限` |
| Refund status | `待退`／`已退` |
| Change an amount or the rent / change a payment cycle or a setting | `調整`／`變更` |
| Redo a move-out settlement | `重新結算` |

ng-zorro's own texts (pagination, empty, OK/Cancel) are set to `zh_TW` in `app.config.ts`; do not retype them.
