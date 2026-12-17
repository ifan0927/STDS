# 0009 登入與 session

狀態：**完成**（以真實 Google 帳號手動登入待使用者確認）

## 背景

只有公司內部人員能登入，使用 Google Workspace；權限由系統自己管理。登入狀態的有效期要短，Google 帳號停用後要很快失效。自動化測試不能真的走 Google。

## 決定

- 後端處理 OpenID Connect 授權碼流程（`/auth/login`、`/auth/callback`、`/auth/logout`），使用 go-oidc 與 golang.org/x/oauth2，帶 state、nonce、PKCE。
- 允許的網域以 `GOOGLE_ALLOWED_DOMAINS` 設定（可多個）；ID token 的 `hd` 與 email 網域都要在清單內，且 `email_verified` 為真。
- 任何允許網域的帳號第一次登入時自動建立使用者，**沒有任何角色**；由管理員指派角色。
- 第一個管理員：`BOOTSTRAP_ADMIN_EMAILS` 列出的人登入時，若系統沒有任何管理員，給予 `admin` 並寫稽核紀錄。已有管理員後此設定不再生效。
- Session 存在資料庫，cookie 只放隨機 token（資料庫存雜湊），HttpOnly、SameSite=Lax、HTTPS 時加 Secure。
- 有效期：登入後最長 8 小時、閒置 1 小時失效；每 15 分鐘以 Google refresh token 確認帳號仍有效，Google 回覆帳號無效時撤銷該使用者所有 session。Google 暫時無法連線時 session 繼續使用，下一個請求再確認。
- Refresh token 以 AES-256-GCM 加密後存放，金鑰 `TOKEN_ENCRYPTION_KEY` 不進資料庫。
- 測試用登入替身 `POST /auth/test-login`：只在帶 `testlogin` build tag 的執行檔中存在，且 `APP_ENV` 必須是 development 或 test。替身建立的 session 標記為 `test`，不含替身的執行檔一律拒絕這類 session。

## 理由

- 用成熟的 OIDC 函式庫驗證 ID token，不自行實作 JWT 驗證。查證（2026-12-17）：go-oidc v3.22.0（主線最後推送 2026-12-03）、golang.org/x/oauth2 v0.38.0（2026-11-09）。
- 伺服器端 session 可以立即撤銷（登出、停用、Google 帳號失效）；放棄純 JWT cookie（無法撤銷）。
- 替身用 build tag 隔離：正式執行檔裡根本沒有這段程式，設定錯誤也打不開。
- 代價：每個請求更新一次 session 的最後使用時間；refresh token 需要使用者第一次登入時同意離線存取。

## 如何由機器強制

- `internal/platform/domain` 測試：網域與 email 驗證規則、初始管理員條件、session 時效判斷。
- `internal/platform/api` 測試：登入流程（state 不符、網域不符、帳號停用、缺 refresh token）、閒置失效、Google 帳號失效時撤銷所有 session、Google 無法連線時保留 session、登出、不含替身的執行檔拒絕 `test` session。
- `internal/server` 測試，兩種 build 都在 `make check` 執行：不含替身的執行檔在任何環境都無法啟用替身；含替身的執行檔在 production 無法啟用。驗證紀錄（2026-12-17）：分別移除兩道檢查，對應測試皆失敗。
- 整合測試：使用者建立與綁定、其他 Google 帳號無法接管同一個 email、refresh token 不以明文存放、經替身登入後呼叫 API。
