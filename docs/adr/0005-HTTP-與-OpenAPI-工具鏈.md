# 0005 HTTP 與 OpenAPI 工具鏈

狀態：**完成**

> 2026-12-18 補記（人員管理切片）：orval 產生 Angular client 與 zod 結構描述，`make generate` 一併執行，版本釘在 8.54.0。擁有者決定：表單**不在前端以 zod 驗證**，送出後顯示後端回傳的欄位錯誤（domain 的中文訊息），輸入框只以合約產生的長度常數設定 `maxlength`；zod 目前只用於讀取 Problem 回應。MSW mock 暫不產生，需要時再加。

> 2026-12-21 補記（原型走查）：標明「原型走查」的前端 issue 先用真實頁面和固定資料做原型，開 draft PR，由儲存庫擁有者親自走查。只有擁有者能判定走查通過。通過後才由同一個故事的後端 issue 撰寫 OpenAPI 合約，與後端實作在同一個 PR 合併，因為合約新增操作時，後端必須同時有對應的處理程式才能編譯。後端 PR 合併後，回到原來的前端 draft PR 接上產生的 client、移除走查用的固定資料，不另開 PR。頁面只透過產生的 client 取資料，且 `frontend/src/app/` 不留任何走查用的固定資料，才轉為可審閱。走查不產生 MSW mock。

> 2026-12-21 補記（前端合約檢查）：2026-12-18 補記中「表單不在前端以 zod 驗證」、「zod 目前只用於讀取 Problem 回應」及欄位錯誤皆為 domain 中文訊息的說法由 [0031](0031-前端合約檢查.md) 取代。送出後仍顯示後端回傳的欄位錯誤，合約中介軟體回覆的是通用訊息。其餘內容仍有效。

## 背景

API 合約先行：先寫 OpenAPI，再產生伺服器介面、前端 client、表單驗證、mock。偏好標準函式庫與最少相依。

## 決定

- 合約：`api/openapi.yaml`，唯一來源。
- 路由：標準函式庫 `net/http.ServeMux`，不引入路由套件。
- 伺服器端：**oapi-codegen**（strict server、std-http）產生介面；請求驗證用 **kin-openapi** 的 middleware。
- 前端：**orval** 產生 Angular HttpClient 服務、zod 結構描述（表單驗證）、MSW mock。
- 合約 lint：規則以 Spectral 格式撰寫，由 **vacuum** 執行。
- 破壞性變更：**oasdiff** 比對 PR 與 base 的合約。
- Go 工具以 `go tool` 釘版本；orval 釘在 `frontend/package.json`。

## 理由

- oapi-codegen 產生的介面小、可讀；放棄 ogen（產生碼量大、慣例特殊，審閱成本高）。
- orval 一次涵蓋 client、表單驗證、mock；放棄 openapi-generator（需要 Java、另找驗證與 mock）、hey-api（尚未 1.0）。
- vacuum 是 Go 單一執行檔、相容 Spectral 規則；若遇到不支援的自訂規則，同一份規則可改用 Spectral 執行。
- 查證（2026-12-17）：oapi-codegen v2.9.0（2026-11-21）、kin-openapi v0.154.0（2026-12-08）、orval v8.53.0（2026-12-11）、vacuum v0.43.2（2026-12-15）、oasdiff v1.46.0（2026-12-16），皆未封存。

## 如何由機器強制

- `make generate` 產生伺服器介面與前端 client。CI 的「產生物一致性」步驟重新執行 `make generate`，有差異就失敗。
- 前端 lint：只能透過產生的 client 呼叫後端（6.7）。
- CI 快段以 `make check` 執行 `go tool vacuum lint`，規則見 [0020](0020-API-慣例.md)。
- CI 快段執行 `scripts/ci/contract-breaking.sh`，以 `go tool oasdiff` 比對 HEAD 與 base 的共同祖先。oasdiff 回報的每項破壞性變更都必須和 `api/acknowledged-breaking-changes.txt` 的某一行完全相同，否則失敗並印出該行。腳本先執行 `oasdiff validate`，其中一份合約有錯誤等級的問題就失敗，警告不擋。工具失敗或報告無法逐項解讀時也失敗。`api/oasdiff-severity.txt` 把部分 oasdiff 有回報但預設放行的欄位、結構、媒體型別與端點移除提高為錯誤。樣本測試在 `contract_breaking_test.go`，已知的漏報與誤報見 D-017、D-019。
- 2026-12-19 `TestContractLint` 33 案全數通過，逐條停用與合約違規紀錄見 [0020](0020-API-慣例.md)。
- 2026-12-19 `TestContractBreaking*` 全數通過。在暫存副本提交移除 `Me.displayName` 的變更，執行 `scripts/ci/contract-breaking.sh` 與原提交比對，結束碼為 1，印出下列確認行。將該行原樣加入 `api/acknowledged-breaking-changes.txt` 並提交後，與同一基準比對通過（`contract-breaking: ok`）。

  ```text
  GET /me removed the required property `displayName` from the response with the `200` status
  ```
- 驗證：6.15 的「改了合約卻沒重新產生 client」故意違反一次。

- 2026-12-20 補記（#67）：在不合併的測試 PR [#71](https://github.com/ifan0927/STDS/pull/71) 的 `c0cb9f6` 驗證（[執行紀錄](https://github.com/ifan0927/STDS/actions/runs/50635674200)）。只改 `listUsers` 的摘要，不重新產生 client。本機 vacuum 與破壞性變更檢查通過。CI 只有快段「產生物一致性」失敗，列出 `frontend/src/app/api/generated/` 下的 `client/platform/platform.service.ts`、`zod/platform/platform.zod.ts` 及後端的 `backend/internal/apigen/apigen.gen.go`。
