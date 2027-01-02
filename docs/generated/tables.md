# 資料表說明

> 本檔由 `make generate` 產生，請勿手動修改。來源：執行所有 migration 後的資料庫結構。

主鍵、唯一與排除限制自帶的索引不另外列出。資料表之間的關聯見 [ER 圖](er-diagram.md)。

## leasing_charge

租約的收款項目，每期租金與押金分別記錄

| 欄位 | 型別 | 可為空 | 預設值 | 說明 |
| --- | --- | --- | --- | --- |
| `id` | `uuid` | 否 | `gen_random_uuid()` | 收款項目識別碼 |
| `lease_id` | `uuid` | 否 |  | 所屬租約識別碼 |
| `kind` | `text` | 否 |  | 收款項目種類，rent 為租金、deposit 為押金 |
| `period_start_date` | `date` | 是 |  | 租金期別起日，含當天，押金為 NULL |
| `period_end_date` | `date` | 是 |  | 租金期別訖日，含當天，押金為 NULL |
| `due_date` | `date` | 否 |  | 應繳日 |
| `amount` | `bigint` | 否 |  | 應繳金額，整數元 |
| `source_system` | `text` | 是 |  | 搬遷資料的來源系統 |
| `legacy_id` | `text` | 是 |  | 收款項目在舊系統的編號 |
| `cycle` | `text` | 是 |  | 本期的繳法，押金為 NULL |
| `monthly_rent` | `integer` | 是 |  | 本期的月租金，整數元，押金為 NULL |
| `billing_half_months` | `integer` | 是 |  | 本期的計費月數，單位半個月，押金為 NULL |
| `full_period_start_date` | `date` | 是 |  | 所屬完整一期的起日，押金為 NULL |
| `superseded_by_change_id` | `uuid` | 是 |  | 取代本期的租約異動識別碼，未取代或押金為 NULL |

| 限制 | 種類 | 定義 |
| --- | --- | --- |
| `leasing_charge_pkey` | 主鍵 | `PRIMARY KEY (id)` |
| `leasing_charge_lease_id_fkey` | 外鍵 | `FOREIGN KEY (lease_id) REFERENCES leasing_lease(id)` |
| `leasing_charge_superseded_by_change_id_fkey` | 外鍵 | `FOREIGN KEY (lease_id, superseded_by_change_id) REFERENCES leasing_lease_change(lease_id, id)` |
| `leasing_charge_rent_period_excl` | 排除 | `EXCLUDE USING gist (lease_id WITH =, daterange(period_start_date, period_end_date, '[]'::text) WITH &&) WHERE (((kind = 'rent'::text) AND (superseded_by_change_id IS NULL)))` |
| `leasing_charge_amount_check` | CHECK | `CHECK ((amount >= 0))` |
| `leasing_charge_billing_half_months_check` | CHECK | `CHECK (((billing_half_months >= 1) AND (billing_half_months <= CASE cycle     WHEN 'annual'::text THEN 24     WHEN 'semiannual'::text THEN 12     WHEN 'quarterly'::text THEN 6     WHEN 'monthly'::text THEN 2     ELSE NULL::integer END)))` |
| `leasing_charge_cycle_check` | CHECK | `CHECK ((cycle = ANY (ARRAY['annual'::text, 'semiannual'::text, 'quarterly'::text, 'monthly'::text])))` |
| `leasing_charge_kind_check` | CHECK | `CHECK ((kind = ANY (ARRAY['rent'::text, 'deposit'::text])))` |
| `leasing_charge_monthly_rent_check` | CHECK | `CHECK ((monthly_rent > 0))` |
| `leasing_charge_period_check` | CHECK | `CHECK ((((kind = 'rent'::text) AND (period_start_date IS NOT NULL) AND (period_end_date IS NOT NULL) AND (period_end_date >= period_start_date)) OR ((kind = 'deposit'::text) AND (period_start_date IS NULL) AND (period_end_date IS NULL))))` |
| `leasing_charge_terms_check` | CHECK | `CHECK ((((kind = 'rent'::text) AND (cycle IS NOT NULL) AND (monthly_rent IS NOT NULL) AND (billing_half_months IS NOT NULL) AND (full_period_start_date IS NOT NULL)) OR ((kind = 'deposit'::text) AND (cycle IS NULL) AND (monthly_rent IS NULL) AND (billing_half_months IS NULL) AND (full_period_start_date IS NULL) AND (superseded_by_change_id IS NULL))))` |
| `leasing_charge_whole_yuan_check` | CHECK | `CHECK ((((monthly_rent % 2) = 0) OR ((billing_half_months % 2) = 0)))` |

索引：

- `CREATE INDEX leasing_charge_lease_id_idx ON public.leasing_charge USING btree (lease_id)`
- `CREATE UNIQUE INDEX leasing_charge_one_deposit_key ON public.leasing_charge USING btree (lease_id) WHERE (kind = 'deposit'::text)`
- `CREATE INDEX leasing_charge_superseded_by_change_id_idx ON public.leasing_charge USING btree (superseded_by_change_id) WHERE (superseded_by_change_id IS NOT NULL)`

## leasing_charge_adjustment

收款項目的應繳金額調整紀錄，只能新增

| 欄位 | 型別 | 可為空 | 預設值 | 說明 |
| --- | --- | --- | --- | --- |
| `id` | `bigint` | 否 | `GENERATED ALWAYS AS IDENTITY` | 調整紀錄的遞增序號，同一收款項目以序號最大者為最後一次調整 |
| `charge_id` | `uuid` | 否 |  | 調整的收款項目識別碼 |
| `previous_amount` | `bigint` | 否 |  | 調整前的應繳金額，整數元 |
| `new_amount` | `bigint` | 否 |  | 調整後的應繳金額，整數元，0 表示該期不用收款 |
| `adjusted_by` | `uuid` | 否 |  | 調整人的使用者識別碼 |
| `adjusted_at` | `timestamp with time zone` | 否 |  | 調整時間（UTC） |
| `source_system` | `text` | 是 |  | 搬遷資料的來源系統 |
| `legacy_id` | `text` | 是 |  | 調整紀錄在舊系統的編號 |

