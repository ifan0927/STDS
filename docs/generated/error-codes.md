# 錯誤碼清單

> 本檔由 `make generate` 產生，請勿手動修改。來源：各模組 domain 層以 `domain.Define` 登記的錯誤碼。

| 錯誤碼 | 種類 | 訊息 |
| --- | --- | --- |
| `leasing.charge_amount_unchanged` | 輸入不符規則 | 應繳金額沒有變更 |
| `leasing.charge_has_receipts` | 目前狀態不允許 | 此款項已有收款，請先作廢收款紀錄 |
| `leasing.charge_not_found` | 找不到 | 找不到此收款項目 |
| `leasing.deposit_receipt_not_expected` | 輸入不符規則 | 押金為 0，不能記錄收款 |
| `leasing.facility_name_invalid` | 輸入不符規則 | 設施名稱含有無法使用的字元 |
| `leasing.facility_name_required` | 輸入不符規則 | 請輸入設施名稱 |
| `leasing.facility_name_taken` | 目前狀態不允許 | 此清單已有同名的設施 |
| `leasing.facility_name_too_long` | 輸入不符規則 | 設施名稱最多 20 個字 |
| `leasing.facility_not_found` | 找不到 | 找不到設施項目 |
| `leasing.facility_state` | 目前狀態不允許 | 設施項目目前的狀態不允許此操作 |
| `leasing.lease_already_voided` | 目前狀態不允許 | 此租約已作廢 |
| `leasing.lease_billing_months_changed` | 目前狀態不允許 | 此房間的計費月數已變更，請重新確認租金 |
| `leasing.lease_change_outdated` | 目前狀態不允許 | 租約資料已變更，請重新確認變更前後對照 |
| `leasing.lease_cycle_not_priced` | 目前狀態不允許 | 此房間沒有這個繳法的定價，請重新選擇 |
| `leasing.lease_due_not_whole` | 輸入不符規則 | 每期應繳必須是整數元，請調整月租金 |
| `leasing.lease_due_zero` | 輸入不符規則 | 月租金太低，有一期的應繳是 0 元，請調整月租金 |
| `leasing.lease_end_before_start` | 輸入不符規則 | 到期日不可早於起租日 |
| `leasing.lease_has_rent_receipts` | 目前狀態不允許 | 此租約已有租金收款，請先作廢收款紀錄，再作廢租約 |
| `leasing.lease_not_found` | 找不到 | 找不到此租約 |
| `leasing.lease_period_overlap` | 目前狀態不允許 | 此房間在這段期間已有租約 |
| `leasing.lease_property_ended` | 目前狀態不允許 | 此物業已結束代管，不能新增租約 |
| `leasing.lease_rent_unchanged` | 輸入不符規則 | 月租金沒有變更 |
| `leasing.lease_room_inactive` | 目前狀態不允許 | 此房間已停用，不能新增租約 |
| `leasing.lease_room_unknown` | 輸入不符規則 | 找不到此房間，請重新選擇 |
| `leasing.lease_tenant_identity_required` | 輸入不符規則 | 此客戶沒有證號，請先補上客戶資料 |
| `leasing.lease_tenant_phone_required` | 輸入不符規則 | 此客戶沒有電話，請先補上客戶資料 |
| `leasing.lease_tenant_unknown` | 輸入不符規則 | 找不到此客戶，請重新選擇 |
| `leasing.lease_too_long` | 輸入不符規則 | 租期最長 20 年 |
| `leasing.new_tenant_phone_required` | 輸入不符規則 | 請填寫電話 |
| `leasing.no_adjustable_rent_period` | 輸入不符規則 | 所選期別之後都已收款或手動調整過，沒有可以調整的期別 |
| `leasing.party_birth_date_in_future` | 輸入不符規則 | 生日不可晚於今天 |
| `leasing.party_business_id_invalid` | 輸入不符規則 | 統一編號不正確，請確認 |
| `leasing.party_emergency_contact_too_long` | 輸入不符規則 | 緊急聯絡人最多 100 個字 |
| `leasing.party_has_lease` | 目前狀態不允許 | 這位客戶有租約，不能刪除 |
| `leasing.party_identity_not_found` | 找不到 | 此客戶尚未填寫證號 |
| `leasing.party_identity_required` | 輸入不符規則 | 請填寫證號 |
| `leasing.party_identity_taken` | 目前狀態不允許 | 此證號已有客戶 |
| `leasing.party_identity_type_mismatch` | 輸入不符規則 | 證號類別與客戶類別不符 |
| `leasing.party_in_use` | 目前狀態不允許 | 這位客戶是物業的房東或聯絡人，不能刪除 |
| `leasing.party_name_invalid` | 輸入不符規則 | 客戶名稱含有無法使用的字元 |
| `leasing.party_name_required` | 輸入不符規則 | 請輸入客戶名稱 |
| `leasing.party_name_too_long` | 輸入不符規則 | 客戶名稱最多 50 個字 |
| `leasing.party_national_id_invalid` | 輸入不符規則 | 身分證字號不正確，請確認 |
| `leasing.party_not_found` | 找不到 | 找不到此客戶 |
| `leasing.party_occupation_too_long` | 輸入不符規則 | 職業最多 50 個字 |
| `leasing.party_passport_invalid` | 輸入不符規則 | 護照號碼須為 5 到 20 個英文字母或數字 |
| `leasing.party_person_only` | 輸入不符規則 | 只有個人客戶可以填寫此欄位 |
| `leasing.party_phone_invalid` | 輸入不符規則 | 電話只能使用數字、- 與 #，並且至少要有一個數字 |
| `leasing.party_phone_required` | 輸入不符規則 | 這位客戶是物業的房東或聯絡人，至少要留一筆電話 |
| `leasing.party_phone_too_long` | 輸入不符規則 | 電話最多 20 個字 |
| `leasing.party_phones_too_many` | 輸入不符規則 | 電話最多 5 筆 |
| `leasing.party_registered_address_too_long` | 輸入不符規則 | 戶籍地址最多 100 個字 |
| `leasing.party_resident_permit_invalid` | 輸入不符規則 | 居留證號不正確，請確認 |
| `leasing.party_tenant_identity_required` | 輸入不符規則 | 這位客戶有租約，不能清除證號 |
| `leasing.party_tenant_phone_required` | 輸入不符規則 | 這位客戶有租約，至少要留一筆電話 |
| `leasing.property_address_invalid` | 輸入不符規則 | 物業地址含有無法使用的字元 |
| `leasing.property_address_required` | 輸入不符規則 | 請輸入物業地址 |
| `leasing.property_address_too_long` | 輸入不符規則 | 物業地址最多 100 個字 |
| `leasing.property_facility_unavailable` | 輸入不符規則 | 這個設施不能選用，請重新選擇 |
| `leasing.property_in_use` | 目前狀態不允許 | 這個物業還有房間，不能刪除 |
| `leasing.property_name_invalid` | 輸入不符規則 | 物業名稱含有無法使用的字元 |
| `leasing.property_name_required` | 輸入不符規則 | 請輸入物業名稱 |
| `leasing.property_name_taken` | 目前狀態不允許 | 已有其他物業使用這個名稱或簡稱 |
| `leasing.property_name_too_long` | 輸入不符規則 | 物業名稱最多 50 個字 |
| `leasing.property_not_found` | 找不到 | 找不到此物業 |
| `leasing.property_note_invalid` | 輸入不符規則 | 備註含有無法使用的字元 |
| `leasing.property_note_too_long` | 輸入不符規則 | 備註最多 2,000 個字 |
| `leasing.property_party_phone_required` | 輸入不符規則 | 房東與聯絡人至少要有一筆電話 |
| `leasing.property_party_unknown` | 輸入不符規則 | 找不到這位客戶，請重新選擇 |
| `leasing.property_short_name_invalid` | 輸入不符規則 | 物業簡稱含有無法使用的字元 |
| `leasing.property_short_name_too_long` | 輸入不符規則 | 物業簡稱最多 10 個字 |
| `leasing.property_state` | 目前狀態不允許 | 物業目前的狀態不允許此操作 |
| `leasing.receipt_already_voided` | 目前狀態不允許 | 此筆收款已作廢 |
| `leasing.receipt_charge_unknown` | 輸入不符規則 | 找不到此收款項目，請重新整理 |
| `leasing.receipt_date_in_future` | 輸入不符規則 | 收款日期不可晚於今天 |
| `leasing.receipt_exceeds_outstanding` | 目前狀態不允許 | 金額超過未收金額，請重新確認 |
| `leasing.receipt_not_found` | 找不到 | 找不到此收款紀錄 |
| `leasing.receipt_nothing_outstanding` | 目前狀態不允許 | 此款項已沒有未收金額 |
| `leasing.receipt_possible_duplicate` | 目前狀態不允許 | 已有相同日期、金額與方式的收款，請確認是否重複 |
| `leasing.receipt_settle_not_needed` | 輸入不符規則 | 此金額已足額，不需要結清 |
| `leasing.renewal_end_not_later` | 輸入不符規則 | 新到期日須晚於目前的到期日 |
| `leasing.renewal_property_ended` | 目前狀態不允許 | 此物業已結束代管，不能續約，請先恢復代管 |
| `leasing.rent_period_unavailable` | 目前狀態不允許 | 此期別已有收款或已變更，請重新選擇 |
| `leasing.room_area_not_positive` | 輸入不符規則 | 坪數要大於 0 |
| `leasing.room_facility_unavailable` | 輸入不符規則 | 這個設備不能選用，請重新選擇 |
| `leasing.room_floor_invalid` | 輸入不符規則 | 樓層含有無法使用的字元 |
| `leasing.room_floor_too_long` | 輸入不符規則 | 樓層最多 10 個字 |
| `leasing.room_in_use` | 目前狀態不允許 | 此房間有租約，不能刪除 |
| `leasing.room_leased` | 目前狀態不允許 | 此房間有租約，不能停用 |
| `leasing.room_not_found` | 找不到 | 找不到此房間 |
| `leasing.room_note_invalid` | 輸入不符規則 | 備註含有無法使用的字元 |
| `leasing.room_note_too_long` | 輸入不符規則 | 備註最多 2,000 個字 |
| `leasing.room_number_invalid` | 輸入不符規則 | 房號含有無法使用的字元 |
| `leasing.room_number_required` | 輸入不符規則 | 請輸入房號 |
| `leasing.room_number_taken` | 目前狀態不允許 | 這個物業已有相同的房號 |
| `leasing.room_number_too_long` | 輸入不符規則 | 房號最多 20 個字 |
| `leasing.room_property_ended` | 目前狀態不允許 | 此物業已結束代管，不能新增房間 |
| `leasing.room_property_unknown` | 輸入不符規則 | 找不到這個物業，請重新選擇 |
| `leasing.room_rent_amount_not_positive` | 輸入不符規則 | 月租金要大於 0 |
| `leasing.room_rent_cycle_repeated` | 輸入不符規則 | 同一種繳法只能填一次 |
| `leasing.room_rent_due_not_whole` | 輸入不符規則 | 每期應繳必須是整數元，請調整月租金或計費月數 |
| `leasing.room_rent_months_out_of_range` | 輸入不符規則 | 計費月數不能超過這種繳法的月數 |
| `leasing.room_rents_required` | 輸入不符規則 | 至少填一種繳法 |
| `leasing.room_state` | 目前狀態不允許 | 房間目前的狀態不允許此操作 |
| `leasing.void_reason_required` | 輸入不符規則 | 請填寫作廢原因 |
| `leasing.void_reason_too_long` | 輸入不符規則 | 作廢原因最多 200 個字 |
| `platform.forbidden` | 沒有權限 | 您沒有執行此操作的權限 |
| `platform.idempotency_in_progress` | 目前狀態不允許 | 相同的請求正在處理中，請稍後再試 |
| `platform.idempotency_key_refused` | 目前狀態不允許 | 這次送出已被拒絕，請重新送出 |
| `platform.idempotency_key_reused` | 輸入不符規則 | 此 Idempotency-Key 已用於另一個不同的請求 |
| `platform.internal` | 系統錯誤 | 系統發生錯誤，請稍後再試 |
| `platform.invalid_request` | 輸入不符規則 | 請求內容格式不正確 |
| `platform.last_admin` | 目前狀態不允許 | 系統至少需要一位有效的管理員 |
| `platform.login_domain_not_allowed` | 沒有權限 | 此帳號不屬於公司網域，無法登入 |
| `platform.login_email_unverified` | 沒有權限 | 此 Google 帳號的 email 尚未驗證，無法登入 |
| `platform.login_failed` | 輸入不符規則 | 登入失敗，請重新登入 |
| `platform.role_unknown` | 輸入不符規則 | 沒有這個角色 |
| `platform.route_not_found` | 找不到 | 找不到此路徑 |
| `platform.unauthenticated` | 未登入 | 請先登入 |
| `platform.user_already_inactive` | 目前狀態不允許 | 此人員已停用 |
| `platform.user_changed` | 目前狀態不允許 | 登入帳號已變更，請重新整理頁面後再操作 |
| `platform.user_email_domain_not_allowed` | 輸入不符規則 | email 必須屬於公司網域，否則此人無法登入 |
| `platform.user_email_invalid` | 輸入不符規則 | email 格式不正確 |
| `platform.user_email_locked` | 目前狀態不允許 | 此人員已登入過或已停用，不能修改 email |
| `platform.user_email_required` | 輸入不符規則 | 請輸入 email |
| `platform.user_email_taken` | 目前狀態不允許 | 此 email 已由其他人員使用 |
| `platform.user_inactive` | 沒有權限 | 此帳號已停用 |
| `platform.user_inactive_roles` | 目前狀態不允許 | 已停用的人員不能指派角色 |
| `platform.user_name_invalid` | 輸入不符規則 | 顯示名稱含有無法使用的字元 |
| `platform.user_name_required` | 輸入不符規則 | 請輸入顯示名稱 |
| `platform.user_name_too_long` | 輸入不符規則 | 顯示名稱最多 100 個字 |
| `platform.user_not_found` | 找不到 | 找不到此人員 |
| `platform.user_self_admin_removal` | 輸入不符規則 | 不能移除自己的管理員角色 |
| `platform.user_self_deactivation` | 輸入不符規則 | 不能停用自己的帳號 |
