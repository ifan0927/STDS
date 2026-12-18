# 畫面慣例

畫面的規格只有一份，放在 `.claude/skills/stds-ui-layout/`，這裡不重複：

- `SKILL.md`：專案規則、改畫面前後的流程、自查指令。
- `references/`：版面數值、配色、範本用法、回饋與錯誤提示、截圖檢查表、繁中文案。

決定的由來見 [ADR 0019](adr/0019-前端主題與版面範本.md)。看畫面用 `make ui-shots`（先在 `frontend/` 執行 `npx ng build --configuration development`），截圖在 `frontend/ui-shots/latest/`。