| 限制 | 種類 | 定義 |
| --- | --- | --- |
| `leasing_charge_adjustment_pkey` | 主鍵 | `PRIMARY KEY (id)` |
| `leasing_charge_adjustment_adjusted_by_fkey` | 外鍵 | `FOREIGN KEY (adjusted_by) REFERENCES platform_user(id)` |
| `leasing_charge_adjustment_charge_id_fkey` | 外鍵 | `FOREIGN KEY (charge_id) REFERENCES leasing_charge(id)` |
| `leasing_charge_adjustment_amount_changed_check` | CHECK | `CHECK ((new_amount <> previous_amount))` |
| `leasing_charge_adjustment_new_amount_check` | CHECK | `CHECK ((new_amount >= 0))` |
| `leasing_charge_adjustment_previous_amount_check` | CHECK | `CHECK ((previous_amount >= 0))` |

索引：

- `CREATE INDEX leasing_charge_adjustment_adjusted_by_idx ON public.leasing_charge_adjustment USING btree (adjusted_by)`
- `CREATE INDEX leasing_charge_adjustment_latest_idx ON public.leasing_charge_adjustment USING btree (charge_id, id DESC)`

## leasing_facility

設施項目，同一份清單內名稱唯一

| 欄位 | 型別 | 可為空 | 預設值 | 說明 |
| --- | --- | --- | --- | --- |
| `id` | `uuid` | 否 | `gen_random_uuid()` | 設施項目識別碼 |
| `category` | `text` | 否 |  | 所屬清單，room 為房間設備，public 為公共設施 |
| `name` | `text` | 否 |  | 項目名稱 |
| `status` | `text` | 否 | `'active'::text` | 狀態，active 為使用中，inactive 為已停用 |
| `source_system` | `text` | 是 |  | 搬遷資料的來源系統 |
| `legacy_id` | `text` | 是 |  | 項目在舊系統的編號 |

| 限制 | 種類 | 定義 |
| --- | --- | --- |
| `leasing_facility_pkey` | 主鍵 | `PRIMARY KEY (id)` |
| `leasing_facility_category_check` | CHECK | `CHECK ((category = ANY (ARRAY['room'::text, 'public'::text])))` |
| `leasing_facility_name_check` | CHECK | `CHECK (((name = btrim(name, ' 　'::text)) AND ((char_length(name) >= 1) AND (char_length(name) <= 20))))` |
| `leasing_facility_status_check` | CHECK | `CHECK ((status = ANY (ARRAY['active'::text, 'inactive'::text])))` |

索引：

- `CREATE UNIQUE INDEX leasing_facility_category_lower_name_key ON public.leasing_facility USING btree (category, lower(name))`

## leasing_lease

房間租約，保留簽約時的租金與繳法

| 欄位 | 型別 | 可為空 | 預設值 | 說明 |
| --- | --- | --- | --- | --- |
| `id` | `uuid` | 否 | `gen_random_uuid()` | 租約識別碼 |
| `room_id` | `uuid` | 否 |  | 承租的房間識別碼 |
| `tenant_id` | `uuid` | 否 |  | 房客的客戶識別碼 |
| `start_date` | `date` | 否 |  | 起租日，當天計入租期 |
| `end_date` | `date` | 否 |  | 到期日，當天仍在租期內 |
| `cycle` | `text` | 否 |  | 繳法，annual 為年繳、semiannual 為半年繳、quarterly 為季繳、monthly 為月繳 |
| `monthly_rent` | `integer` | 否 |  | 月租金，整數元 |
| `billing_half_months` | `integer` | 否 |  | 計費月數，單位半個月，不超過該繳法的 12、6、3、1 個月 |
| `source_system` | `text` | 是 |  | 搬遷資料的來源系統 |
| `legacy_id` | `text` | 是 |  | 租約在舊系統的編號 |
| `voided_by` | `uuid` | 是 |  | 作廢人的使用者識別碼 |
| `voided_at` | `timestamp with time zone` | 是 |  | 作廢時間（UTC），未作廢時為 NULL |
| `void_reason` | `text` | 是 |  | 作廢原因，去掉首尾空白後為 1 到 200 字 |

| 限制 | 種類 | 定義 |
| --- | --- | --- |
| `leasing_lease_pkey` | 主鍵 | `PRIMARY KEY (id)` |
| `leasing_lease_room_id_fkey` | 外鍵 | `FOREIGN KEY (room_id) REFERENCES leasing_room(id)` |
| `leasing_lease_tenant_id_fkey` | 外鍵 | `FOREIGN KEY (tenant_id) REFERENCES leasing_party(id)` |
| `leasing_lease_voided_by_fkey` | 外鍵 | `FOREIGN KEY (voided_by) REFERENCES platform_user(id)` |
| `leasing_lease_room_period_excl` | 排除 | `EXCLUDE USING gist (room_id WITH =, daterange(start_date, end_date, '[]'::text) WITH &&) WHERE ((voided_at IS NULL))` |
| `leasing_lease_billing_half_months_check` | CHECK | `CHECK (((billing_half_months >= 1) AND (billing_half_months <= CASE cycle     WHEN 'annual'::text THEN 24     WHEN 'semiannual'::text THEN 12     WHEN 'quarterly'::text THEN 6     WHEN 'monthly'::text THEN 2     ELSE NULL::integer END)))` |
| `leasing_lease_cycle_check` | CHECK | `CHECK ((cycle = ANY (ARRAY['annual'::text, 'semiannual'::text, 'quarterly'::text, 'monthly'::text])))` |
| `leasing_lease_dates_check` | CHECK | `CHECK ((end_date >= start_date))` |
| `leasing_lease_monthly_rent_check` | CHECK | `CHECK ((monthly_rent > 0))` |
| `leasing_lease_void_check` | CHECK | `CHECK ((((voided_by IS NULL) AND (voided_at IS NULL) AND (void_reason IS NULL)) OR ((voided_by IS NOT NULL) AND (voided_at IS NOT NULL) AND (void_reason IS NOT NULL) AND ((char_length(regexp_replace(void_reason, '^[[:space:]　]+\|[[:space:]　]+$'::text, ''::text, 'g'::text)) >= 1) AND (char_length(regexp_replace(void_reason, '^[[:space:]　]+\|[[:space:]　]+$'::text, ''::text, 'g'::text)) <= 200)))))` |
| `leasing_lease_whole_yuan_check` | CHECK | `CHECK ((((monthly_rent % 2) = 0) OR ((billing_half_months % 2) = 0)))` |

