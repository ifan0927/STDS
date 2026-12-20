# 0002 Migration 工具

狀態：**完成**

## 背景

migration 是 schema 的唯一來源，已合併的 migration 只新增、不修改。需要一個工具執行 migration，產生 schema 文件（6.9）時也要用它把空資料庫建到最新。

## 決定

- 使用 **goose**（`github.com/pressly/goose/v3`），以 Go `tool` 指令釘在 `backend/go.mod`，不另外安裝。
- migration 放在 `backend/migrations/`，一律是純 SQL 檔，以 `-- +goose Up` / `-- +goose Down` 分段。
- 檔名用時間戳記前綴（goose 預設），避免平行分支編號衝突。

## 理由

- 純 SQL，可以直接審；sqlc（ADR 0003）能直接讀 goose 格式當 schema。
- 可以當 Go 函式庫嵌入，之後部署可以由同一份映像檔執行 migration。
- 放棄 dbmate（嵌入 Go 不自然）、golang-migrate（up/down 分檔、失敗後的 dirty 狀態要手動處理）。Atlas 部分功能要付費，未採用。
- 查證（2026-12-17）：v3.30.2 於 2026-11-25 發布，主線最後推送 2026-12-15，未封存。

## 如何由機器強制

- CI 快段以 `scripts/ci/migrations-immutable.sh` 比對基準提交與 HEAD 的 `backend/migrations/`，修改、改名或刪除已合併的 migration 就失敗。
- CI 快段在空資料庫執行 `make migrate`，確認所有 migration 都能套用。
- 2026-12-19 在暫存副本從同一基準分別提交三種變更，執行上述腳本。修改、刪除已合併的 migration 均失敗（結束碼 1），新增 migration 通過（結束碼 0）。
- 6.15 清單另列 CI 層級的驗證：故意修改已合併的 migration，確認 CI 失敗。

- 2026-12-20 補記（#67）：在不合併的測試 PR [#71](https://github.com/ifan0927/STDS/pull/71) 的 `46f32eb` 驗證（[執行紀錄](https://github.com/ifan0927/STDS/actions/runs/50636097305)）。只在已合併的 `20261217000001_platform_audit_log.sql` 加一行 SQL 註解。快段「產生物一致性」通過，只有「已合併的 migration 不得修改」失敗，列出該檔。
