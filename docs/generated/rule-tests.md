# 規則與測試對照表

> 本檔由 `make generate` 產生，請勿手動修改。來源：`docs/rules/` 的規則標題與 `backend/` 的 Go 測試名稱。

| 規則 | 標題 | 測試 |
| --- | --- | --- |
| [LEASE-001](<../rules/leasing.md>) | 設施清單與名稱 | internal/leasing/api.TestLEASE_001_CreateContractMatchesDomain<br>internal/leasing/domain.TestLEASE_001_ValidateNewFacility<br>internal/server.TestContract/LEASE-001 NUL<br>internal/server.TestContract/LEASE-001 blank name<br>internal/server.TestContract/LEASE-001 create admin<br>internal/server.TestContract/LEASE-001 create leasing<br>internal/server.TestContract/LEASE-001 create no role<br>internal/server.TestContract/LEASE-001 create scrivener<br>internal/server.TestContract/LEASE-001 empty name<br>internal/server.TestContract/LEASE-001 invalid category<br>internal/server.TestContract/LEASE-001 invalid key<br>internal/server.TestContract/LEASE-001 long name<br>internal/server.TestContract/LEASE-001 missing category<br>internal/server.TestContract/LEASE-001 missing key<br>internal/server.TestContract/LEASE-001 missing name<br>internal/server.TestLEASE_001_ConcurrentCreate<br>internal/server.TestLEASE_001_CreateFacility<br>internal/server.TestLEASE_001_CreatePermissionAndMe<br>internal/server.TestLEASE_001_FacilityConstraints |
| [LEASE-002](<../rules/leasing.md>) | 設施項目的異動 | internal/catalog.TestLEASE_002_FacilityStateNames<br>internal/leasing/domain.TestLEASE_002_CanRename<br>internal/leasing/domain.TestLEASE_002_FacilityTransitions<br>internal/server.TestContract/LEASE-002 NUL<br>internal/server.TestContract/LEASE-002 blank name<br>internal/server.TestContract/LEASE-002 deactivate<br>internal/server.TestContract/LEASE-002 deactivate malformed ID<br>internal/server.TestContract/LEASE-002 empty name<br>internal/server.TestContract/LEASE-002 long name<br>internal/server.TestContract/LEASE-002 missing name<br>internal/server.TestContract/LEASE-002 rename<br>internal/server.TestContract/LEASE-002 rename malformed ID<br>internal/server.TestContract/LEASE-002 restore<br>internal/server.TestContract/LEASE-002 restore malformed ID<br>internal/server.TestLEASE_002_FacilityChanges<br>internal/server.TestLEASE_002_FacilityListActions<br>internal/server.TestLEASE_002_FacilityPermissions<br>internal/server.TestLEASE_002_LockBeforeRead<br>internal/server.TestLEASE_002_NoFacilityDelete<br>internal/server.TestLEASE_002_UnknownFacility |
| [LEASE-003](<../rules/leasing.md>) | 停用項目的勾選與顯示 | 尚未實作 |
| [LEASE-004](<../rules/leasing.md>) | 當事人的類別與名稱 | 尚未實作 |
| [LEASE-005](<../rules/leasing.md>) | 電話筆數與格式 | 尚未實作 |
| [LEASE-006](<../rules/leasing.md>) | 房東與聯絡人的電話 | 尚未實作 |
| [LEASE-007](<../rules/leasing.md>) | 刪除當事人 | 尚未實作 |
| [LEASE-008](<../rules/leasing.md>) | 物業名稱 | 尚未實作 |
| [LEASE-009](<../rules/leasing.md>) | 物業簡稱與顯示名稱 | 尚未實作 |
| [LEASE-010](<../rules/leasing.md>) | 物業地址 | 尚未實作 |
| [LEASE-011](<../rules/leasing.md>) | 物業備註與設施備註 | 尚未實作 |
| [LEASE-012](<../rules/leasing.md>) | 房東與聯絡人的指定 | 尚未實作 |
| [LEASE-013](<../rules/leasing.md>) | 代管狀態 | 尚未實作 |
| [LEASE-014](<../rules/leasing.md>) | 結束代管後的新增限制 | 尚未實作 |
| [LEASE-015](<../rules/leasing.md>) | 刪除物業 | 尚未實作 |
| [LEASE-016](<../rules/leasing.md>) | 房間所屬物業 | 尚未實作 |
| [LEASE-017](<../rules/leasing.md>) | 房號 | 尚未實作 |
| [LEASE-018](<../rules/leasing.md>) | 房型 | 尚未實作 |
| [LEASE-019](<../rules/leasing.md>) | 樓層與坪數 | 尚未實作 |
| [LEASE-020](<../rules/leasing.md>) | 繳法、月租金與計費月數 | 尚未實作 |
| [LEASE-021](<../rules/leasing.md>) | 每期應繳金額 | 尚未實作 |
| [LEASE-022](<../rules/leasing.md>) | 房間備註 | 尚未實作 |
| [LEASE-023](<../rules/leasing.md>) | 房號排序 | 尚未實作 |
| [LEASE-024](<../rules/leasing.md>) | 房間狀態 | 尚未實作 |
| [LEASE-025](<../rules/leasing.md>) | 刪除房間 | 尚未實作 |