索引：

- `CREATE INDEX leasing_lease_room_voided_at_idx ON public.leasing_lease USING btree (room_id, voided_at DESC, id) WHERE (voided_at IS NOT NULL)`
- `CREATE INDEX leasing_lease_tenant_id_idx ON public.leasing_lease USING btree (tenant_id)`
- `CREATE INDEX leasing_lease_voided_by_idx ON public.leasing_lease USING btree (voided_by) WHERE (voided_by IS NOT NULL)`

## leasing_lease_change

租約的租金調整與續約紀錄，只能新增

| 欄位 | 型別 | 可為空 | 預設值 | 說明 |
| --- | --- | --- | --- | --- |
| `id` | `uuid` | 否 | `gen_random_uuid()` | 租約異動識別碼 |
| `lease_id` | `uuid` | 否 |  | 異動的租約識別碼 |
| `kind` | `text` | 否 |  | 異動種類，rent 為調整租金，renewal 為續約 |
| `effective_period_start_date` | `date` | 否 |  | 異動生效的期別起日 |
| `previous_end_date` | `date` | 否 |  | 異動前的租約到期日 |
| `new_end_date` | `date` | 否 |  | 異動後的租約到期日 |
| `previous_monthly_rent` | `integer` | 否 |  | 異動前的月租金，整數元 |
| `new_monthly_rent` | `integer` | 否 |  | 異動後的月租金，整數元 |
| `changed_by` | `uuid` | 否 |  | 異動人的使用者識別碼 |
| `changed_at` | `timestamp with time zone` | 否 |  | 異動時間（UTC） |
| `source_system` | `text` | 是 |  | 搬遷資料的來源系統 |
| `legacy_id` | `text` | 是 |  | 租約異動在舊系統的編號 |

| 限制 | 種類 | 定義 |
| --- | --- | --- |
| `leasing_lease_change_pkey` | 主鍵 | `PRIMARY KEY (id)` |
| `leasing_lease_change_changed_by_fkey` | 外鍵 | `FOREIGN KEY (changed_by) REFERENCES platform_user(id)` |
| `leasing_lease_change_lease_id_fkey` | 外鍵 | `FOREIGN KEY (lease_id) REFERENCES leasing_lease(id)` |
| `leasing_lease_change_lease_id_id_key` | 唯一 | `UNIQUE (lease_id, id)` |
| `leasing_lease_change_kind_check` | CHECK | `CHECK ((kind = ANY (ARRAY['rent'::text, 'renewal'::text])))` |
| `leasing_lease_change_new_monthly_rent_check` | CHECK | `CHECK ((new_monthly_rent > 0))` |
| `leasing_lease_change_previous_monthly_rent_check` | CHECK | `CHECK ((previous_monthly_rent > 0))` |

索引：

- `CREATE INDEX leasing_lease_change_changed_by_idx ON public.leasing_lease_change USING btree (changed_by)`

## leasing_party

租賃客戶，允許同名

| 欄位 | 型別 | 可為空 | 預設值 | 說明 |
| --- | --- | --- | --- | --- |
| `id` | `uuid` | 否 | `gen_random_uuid()` | 客戶識別碼 |
| `category` | `text` | 否 |  | 客戶類別，person 為個人，company 為公司 |
| `name` | `text` | 否 |  | 客戶名稱，依繁體中文筆畫排序 |
| `source_system` | `text` | 是 |  | 搬遷資料的來源系統 |
| `legacy_id` | `text` | 是 |  | 客戶在舊系統的編號 |
| `identity_type` | `text` | 是 |  | 證號類別，個人可填身分證字號、居留證號或護照號碼，公司可填統一編號 |
| `identity_ciphertext` | `bytea` | 是 |  | 正規化後的證號密文 |
| `identity_lookup` | `bytea` | 是 |  | 證號類別與正規化證號的 HMAC-SHA256 比對值 |
| `birth_date` | `date` | 是 |  | 個人客戶的生日 |
| `registered_address` | `text` | 是 |  | 個人客戶的戶籍地址 |
| `occupation` | `text` | 是 |  | 個人客戶的職業 |
| `emergency_contact` | `text` | 是 |  | 個人或公司客戶的緊急聯絡人 |

