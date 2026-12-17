# 0002 Migration 工具

狀態：**未完成**（機器檢查待 6.3 落地）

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

- CI 快段：比對 `backend/migrations/` 相對 `dev` 的變動，出現修改或刪除就失敗（6.3）。
- CI 快段：起空資料庫跑完所有 migration，確認成功（6.3 / 6.9）。
- 驗證：6.15 清單的「修改已合併的 migration」故意違反一次。
