# ER 圖

> 本檔由 `make generate` 產生，請勿手動修改。來源：執行所有 migration 後的資料庫結構。

每條線是一個外鍵，線上的文字是外鍵欄位。欄位細節見[資料表說明](tables.md)。

```mermaid
erDiagram
    leasing_charge
    leasing_charge_adjustment
    leasing_facility
    leasing_lease
    leasing_lease_change
    leasing_party
    leasing_party_phone
    leasing_property
    leasing_property_facility
    leasing_receipt
    leasing_receipt_void
    leasing_room
    leasing_room_facility
    leasing_room_rent
    platform_admin_bootstrap
    platform_audit_log
    platform_email_outbox
    platform_google_token
    platform_idempotency_key
    platform_session
    platform_user
    platform_user_role
    leasing_lease ||--o{ leasing_charge : "lease_id"
    leasing_lease_change |o--o{ leasing_charge : "lease_id, superseded_by_change_id"
    platform_user ||--o{ leasing_charge_adjustment : "adjusted_by"
    leasing_charge ||--o{ leasing_charge_adjustment : "charge_id"
    leasing_room ||--o{ leasing_lease : "room_id"
    leasing_party ||--o{ leasing_lease : "tenant_id"
    platform_user |o--o{ leasing_lease : "voided_by"
    platform_user ||--o{ leasing_lease_change : "changed_by"
    leasing_lease ||--o{ leasing_lease_change : "lease_id"
    leasing_party ||--o{ leasing_party_phone : "party_id"
    leasing_party |o--o{ leasing_property : "contact_id"
    leasing_party ||--o{ leasing_property : "landlord_id"
    leasing_facility ||--o{ leasing_property_facility : "facility_id"
    leasing_property ||--o{ leasing_property_facility : "property_id"
    leasing_charge ||--o{ leasing_receipt : "charge_id"
    platform_user ||--o{ leasing_receipt : "handled_by"
    leasing_receipt |o--o{ leasing_receipt_void : "canceled_settlement_id"
    leasing_receipt ||--o| leasing_receipt_void : "receipt_id"
    platform_user ||--o{ leasing_receipt_void : "voided_by"
    leasing_property ||--o{ leasing_room : "property_id"
    leasing_facility ||--o{ leasing_room_facility : "facility_id"
    leasing_room ||--o{ leasing_room_facility : "room_id"
    leasing_room ||--o{ leasing_room_rent : "room_id"
    platform_user ||--o{ platform_admin_bootstrap : "user_id"
    platform_user ||--o{ platform_email_outbox : "user_id"
    platform_user ||--o| platform_google_token : "user_id"
    platform_user ||--o{ platform_session : "user_id"
    platform_user ||--o{ platform_user_role : "user_id"
```