| 限制 | 種類 | 定義 |
| --- | --- | --- |
| `leasing_party_pkey` | 主鍵 | `PRIMARY KEY (id)` |
| `leasing_party_identity_lookup_key` | 唯一 | `UNIQUE (identity_lookup)` |
| `leasing_party_category_check` | CHECK | `CHECK ((category = ANY (ARRAY['person'::text, 'company'::text])))` |
| `leasing_party_emergency_contact_check` | CHECK | `CHECK (((emergency_contact = btrim(emergency_contact, ' 　'::text)) AND ((char_length(emergency_contact) >= 1) AND (char_length(emergency_contact) <= 100))))` |
| `leasing_party_identity_category` | CHECK | `CHECK (((identity_type IS NULL) OR ((category = 'person'::text) AND (identity_type = ANY (ARRAY['national_id'::text, 'resident_permit'::text, 'passport'::text]))) OR ((category = 'company'::text) AND (identity_type = 'business_id'::text))))` |
| `leasing_party_identity_complete` | CHECK | `CHECK ((num_nonnulls(identity_type, identity_ciphertext, identity_lookup) = ANY (ARRAY[0, 3])))` |
| `leasing_party_name_check` | CHECK | `CHECK (((name = btrim(name, ' 　'::text)) AND ((char_length(name) >= 1) AND (char_length(name) <= 50))))` |
| `leasing_party_occupation_check` | CHECK | `CHECK (((occupation = btrim(occupation, ' 　'::text)) AND ((char_length(occupation) >= 1) AND (char_length(occupation) <= 50))))` |
| `leasing_party_person_details` | CHECK | `CHECK (((category = 'person'::text) OR ((birth_date IS NULL) AND (registered_address IS NULL) AND (occupation IS NULL))))` |
| `leasing_party_registered_address_check` | CHECK | `CHECK (((registered_address = btrim(registered_address, ' 　'::text)) AND ((char_length(registered_address) >= 1) AND (char_length(registered_address) <= 100))))` |

## leasing_party_phone

租賃客戶的電話

| 欄位 | 型別 | 可為空 | 預設值 | 說明 |
| --- | --- | --- | --- | --- |
| `party_id` | `uuid` | 否 |  | 所屬客戶識別碼 |
| `position` | `smallint` | 否 |  | 電話順序，從 1 到 5 |
| `number` | `text` | 否 |  | 電話號碼，保留連字號與分機符號 |
| `source_system` | `text` | 是 |  | 搬遷資料的來源系統 |
| `legacy_id` | `text` | 是 |  | 電話在舊系統的編號 |

| 限制 | 種類 | 定義 |
| --- | --- | --- |
| `leasing_party_phone_pkey` | 主鍵 | `PRIMARY KEY (party_id, "position")` |
| `leasing_party_phone_party_id_fkey` | 外鍵 | `FOREIGN KEY (party_id) REFERENCES leasing_party(id) ON DELETE CASCADE` |
| `leasing_party_phone_number_check` | CHECK | `CHECK ((number ~ '^[0123456789#-]{1,20}$'::text))` |
| `leasing_party_phone_position_check` | CHECK | `CHECK ((("position" >= 1) AND ("position" <= 5)))` |

## leasing_property

租賃物業

| 欄位 | 型別 | 可為空 | 預設值 | 說明 |
| --- | --- | --- | --- | --- |
| `id` | `uuid` | 否 | `gen_random_uuid()` | 物業識別碼 |
| `name` | `text` | 否 |  | 物業名稱 |
| `short_name` | `text` | 是 |  | 物業簡稱，未填時以名稱顯示 |
| `address` | `text` | 否 |  | 物業地址 |
| `landlord_id` | `uuid` | 否 |  | 房東的客戶識別碼 |
| `contact_id` | `uuid` | 是 |  | 聯絡人的客戶識別碼，未填時由房東擔任 |
| `facility_notes` | `text` | 是 |  | 設施備註 |
| `notes` | `text` | 是 |  | 物業備註 |
| `status` | `text` | 否 | `'managed'::text` | 代管狀態，managed 為代管中，ended 為已結束代管 |
| `source_system` | `text` | 是 |  | 搬遷資料的來源系統 |
| `legacy_id` | `text` | 是 |  | 物業在舊系統的編號 |

| 限制 | 種類 | 定義 |
| --- | --- | --- |
| `leasing_property_pkey` | 主鍵 | `PRIMARY KEY (id)` |
| `leasing_property_contact_id_fkey` | 外鍵 | `FOREIGN KEY (contact_id) REFERENCES leasing_party(id) ON DELETE RESTRICT` |
| `leasing_property_landlord_id_fkey` | 外鍵 | `FOREIGN KEY (landlord_id) REFERENCES leasing_party(id) ON DELETE RESTRICT` |
| `leasing_property_address_check` | CHECK | `CHECK (((address = btrim(address, ' 　'::text)) AND ((char_length(address) >= 1) AND (char_length(address) <= 100))))` |
| `leasing_property_check` | CHECK | `CHECK ((contact_id <> landlord_id))` |
| `leasing_property_facility_notes_check` | CHECK | `CHECK (((char_length(facility_notes) >= 1) AND (char_length(facility_notes) <= 2000)))` |
| `leasing_property_name_check` | CHECK | `CHECK (((name = btrim(name, ' 　'::text)) AND ((char_length(name) >= 1) AND (char_length(name) <= 50))))` |
| `leasing_property_notes_check` | CHECK | `CHECK (((char_length(notes) >= 1) AND (char_length(notes) <= 2000)))` |
| `leasing_property_short_name_check` | CHECK | `CHECK (((short_name = btrim(short_name, ' 　'::text)) AND ((char_length(short_name) >= 1) AND (char_length(short_name) <= 10))))` |
| `leasing_property_status_check` | CHECK | `CHECK ((status = ANY (ARRAY['managed'::text, 'ended'::text])))` |

索引：

- `CREATE INDEX leasing_property_contact_id_idx ON public.leasing_property USING btree (contact_id)`
- `CREATE INDEX leasing_property_landlord_id_idx ON public.leasing_property USING btree (landlord_id)`
- `CREATE UNIQUE INDEX leasing_property_lower_name_key ON public.leasing_property USING btree (lower(name))`
- `CREATE UNIQUE INDEX leasing_property_lower_short_name_key ON public.leasing_property USING btree (lower(short_name))`

## leasing_property_facility

物業勾選的公共設施

| 欄位 | 型別 | 可為空 | 預設值 | 說明 |
| --- | --- | --- | --- | --- |
| `property_id` | `uuid` | 否 |  | 物業識別碼 |
| `facility_id` | `uuid` | 否 |  | 公共設施識別碼 |
| `source_system` | `text` | 是 |  | 搬遷資料的來源系統 |
| `legacy_id` | `text` | 是 |  | 對照資料在舊系統的編號 |

