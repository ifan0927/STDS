# 0011 application 層的例外與結構檢查

狀態：**完成**（取代 0008「如何由機器強制」的矩陣測試與形狀測試，以及矩陣的 `Action → []Role` 形狀）

> 由 [0018](0018-人員管理的權限與帳號規則.md) 取代：矩陣每列改為 `{Roles, AllActors, Audit}`；「系統初始化」類別擴大為系統自行記錄的操作，加入 `platform.user.first_login`（執行者 `system:login`）。其餘決定不變。

## 背景

所有寫入都應該經過 use case 框架（權限、單一交易、稽核）。實際上登入、初始管理員授權、撤銷 session 與測試登入替身都在 api 層自己開交易、自己寫稽核，因為它們沒有已登入的執行者，過不了權限檢查。原本的形狀測試只看語法，可以用具名函式型別、匯出變數、介面或建構函式繞過；權限矩陣測試只看得到 catalog 手動列出的服務，角色清單從矩陣反推，也不驗證稽核。

## 決定

- 沒有執行者的操作是**例外操作**（`usecase.NewExempt`）：不檢查權限，其餘與 use case 相同——寫入在框架開的單一交易內，稽核由框架寫。交易前的外部呼叫（向 Google 換 token、確認帳號）放在 prepare 階段，不佔用交易。
- 例外只有兩類，列在 `permissions.go` 的封閉清單：
  - **未登入者操作**：開始登入、完成登入、檢查 session、登出、測試登入替身。
  - **系統初始化**：授予第一個管理員，稽核的執行者記為 `system:bootstrap`。
- 例外只能在 platform 模組的 application 套件建立。新增例外要改 `permissions.go`（受保護路徑）與 `internal/catalog` 自己的核准清單，並新增 ADR。
- 矩陣每一列是 `{Roles, Audit}`：每個操作必須明確宣告 `Audited` 或 `NotAudited`，沒有預設值；可指派的角色另列一張清單。宣告與實作不符的操作在建立時標記為無效，執行一律失敗。
- api 層只處理 HTTP（cookie、轉址、日誌），不持有 store、交易或稽核；`usecase.Deps` 不透明，application 程式碼拿不到交易與稽核的 port。

## 理由

- 例外仍走框架，交易與稽核只有一份實作；放棄「api 層可以直接寫入」的但書（無法限制範圍）。
- 清單放兩處、其中一處在測試：只改一個檔案無法新增例外，兩處都需要擁有者審閱。
- 檢查改用型別資訊（`go/types`，以 `go list -export` 載入，不新增相依套件）：看的是匯出的東西「能不能執行程式」，不是它寫成什麼語法。
- 代價：每個請求的 session 檢查多一次交易開關；開始登入會開一個不寫入的交易。

## 如何由機器強制

- `internal/catalog` 結構檢查（`rules_test.go`，套用於整個模組）：application 套件只能以 `UseCase`／`Exempt` 欄位對外提供操作——不得有 `New*` 以外的匯出函式、匯出方法（含嵌入提升的）、持有函式、介面或型別參數的匯出欄位或變數（穿透具名型別、指標、slice、map、巢狀 struct）；`New*` 只能回傳一個自己套件的 struct，不收 context、不呼叫 port；application 不得使用框架的 port 或自建 `Deps`；api 套件不得提及或呼叫任何 port；use case 只能建在 application 層，例外只能建在 platform 的 application 套件。層別以完整路徑判斷，名稱開頭相同的目錄不會被略過。
- 每條規則在 `rules_samples_test.go` 有違規樣本與合法樣本，規則失效時樣本測試失敗。
- 登記檢查：原始碼中每個 `usecase.New`／`NewExempt` 呼叫都必須出現在 `catalog.Operations` 的結果裡，漏列服務會失敗。
- 權限矩陣測試：每個 use case 以清單上每個角色加一個不在任何一列的角色實際執行（含帶冪等鍵的路徑），放行結果必須等於矩陣；矩陣只能使用清單上的角色；每個操作正好一個 use case；稽核宣告必須與實作一致。
- 例外測試：宣告的清單必須等於核准清單；建立出來的例外必須與清單一一對應。
- `internal/platform/application/usecase` 與 `internal/platform/api` 的測試替身有交易語意：交易外的寫入、用錯 context、稽核失敗後仍留下資料都會失敗。
- 驗證紀錄（2026-12-17）：上述每條規則各停用一次（29 項），樣本測試皆失敗；在真實程式碼各故意違反一次（application 匯出方法、函式欄位、以欄位暴露 store、api 提及 port、api 持有交易、在 server 建立 use case、服務未列入 catalog、兩個 use case 共用操作、稽核宣告不符、矩陣有操作但無 use case、未宣告稽核、未列出的角色、權限檢查一律放行、帶鍵執行略過權限、只在一處新增例外、例外改為不稽核、移除例外但仍建立、以 use case 操作建立例外、檢查 session 時寫入、替身在交易外寫入），測試皆失敗。

- 2026-12-20 補記（#67）：在不合併的測試 PR [#71](https://github.com/ifan0927/STDS/pull/71) 的 `73f7977` 驗證（[執行紀錄](https://github.com/ifan0927/STDS/actions/runs/50635414088)）。在 platform application 新增直接呼叫 `UserStore.UserByID` 的 `ProbeReadUser`，未經框架檢查權限。快段「型別、lint、格式、單元測試」與慢段「全部測試（含整合測試）」的 `TestOperationsStayBehindTheFramework` 均指出只有 `New*` 建構函式可以匯出。
