# STDS

公司內部營運系統（包租代管、代書）。後端 Go、資料庫 PostgreSQL、前端 Angular。

## 需要的工具

- [mise](https://mise.jdx.dev/)：固定 Go 與 Node 版本（見 `mise.toml`），並已在 shell 啟用。
- Docker（含 Compose）：本機 PostgreSQL。
- GNU Make。

## 第一次啟動

```sh
mise install                    # 安裝 mise.toml 指定的 Go、Node
(cd frontend && npm ci)         # 安裝前端相依
make db-reset                   # 起本機資料庫、跑 migration、載入假資料
make dev                        # 啟動後端與前端
```

- 後端：<http://localhost:8080/healthz>
- 前端：<http://localhost:4200/>
- 本機資料庫：`postgres://stds:stds@localhost:55432/stds`（僅供開發）

`make dev` 以 Ctrl-C 停止後端與前端；資料庫容器另以 `make dev-down` 停止，資料保留。

## 常用指令

| 指令 | 用途 |
| --- | --- |
| `make check` | 格式、型別、lint、快速測試。推送前跑。 |
| `make test` | 全部測試。 |
| `make generate` | 重新產生所有由來源產生的檔案。需要 Docker。 |
| `make migrate` | 對本機資料庫套用尚未執行的 migration。 |
| `make jobs` | 在本機資料庫執行所有背景工作一次。 |
| `make db-reset` | 重建本機資料庫並載入假資料。 |
| `make legacy-sample-import` | 啟動本機 MariaDB 並匯入去識別化樣本（預設 `../stds_old/xoops_db.sql`，可指定 `LEGACY_SAMPLE` 和 `LEGACY_PORT`）。用 `make legacy-sample-remove` 刪除容器與資料。 |
| `make help` | 列出所有指令。 |

## 文件

- 架構決定：`docs/adr/`
- 業務規則：`docs/rules/`
- 產生的文件（勿手改）：`docs/generated/`