| 限制 | 種類 | 定義 |
| --- | --- | --- |
| `leasing_property_facility_pkey` | 主鍵 | `PRIMARY KEY (property_id, facility_id)` |
| `leasing_property_facility_facility_id_fkey` | 外鍵 | `FOREIGN KEY (facility_id) REFERENCES leasing_facility(id)` |
| `leasing_property_facility_property_id_fkey` | 外鍵 | `FOREIGN KEY (property_id) REFERENCES leasing_property(id) ON DELETE CASCADE` |

索引：

- `CREATE INDEX leasing_property_facility_facility_id_idx ON public.leasing_property_facility USING btree (facility_id)`

## leasing_receipt

租賃收款紀錄，只能新增

| 欄位 | 型別 | 可為空 | 預設值 | 說明 |
| --- | --- | --- | --- | --- |
| `id` | `uuid` | 否 | `gen_random_uuid()` | 收款紀錄識別碼 |
| `charge_id` | `uuid` | 否 |  | 對應的收款項目識別碼 |
| `amount` | `bigint` | 否 |  | 實收金額，整數元 |
| `received_date` | `date` | 否 |  | 實際收款日期 |
| `method` | `text` | 否 |  | 收款方式，transfer 為轉帳、cash 為現金 |
| `handled_by` | `uuid` | 否 |  | 收款經手人的使用者識別碼 |
| `recorded_at` | `timestamp with time zone` | 否 |  | 登記時間（UTC） |
| `source_system` | `text` | 是 |  | 搬遷資料的來源系統 |
| `legacy_id` | `text` | 是 |  | 收款紀錄在舊系統的編號 |
| `is_settlement` | `boolean` | 否 | `false` | 登記這筆收款時是否選擇以此金額結清 |

| 限制 | 種類 | 定義 |
| --- | --- | --- |
| `leasing_receipt_pkey` | 主鍵 | `PRIMARY KEY (id)` |
| `leasing_receipt_charge_id_fkey` | 外鍵 | `FOREIGN KEY (charge_id) REFERENCES leasing_charge(id)` |
| `leasing_receipt_handled_by_fkey` | 外鍵 | `FOREIGN KEY (handled_by) REFERENCES platform_user(id)` |
| `leasing_receipt_amount_check` | CHECK | `CHECK ((amount > 0))` |
| `leasing_receipt_method_check` | CHECK | `CHECK ((method = ANY (ARRAY['transfer'::text, 'cash'::text])))` |

索引：

- `CREATE INDEX leasing_receipt_charge_id_idx ON public.leasing_receipt USING btree (charge_id)`
- `CREATE INDEX leasing_receipt_handled_by_idx ON public.leasing_receipt USING btree (handled_by)`

## leasing_receipt_void

收款作廢紀錄，每筆收款最多作廢一次，只能新增

| 欄位 | 型別 | 可為空 | 預設值 | 說明 |
| --- | --- | --- | --- | --- |
| `id` | `uuid` | 否 | `gen_random_uuid()` | 作廢紀錄識別碼 |
| `receipt_id` | `uuid` | 否 |  | 被作廢的收款紀錄識別碼 |
| `voided_by` | `uuid` | 否 |  | 作廢人的使用者識別碼 |
| `voided_at` | `timestamp with time zone` | 否 |  | 作廢時間（UTC） |
| `reason` | `text` | 否 |  | 作廢原因，去掉首尾空白後為 1 到 200 字 |
| `canceled_settlement_id` | `uuid` | 是 |  | 這次作廢取消結清的收款紀錄識別碼，沒有取消結清時為空 |
| `source_system` | `text` | 是 |  | 搬遷資料的來源系統 |
| `legacy_id` | `text` | 是 |  | 作廢紀錄在舊系統的編號 |

| 限制 | 種類 | 定義 |
| --- | --- | --- |
| `leasing_receipt_void_pkey` | 主鍵 | `PRIMARY KEY (id)` |
| `leasing_receipt_void_canceled_settlement_id_fkey` | 外鍵 | `FOREIGN KEY (canceled_settlement_id) REFERENCES leasing_receipt(id)` |
| `leasing_receipt_void_receipt_id_fkey` | 外鍵 | `FOREIGN KEY (receipt_id) REFERENCES leasing_receipt(id)` |
| `leasing_receipt_void_voided_by_fkey` | 外鍵 | `FOREIGN KEY (voided_by) REFERENCES platform_user(id)` |
| `leasing_receipt_void_receipt_id_key` | 唯一 | `UNIQUE (receipt_id)` |
| `leasing_receipt_void_reason_check` | CHECK | `CHECK (((char_length(regexp_replace(reason, '^[[:space:]　]+\|[[:space:]　]+$'::text, ''::text, 'g'::text)) >= 1) AND (char_length(regexp_replace(reason, '^[[:space:]　]+\|[[:space:]　]+$'::text, ''::text, 'g'::text)) <= 200)))` |

索引：

- `CREATE INDEX leasing_receipt_void_canceled_settlement_id_idx ON public.leasing_receipt_void USING btree (canceled_settlement_id)`
- `CREATE INDEX leasing_receipt_void_voided_by_idx ON public.leasing_receipt_void USING btree (voided_by)`

## leasing_room

租賃房間

