# 0009 登入與 session

狀態：**完成**

> 由 [0018](0018-人員管理的權限與帳號規則.md) 取代「登入時以 Google 名稱更新顯示名稱」：顯示名稱由管理員管理，登入不覆蓋。測試替身改為拒絕已停用者。其餘決定不變。

> 2026-12-18 補記：`POST /auth/logout` 改為撤銷 session、清除 cookie 後以 303 轉址到 `/login`，前端以一般 HTML form 登出，不經 API client。

## 背景

只有公司內部人員能登入，使用 Google Workspace；權限由系統自己管理。登入狀態的有效期要短，Google 帳號停用後要很快失效。自動化測試不能真的走 Google。

## 決定

- 後端處理 OpenID Connect 授權碼流程（`/auth/login`、`/auth/callback`、`/auth/logout`），使用 go-oidc 與 golang.org/x/oauth2，帶 state、nonce、PKCE。
- 允許的網域以 `GOOGLE_ALLOWED_DOMAINS` 設定（可多個）；ID token 的 `hd` 與 email 網域都要在清單內，且 `email_verified` 為真。email 含控制字元時以 `platform.login_failed` 拒絕，這項檢查在修剪空白與網域檢查之前，對 Google 與測試替身都一樣；名稱的控制字元直接刪除（[0018](0018-人員管理的權限與帳號規則.md)）。
- 任何允許網域的帳號第一次登入時自動建立使用者，**沒有任何角色**；由管理員指派角色。
- 登入、session 檢查、登出與替身都是 application 層的例外操作（見 0011）；api 層只處理 cookie、轉址與日誌。
- 第一個管理員：`BOOTSTRAP_ADMIN_EMAILS` 列出的人登入時，若資料庫中沒有完成紀錄（`platform_admin_bootstrap`，最多一列），在同一個交易寫入完成紀錄、給予 `admin` 並寫稽核紀錄（執行者 `system:bootstrap`）。此機制只生效一次：同時登入時只有一人取得；之後即使所有管理員都被停用或移除，也不再自動授權。判斷只看完成紀錄，不看目前有沒有管理員。恢復方式日後另做管理指令。
- Session 存在資料庫，cookie 只放隨機 token（資料庫存雜湊），HttpOnly、SameSite=Lax、HTTPS 時加 Secure。
- 有效期：登入後最長 8 小時（資料庫 CHECK 與 domain 都強制）、閒置 1 小時失效。每 15 分鐘以 Google refresh token 確認帳號仍有效：
  - 只有 Google 明確拒絕帳號本身（`invalid_grant`、`admin_policy_enforced`）視為帳號無效，撤銷該使用者所有 session。
  - 其他失敗一律視為無法確認：網路錯誤、逾時、5xx、限流（429）、我方 OAuth client 被拒（`invalid_client`、`unauthorized_client`）、無法判讀的回應。session 繼續使用、下一個請求再確認，但最多到上次成功確認後 1 小時，超過就結束該 session。其中 Google 以 4xx 拒絕請求者以 error 等級記錄，提醒維運檢查 OAuth client 設定。
- 更新最後使用時間時一併確認 session 仍未撤銷、未到期；已被撤銷（例如等待 Google 期間被登出）的請求不取得登入身分。時間只會往後更新。
- 對 Google 的每個請求（discovery、金鑰、token 交換、refresh）逾時 10 秒。
- 日誌：登入與 Google 相關錯誤只記錄錯誤種類、狀態碼與請求識別碼，不記錄錯誤訊息或 Google 的回應內容。
- Refresh token 以 AES-256-GCM 加密後存放，金鑰 `TOKEN_ENCRYPTION_KEY` 不進資料庫。
- 測試用登入替身 `POST /auth/test-login`：只在帶 `testlogin` build tag 的執行檔中存在，且 `APP_ENV` 必須是 development 或 test（由 `server.New` 檢查，啟動流程一定經過）。部署用映像檔（測試與正式環境）一律不含 `testlogin` tag；帶 tag 的 build 只用於 CI 端對端測試。替身建立的 session 標記為 `test`；不含替身的執行檔，或含替身但執行時未啟用替身的伺服器，一律拒絕並撤銷這類 session。

## 理由

- 用成熟的 OIDC 函式庫驗證 ID token，不自行實作 JWT 驗證。查證（2026-12-17）：go-oidc v3.22.0（主線最後推送 2026-12-03）、golang.org/x/oauth2 v0.38.0（2026-11-09）。
- 伺服器端 session 可以立即撤銷（登出、停用、Google 帳號失效）；放棄純 JWT cookie（無法撤銷）。
- 替身用 build tag 隔離：正式執行檔裡根本沒有這段程式，設定錯誤也打不開。
- 初始管理員以單列完成紀錄判斷：主鍵讓同時登入自然排隊，只有一筆寫入成功；也避免第一位管理員被停用後，名單上的人自動取得權限。
- Google 暫時故障不應讓所有人被登出，但無法確認的帳號不能無限期使用，因此寬限以上次成功確認起算 1 小時。
- 我方設定錯誤（例如輪換 client secret 時填錯）或限流與帳號無關；若視為帳號無效，會讓所有人在下次確認時被登出。改為無法確認後，安全上限仍由 1 小時寬限保證。
- 代價：每個請求更新一次 session 的最後使用時間；refresh token 需要使用者第一次登入時同意離線存取。

