-- +goose Up
-- Administrators now manage display names; logging in no longer
-- overwrites them with the Google account's name.
COMMENT ON COLUMN platform_user.display_name IS '顯示名稱，由管理員設定與修改。第一次登入時自動建立的使用者取 Google 帳號的名稱；管理員預先建立的使用者保留管理員設定的名稱。之後登入不會覆寫';

-- +goose Down
COMMENT ON COLUMN platform_user.display_name IS '顯示名稱，登入時由 Google 帳號更新';