| 欄位 | 型別 | 可為空 | 預設值 | 說明 |
| --- | --- | --- | --- | --- |
| `id` | `uuid` | 否 | `gen_random_uuid()` | 房間識別碼 |
| `property_id` | `uuid` | 否 |  | 所屬物業的識別碼 |
| `number` | `text` | 否 |  | 房號，同一物業內不分大小寫不可重複 |
| `type` | `text` | 否 |  | 房型，suite 為套房、shared 為雅房、apartment 為公寓、house 為透天、parking 為車位 |
| `floor` | `text` | 是 |  | 樓層，未填為 NULL |
| `area_hundredths` | `integer` | 是 |  | 坪數，單位 0.01 坪，未填為 NULL |
| `status` | `text` | 否 | `'rentable'::text` | 房間狀態，rentable 為可出租，inactive 為已停用 |
| `source_system` | `text` | 是 |  | 搬遷資料的來源系統 |
| `legacy_id` | `text` | 是 |  | 房間在舊系統的編號 |
| `notes` | `text` | 是 |  | 房間備註，未填為 NULL |
| `has_meter` | `boolean` | 否 | `true` | 房間是否設有電表 |

| 限制 | 種類 | 定義 |
| --- | --- | --- |
| `leasing_room_pkey` | 主鍵 | `PRIMARY KEY (id)` |
| `leasing_room_property_id_fkey` | 外鍵 | `FOREIGN KEY (property_id) REFERENCES leasing_property(id) ON DELETE RESTRICT` |
| `leasing_room_area_hundredths_check` | CHECK | `CHECK ((area_hundredths > 0))` |
| `leasing_room_floor_check` | CHECK | `CHECK (((floor = btrim(floor, ' 　'::text)) AND ((char_length(floor) >= 1) AND (char_length(floor) <= 10))))` |
| `leasing_room_notes_check` | CHECK | `CHECK (((char_length(notes) >= 1) AND (char_length(notes) <= 2000)))` |
| `leasing_room_number_check` | CHECK | `CHECK (((number = btrim(number, ' 　'::text)) AND ((char_length(number) >= 1) AND (char_length(number) <= 20))))` |
| `leasing_room_status_check` | CHECK | `CHECK ((status = ANY (ARRAY['rentable'::text, 'inactive'::text])))` |
| `leasing_room_type_check` | CHECK | `CHECK ((type = ANY (ARRAY['suite'::text, 'shared'::text, 'apartment'::text, 'house'::text, 'parking'::text])))` |

索引：

- `CREATE UNIQUE INDEX leasing_room_property_id_lower_number_key ON public.leasing_room USING btree (property_id, lower(number))`

## leasing_room_facility

房間勾選的設備

| 欄位 | 型別 | 可為空 | 預設值 | 說明 |
| --- | --- | --- | --- | --- |
| `room_id` | `uuid` | 否 |  | 房間識別碼 |
| `facility_id` | `uuid` | 否 |  | 設備識別碼 |
| `source_system` | `text` | 是 |  | 搬遷資料的來源系統 |
| `legacy_id` | `text` | 是 |  | 對照資料在舊系統的編號 |

| 限制 | 種類 | 定義 |
| --- | --- | --- |
| `leasing_room_facility_pkey` | 主鍵 | `PRIMARY KEY (room_id, facility_id)` |
| `leasing_room_facility_facility_id_fkey` | 外鍵 | `FOREIGN KEY (facility_id) REFERENCES leasing_facility(id)` |
| `leasing_room_facility_room_id_fkey` | 外鍵 | `FOREIGN KEY (room_id) REFERENCES leasing_room(id) ON DELETE CASCADE` |

索引：

- `CREATE INDEX leasing_room_facility_facility_id_idx ON public.leasing_room_facility USING btree (facility_id)`

## leasing_room_rent

房間的繳法，一個房間每種繳法最多一列

| 欄位 | 型別 | 可為空 | 預設值 | 說明 |
| --- | --- | --- | --- | --- |
| `room_id` | `uuid` | 否 |  | 房間識別碼 |
| `cycle` | `text` | 否 |  | 繳法，annual 為年繳、semiannual 為半年繳、quarterly 為季繳、monthly 為月繳 |
| `monthly_rent` | `integer` | 否 |  | 月租金，整數元 |
| `billing_half_months` | `integer` | 否 |  | 計費月數，單位半個月，不超過該繳法的 12、6、3、1 個月 |
| `source_system` | `text` | 是 |  | 搬遷資料的來源系統 |
| `legacy_id` | `text` | 是 |  | 對照資料在舊系統的編號 |

| 限制 | 種類 | 定義 |
| --- | --- | --- |
| `leasing_room_rent_pkey` | 主鍵 | `PRIMARY KEY (room_id, cycle)` |
| `leasing_room_rent_room_id_fkey` | 外鍵 | `FOREIGN KEY (room_id) REFERENCES leasing_room(id) ON DELETE CASCADE` |
| `leasing_room_rent_billing_half_months_check` | CHECK | `CHECK (((billing_half_months >= 1) AND (billing_half_months <= CASE cycle     WHEN 'annual'::text THEN 24     WHEN 'semiannual'::text THEN 12     WHEN 'quarterly'::text THEN 6     WHEN 'monthly'::text THEN 2     ELSE NULL::integer END)))` |
| `leasing_room_rent_cycle_check` | CHECK | `CHECK ((cycle = ANY (ARRAY['annual'::text, 'semiannual'::text, 'quarterly'::text, 'monthly'::text])))` |
| `leasing_room_rent_monthly_rent_check` | CHECK | `CHECK ((monthly_rent > 0))` |
| `leasing_room_rent_whole_yuan_check` | CHECK | `CHECK ((((monthly_rent % 2) = 0) OR ((billing_half_months % 2) = 0)))` |

## platform_admin_bootstrap

初始管理員機制的完成紀錄，最多一列。有這一列之後，BOOTSTRAP_ADMIN_EMAILS 不再授予任何角色，即使所有管理員都已停用或移除

| 欄位 | 型別 | 可為空 | 預設值 | 說明 |
| --- | --- | --- | --- | --- |
| `singleton` | `boolean` | 否 | `true` | 固定為 true，讓這張表最多只有一列 |
| `user_id` | `uuid` | 否 |  | 經由初始管理員機制成為管理員的使用者 |
| `completed_at` | `timestamp with time zone` | 否 |  | 授予管理員的時間（UTC） |

