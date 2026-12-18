# AGENTS.md

給在這個 repo 工作的 agent。只寫從程式碼和 CI 看不出來的事；指令說明見 `README.md` 與 `make help`。

## 工作方式

- 溝通與文件用繁體中文；識別字、程式碼註解、commit 訊息用英文。
- 只做被指派的那一項。不順手重構，不擴大範圍。
- 不確定就問，特別是業務規則。不要猜。
- 同一個問題修了三次還沒解決，就停下來說明狀況。
- 新功能照人員管理的結構寫：後端 `backend/internal/platform/`，前端 `frontend/src/app/pages/users/`。
- 改畫面前先讀 `.claude/skills/stds-ui-layout/SKILL.md`。
- 架構決定在 `docs/adr/`。要改變決定時新增一則 ADR，不改寫舊的。

## 指令

- 推送前跑 `make check`。
- 改了 `api/openapi.yaml`、SQL 查詢或 migration 之後跑 `make generate`，產生的檔案一起 commit。
- `make ui-shots` 要在 repo 根目錄單獨執行，細節見 skill 的 `references/screenshot-loop.md`。
- `make test`、`make e2e`、`make db-reset` 共用同一個本機資料庫，不要在兩個 worktree 同時執行。

## 受保護路徑

清單以 `.github/CODEOWNERS` 為準：業務規則、測試檔、domain 層、migration、OpenAPI、權限矩陣、CI 與 lint 設定、相依套件清單、agent 設定（`.claude/`、`.codex/`、本檔）。

- 修改前先問，說明要改什麼、為什麼。
- 實作階段發現需要改測試、規則或 migration 時，先停下來回報，不要直接改。
- 已合併的 migration 不修改，只新增。

## 禁止

- 推送到 `dev`、合併 PR、部署正式環境。
- 讀取 `.env`、憑證、真實資料檔；連線正式資料庫。
- 為了讓 CI 通過而刪除測試、放寬斷言或加上略過標記。
- 在程式碼、設定檔或 commit 裡寫入密鑰。

## 多個 agent 協作

- 一次只進行一個工作項目或 story。
- 由 coordinator 派工時，實作與審查的 agent 不再啟動其他 agent。
- 寫測試，以及會動到受保護路徑的工作，只由 Claude Code 實作。
- Codex 目前只做唯讀的交叉審。等 `.codex/config.toml` 合併並驗證會擋之後，才可以實作不碰受保護路徑的工作。
- 交叉審由另一家模型進行，只讀不改。審查要對照規則編號與 API 合約，找漏掉的邊界情況、沒有真正驗證到的測試、前端裡的業務邏輯；不提風格意見。
- `docs/phase0-handoff.md` 還在的期間，每個工作項目做完就停下來等審閱，不接著做下一項。