## 如何由機器強制

- `internal/platform/domain` 測試：網域與 email 驗證規則、初始管理員名單比對、session 時效判斷（含 `ExpiresAt` 超過 8 小時仍以 8 小時為限）、Google 無法確認時的 1 小時上限。
- `internal/platform/api` 測試：登入流程（state 不符、他次登入的授權碼、網域不符、帳號停用、同 email 的其他 Google 帳號、缺 refresh token 時交易回復不留資料）、初始管理員只生效一次且只給名單上的人、閒置失效、沒有 refresh token 時撤銷、Google 明確拒絕時撤銷該使用者所有 session、Google 暫時無法連線或拒絕我方請求（`invalid_client`、429）時保留 session 但最多 1 小時、等待 Google 期間被登出的請求不取得身分、日誌不含錯誤訊息、替身未啟用時拒絕 `test` session、替身建立的 session 帶有 `test` 標記。測試用的 store 拒絕交易外的寫入。
- `internal/platform/infrastructure/google` 測試：Google 錯誤分類、錯誤不含回應內容、discovery／token 交換／refresh 逾時。
- `internal/platform/infrastructure/postgres` 測試：panic 時交易回復；巢狀交易以 savepoint 執行，內層失敗不會被外層 commit。
- `internal/server` 測試，兩種 build 都在 `make check` 執行：`server.New` 在不含替身的執行檔任何環境都拒絕啟用替身、在含替身的執行檔只允許 development 與 test；以 production 設定啟動時拒絕並撤銷既有的 `test` session。
- 整合測試（`make test`）：使用者建立與綁定、其他 Google 帳號無法接管同一個 email、refresh token 不以明文存放、撤銷只影響該使用者的所有 session、session 更新不倒退且撤銷或到期後失敗、資料庫拒絕超過 8 小時的 session、多位初始管理員同時第一次登入只產生一位管理員且停用後不再授權、production 設定拒絕資料庫中既有的 `test` session、panic 與巢狀交易回復、稽核表的修改由 trigger 擋下。
- 驗證紀錄（2026-12-17）：單元測試的每道檢查都故意違反一次（移除 panic 回復、巢狀改回直接執行、忽略完成紀錄、忽略替身開關、`server.New` 不呼叫 `CheckTestLogin`、`invalid_grant` 視為暫時錯誤、Google 未列出的回覆視為帳號無效、未知錯誤保留 session、4xx 拒絕不以 error 等級記錄、移除 1 小時上限、記錄錯誤訊息、錯誤保留 oauth2 原始錯誤、移除逾時、忽略更新筆數、移除 8 小時判斷、交換 nonce 與 verifier、替身不回復交易、只撤銷目前 session），對應測試皆失敗。整合測試已由使用者以 `make test` 在本機資料庫執行通過。
- 驗證紀錄（2026-12-17，流程移入 application 層之後）：重新逐項故意違反（忽略完成紀錄、不看名單、授權不寫稽核、略過登入規則、停用者可登入、交換 nonce 與 verifier、不要求同意、替身開關失效、停用者保留 session、到期 session 放行、不再確認帳號、只撤銷目前 session、移除 1 小時上限、無法確認時視為已確認、沒有 refresh token 仍放行、檢查 session 時在交易外寫入、撤銷後仍取得身分、登出不撤銷、4xx 不以 error 記錄、不記錄通知、記錄錯誤訊息、不比對 state、強制同意後仍轉址、不清除失效 cookie、替身不標記 session、替身不給角色、替身在交易外寫入），對應測試皆失敗。
- 手動驗證（2026-12-17）：使用者以 `make dev` 用真實 Google 帳號登入：公司網域帳號登入後 `/api/v1/me` 顯示 admin；非公司網域帳號被導向 `/login?error=platform.login_domain_not_allowed`。

- 2026-12-20 補記（#67）：在不合併的測試 PR [#71](https://github.com/ifan0927/STDS/pull/71) 的 `6502c8b` 驗證（[執行紀錄](https://github.com/ifan0927/STDS/actions/runs/50636570919)）。只放寬 `CheckTestLogin` 讓 production 通過。快段「型別、lint、格式、單元測試」與慢段「全部測試（含整合測試）」均由 `TestTestLoginOnlyInDevelopmentAndTest`、`TestServerRefusesTestLoginOutsideDevelopmentAndTest` 擋下。
  - 另在未修改的程式碼上，以本機開發資料庫、臨時設定、`APP_ENV=production AUTH_TEST_LOGIN=true` 啟動兩種建置，均以結束碼 1 停止。
  - 帶 `-tags testlogin` 回報 `AUTH_TEST_LOGIN is not allowed when APP_ENV is "production"`。
  - 不帶標籤回報 `AUTH_TEST_LOGIN is set but this binary was built without the testlogin tag`。