| 限制 | 種類 | 定義 |
| --- | --- | --- |
| `platform_admin_bootstrap_pkey` | 主鍵 | `PRIMARY KEY (singleton)` |
| `platform_admin_bootstrap_user_id_fkey` | 外鍵 | `FOREIGN KEY (user_id) REFERENCES platform_user(id)` |
| `platform_admin_bootstrap_singleton_check` | CHECK | `CHECK (singleton)` |

## platform_audit_log

稽核紀錄：帳務與狀態變更的 use case 每次成功執行寫一筆。只新增，不可修改或刪除。

| 欄位 | 型別 | 可為空 | 預設值 | 說明 |
| --- | --- | --- | --- | --- |
| `id` | `bigint` | 否 | `GENERATED ALWAYS AS IDENTITY` | 稽核紀錄流水號，由資料庫產生，依寫入順序遞增 |
| `occurred_at` | `timestamp with time zone` | 否 |  | 執行時間（UTC） |
| `actor_id` | `text` | 否 |  | 執行者：使用者識別碼；由系統自動執行時為 system:&lt;來源>，例如初始管理員授權為 system:bootstrap |
| `action` | `text` | 否 |  | 操作名稱，格式 &lt;模組>.&lt;資源>.&lt;動作>：use case 寫入權限矩陣中的操作（例如 billing.invoice.void）；use case 以外的系統操作另有定義（例如初始管理員授權 platform.admin.bootstrap） |
| `target_type` | `text` | 否 | `''::text` | 受影響資料的種類，例如 invoice |
| `target_id` | `text` | 否 | `''::text` | 受影響資料的識別碼 |

| 限制 | 種類 | 定義 |
| --- | --- | --- |
| `platform_audit_log_pkey` | 主鍵 | `PRIMARY KEY (id)` |
| `platform_audit_log_action_check` | CHECK | `CHECK ((action <> ''::text))` |
| `platform_audit_log_actor_id_check` | CHECK | `CHECK ((actor_id <> ''::text))` |

索引：

- `CREATE INDEX platform_audit_log_target_idx ON public.platform_audit_log USING btree (target_type, target_id)`

## platform_email_outbox

待寄送的 email 通知，每個事件一列，與事件在同一個交易寫入。目前還沒有寄送程式，資料只會累積、不會寄出；日後的寄送程式讀取尚未寄出的列，寄出後填入 sent_at。收件人在寄送時才決定（當時仍有效的管理員），因此不存收件人。這不是業務資料，沒有 source_system／legacy_id

| 欄位 | 型別 | 可為空 | 預設值 | 說明 |
| --- | --- | --- | --- | --- |
| `id` | `bigint` | 否 | `GENERATED ALWAYS AS IDENTITY` | 流水號，由資料庫產生，依寫入順序遞增 |
| `kind` | `text` | 否 |  | 通知種類：user_first_login 為管理員預先建立的人員第一次登入，通知管理員 |
| `user_id` | `uuid` | 否 |  | 通知所說的人員 |
| `created_at` | `timestamp with time zone` | 否 |  | 事件發生時間（UTC） |
| `sent_at` | `timestamp with time zone` | 是 |  | 寄出時間（UTC）；NULL 表示尚未寄出 |

| 限制 | 種類 | 定義 |
| --- | --- | --- |
| `platform_email_outbox_pkey` | 主鍵 | `PRIMARY KEY (id)` |
| `platform_email_outbox_user_id_fkey` | 外鍵 | `FOREIGN KEY (user_id) REFERENCES platform_user(id)` |
| `platform_email_outbox_check` | CHECK | `CHECK (((sent_at IS NULL) OR (sent_at >= created_at)))` |
| `platform_email_outbox_kind_check` | CHECK | `CHECK ((kind = 'user_first_login'::text))` |

索引：

- `CREATE INDEX platform_email_outbox_unsent_idx ON public.platform_email_outbox USING btree (id) WHERE (sent_at IS NULL)`

## platform_google_token

Google refresh token，用來定期確認 Google 帳號仍有效（帳號停用後登入狀態隨之失效）

| 欄位 | 型別 | 可為空 | 預設值 | 說明 |
| --- | --- | --- | --- | --- |
| `user_id` | `uuid` | 否 |  | 使用者 |
| `refresh_token_encrypted` | `bytea` | 否 |  | AES-256-GCM 加密後的 refresh token；金鑰不在資料庫 |
| `updated_at` | `timestamp with time zone` | 否 |  | 最後更新時間（UTC） |

| 限制 | 種類 | 定義 |
| --- | --- | --- |
| `platform_google_token_pkey` | 主鍵 | `PRIMARY KEY (user_id)` |
| `platform_google_token_user_id_fkey` | 外鍵 | `FOREIGN KEY (user_id) REFERENCES platform_user(id)` |

## platform_idempotency_key

冪等鍵：保存成功結果或業務拒絕標記

| 欄位 | 型別 | 可為空 | 預設值 | 說明 |
| --- | --- | --- | --- | --- |
| `actor_id` | `text` | 否 |  | 執行者的使用者識別碼；同一個鍵只在同一位使用者內有效 |
| `key` | `text` | 否 |  | 用戶端產生的冪等鍵（Idempotency-Key 標頭值） |
| `action` | `text` | 否 |  | 執行的 use case，權限矩陣中的操作名稱 |
| `request_hash` | `text` | 是 |  | 操作名稱與輸入內容的 SHA-256，用來偵測同一個鍵被拿去送不同的請求 |
| `result` | `jsonb` | 是 |  | use case 的執行結果（JSON），重送時原樣回傳 |
| `created_at` | `timestamp with time zone` | 否 |  | 保存成功結果或拒絕標記的時間（UTC） |
| `refused` | `boolean` | 否 | `false` | 操作遭拒後鍵已作廢，不保存輸入雜湊與結果 |

