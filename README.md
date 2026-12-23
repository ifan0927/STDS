# STDS

STDS 是公司員工處理包租代管與代書業務的內部系統。前端使用 Angular，後端使用 Go，資料庫使用 PostgreSQL。

## 名詞

- 功能區塊：做什麼。
- 步驟：每個區塊分成數輪。一輪做區塊裡可以單獨驗收的一小段，走一次 ① 到 ④；區塊清單上的內容都驗收過，區塊才算完成。怎麼分輪在每個區塊開始時決定，不寫進 README。
  - ① 需求與規則：逐條確認這一輪的候選規則，擁有者確認的才寫進 `docs/rules/`。
  - ② 畫面與合約：用真實頁面加固定資料做原型，擁有者走查後才定 API 合約。
  - ③ 開發：依 issue 實作，一張 issue 一個 PR。
  - ④ 驗收：擁有者用手寫的種子資料驗收。
- 回顧：每個區塊結束時回顧一次做法。
- milestone：只是 GitHub 的分組標籤。

## 區塊清單

| 順序 | 區塊 | 內容 | 模組 | 依賴 |
| --- | --- | --- | --- | --- |
| 2 | 租約與收款 | 物業與房間、租約與房客、租金／押金／電費收款、退租結算、電表抄錄、電費總表、房客通訊錄、簡單待辦、收據與退租結算文件 | `leasing` | #77、身分證字號加密的 ADR |
| 3 | 包租代管帳務 | 物業支出登錄、付給房東的款項、物業收支表、每月報表 | `leasing` | 區塊 2 |
| 4 | 案件管理 | 案件主檔、進度與進度的附件、案件收支、依客戶結案、逾期自動標成「過期」並以 Email 通知、案件文件 | `scrivener` | #77、選定寄信服務（D-025、D-035） |
| 5 | 內部手冊 | 標準作業手冊的閱讀與維護 | `platform` | 無 |
| 6 | 員工入口與通知 | 入口頁整合各區塊的資料：系統算出的待辦（例如租約快到期、租金未收、案件快到期或已過期）、行事曆，以及各區塊功能確定後適合放在入口的整合資料；每個人自行設定是否收 Email 通知 | `platform` | 區塊 2、3、4 |
| 之後 | 代書作業 | 取代代書作業的 VB 程式 | `scrivener` | 區塊 4 |

編號 1 不再使用，區塊 2 到 5 的編號維持不變。

正式環境在區塊 2 到 6 都通過驗收後才建立（D-023）。

## 不做

- 業主登入。
- 營收管理（營收專案、零用金、公司收支表與損益表、印花稅申報明細）：公司已改用其他軟體。
- 會計科目管理與總帳：收支類別用各模組的固定清單。
- 網路硬碟。
- 獨立的行事曆（自建活動、外部行事曆匯入）：行事曆由員工入口彙整。
- 獨立的討論版，以及掛在各對象底下的通用討論：案件的進度紀錄屬於案件管理。
- 獨立交辦與指派給人的待辦：入口的待辦由系統依資料算出；區塊 2 的簡單待辦只記要做的事、所在的物業或房間、做了沒，不指派給人。
- 對外公司網頁（消息、自訂頁面、電子報、常見問答、好站連結、聯絡表單）。
- 站內信、全站搜尋、佈景與站台管理工具。

## 需要的工具

- [mise](https://mise.jdx.dev/)：固定 Go、Node 與 golangci-lint 版本（見 `mise.toml`），並已在 shell 啟用。
- Docker（含 Compose）：本機 PostgreSQL。
- GNU Make。

## 第一次啟動

```sh
mise install                    # 安裝 mise.toml 指定的工具
(cd frontend && npm ci)         # 安裝前端相依
make db-reset                   # 重建本機資料庫、執行 migration（目前尚無假資料）
test -e .env || install -m 600 .env.example .env
```

依照 `.env.example` 的註解填妥 `.env`，再啟動服務。

```sh
make dev                        # 啟動本機資料庫、後端與前端
```

- 後端：<http://localhost:8080/healthz>
- 前端：<http://localhost:4200/>
- 本機資料庫：`postgres://stds:stds@localhost:55432/stds`（僅供開發）

`make dev` 以 Ctrl-C 停止後端與前端；資料庫容器另以 `make dev-down` 停止，資料保留。

## 常用指令

| 指令 | 用途 |
| --- | --- |
| `make check` | 每次推送前執行格式、型別、lint 與快速測試。 |
| `make pr-check` | 每次推送前執行，以本機的 `origin/dev` 為基準檢查已提交的變更。執行前先自行 `git fetch`。 |
| `make test` | 執行後端與前端測試，含使用全新測試資料庫的整合測試。改動 `backend/` 時須在推送前執行。 |
| `make e2e` | 使用全新資料庫執行端對端測試與截圖比對。需要 Docker。 |
| `make generate` | 重新產生所有衍生檔案。需要 Docker。 |
| `make migrate` | 對本機資料庫套用尚未執行的 migration。 |
| `make jobs` | 在本機資料庫執行所有背景工作一次。 |
| `make db-reset` | 重建本機資料庫、執行 migration，有假資料時一併載入。 |
| `make legacy-sample-import` | 啟動本機 MariaDB 並匯入去識別化樣本（預設 `../stds_old/xoops_db.sql`，可指定 `LEGACY_SAMPLE` 和 `LEGACY_PORT`）。用 `make legacy-sample-remove` 刪除容器與資料。 |
| `make help` | 列出有說明的 Make 目標。 |

## 文件

- [架構決定](docs/adr/)
- [業務規則](docs/rules/)
- [延後事項](docs/deferred.md)記錄延後原因、觸發條件與來源。
- [畫面慣例](docs/ui-conventions.md)提供規格索引與截圖指引。
- [維運手冊](docs/runbook/)（目前尚無手冊）
- [自動產生的文件](docs/generated/)（勿手改）
- [AGENTS.md](AGENTS.md)說明代理程式的工作流程、檢查與審閱要求。