| 限制 | 種類 | 定義 |
| --- | --- | --- |
| `platform_idempotency_key_pkey` | 主鍵 | `PRIMARY KEY (actor_id, key)` |
| `idempotency_outcome` | CHECK | `CHECK (((refused = (request_hash IS NULL)) AND (refused = (result IS NULL))))` |
| `platform_idempotency_key_action_check` | CHECK | `CHECK ((action <> ''::text))` |
| `platform_idempotency_key_actor_id_check` | CHECK | `CHECK ((actor_id <> ''::text))` |
| `platform_idempotency_key_key_check` | CHECK | `CHECK (((length(key) >= 1) AND (length(key) <= 200)))` |
| `platform_idempotency_key_request_hash_check` | CHECK | `CHECK ((request_hash <> ''::text))` |

## platform_session

登入狀態。瀏覽器 cookie 存隨機 token，資料庫只存它的雜湊

| 欄位 | 型別 | 可為空 | 預設值 | 說明 |
| --- | --- | --- | --- | --- |
| `id` | `uuid` | 否 | `gen_random_uuid()` | session 識別碼（UUID），由資料庫產生；不是 cookie 中的 token |
| `token_hash` | `bytea` | 否 |  | cookie token 的 SHA-256 |
| `user_id` | `uuid` | 否 |  | 使用者 |
| `provider` | `text` | 否 |  | 登入方式：google，或只在測試環境存在的 test（測試用登入替身） |
| `created_at` | `timestamp with time zone` | 否 |  | 登入時間（UTC） |
| `expires_at` | `timestamp with time zone` | 否 |  | 絕對到期時間（UTC），登入後 8 小時 |
| `last_seen_at` | `timestamp with time zone` | 否 |  | 最後一次使用時間（UTC）；閒置超過 1 小時即失效 |
| `verified_at` | `timestamp with time zone` | 否 |  | 最後一次向 Google 確認帳號仍有效的時間（UTC）；每 15 分鐘確認一次 |
| `revoked_at` | `timestamp with time zone` | 是 |  | 登出或被撤銷的時間（UTC）；NULL 表示仍有效 |

| 限制 | 種類 | 定義 |
| --- | --- | --- |
| `platform_session_pkey` | 主鍵 | `PRIMARY KEY (id)` |
| `platform_session_user_id_fkey` | 外鍵 | `FOREIGN KEY (user_id) REFERENCES platform_user(id)` |
| `platform_session_token_hash_key` | 唯一 | `UNIQUE (token_hash)` |
| `platform_session_max_age` | CHECK | `CHECK (((expires_at > created_at) AND (expires_at <= (created_at + '08:00:00'::interval))))` |
| `platform_session_provider_check` | CHECK | `CHECK ((provider = ANY (ARRAY['google'::text, 'test'::text])))` |
| `platform_session_token_hash_check` | CHECK | `CHECK ((length(token_hash) = 32))` |

索引：

- `CREATE INDEX platform_session_user_idx ON public.platform_session USING btree (user_id) WHERE (revoked_at IS NULL)`

## platform_user

使用者：公司內部人員。以 Google Workspace 帳號登入，權限由角色決定

| 欄位 | 型別 | 可為空 | 預設值 | 說明 |
| --- | --- | --- | --- | --- |
| `id` | `uuid` | 否 | `gen_random_uuid()` | 使用者識別碼（UUID），由資料庫產生 |
| `email` | `text` | 否 |  | 公司 Google Workspace 的 email，一律小寫 |
| `google_subject` | `text` | 是 |  | Google 帳號的固定識別碼（ID token 的 sub）；第一次登入時寫入，之後以它比對同一個人 |
| `display_name` | `text` | 否 | `''::text` | 顯示名稱，由管理員設定與修改。第一次登入時自動建立的使用者取 Google 帳號的名稱；管理員預先建立的使用者保留管理員設定的名稱。之後登入不會覆寫 |
| `is_active` | `boolean` | 否 | `true` | 停用後無法登入，既有登入狀態立即失效 |
| `created_at` | `timestamp with time zone` | 否 |  | 建立時間（UTC） |
| `updated_at` | `timestamp with time zone` | 否 |  | 最後修改時間（UTC） |
| `source_system` | `text` | 是 |  | 搬遷來源系統；系統內建立的資料為 NULL |
| `legacy_id` | `text` | 是 |  | 來源系統中的編號；系統內建立的資料為 NULL |

| 限制 | 種類 | 定義 |
| --- | --- | --- |
| `platform_user_pkey` | 主鍵 | `PRIMARY KEY (id)` |
| `platform_user_email_key` | 唯一 | `UNIQUE (email)` |
| `platform_user_google_subject_key` | 唯一 | `UNIQUE (google_subject)` |
| `platform_user_source_system_legacy_id_key` | 唯一 | `UNIQUE (source_system, legacy_id)` |
| `platform_user_check` | CHECK | `CHECK (((source_system IS NULL) = (legacy_id IS NULL)))` |
| `platform_user_email_check` | CHECK | `CHECK (((email = lower(email)) AND (email ~~ '%_@_%'::text)))` |

## platform_user_role

角色指派：誰擔任什麼角色。角色能做什麼由程式中的權限矩陣決定

| 欄位 | 型別 | 可為空 | 預設值 | 說明 |
| --- | --- | --- | --- | --- |
| `user_id` | `uuid` | 否 |  | 使用者 |
| `role` | `text` | 否 |  | 角色代碼，例如 admin |
| `granted_at` | `timestamp with time zone` | 否 |  | 指派時間（UTC） |

| 限制 | 種類 | 定義 |
| --- | --- | --- |
| `platform_user_role_pkey` | 主鍵 | `PRIMARY KEY (user_id, role)` |
| `platform_user_role_user_id_fkey` | 外鍵 | `FOREIGN KEY (user_id) REFERENCES platform_user(id)` |
| `platform_user_role_role_check` | CHECK | `CHECK ((role ~ '^[a-z][a-z_]*$'::text))` |
