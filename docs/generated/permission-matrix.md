# 權限矩陣表

> 本檔由 `make generate` 產生，請勿手動修改。來源：`backend/internal/platform/application/usecase/permissions.go`。

## 操作

| 操作 | 可執行角色 | 稽核 |
| --- | --- | --- |
| `leasing.charge.adjust` | `admin`、`leasing_staff` | 是 |
| `leasing.facility.create` | `admin`、`leasing_staff` | 是 |
| `leasing.facility.deactivate` | `admin`、`leasing_staff` | 是 |
| `leasing.facility.list` | `admin`、`leasing_staff` | 否 |
| `leasing.facility.rename` | `admin`、`leasing_staff` | 是 |
| `leasing.facility.restore` | `admin`、`leasing_staff` | 是 |
| `leasing.lease.adjust_rent` | `admin`、`leasing_staff` | 是 |
| `leasing.lease.create` | `admin`、`leasing_staff` | 是 |
| `leasing.lease.preview_renewal` | `admin`、`leasing_staff` | 否 |
| `leasing.lease.preview_rent_adjustment` | `admin`、`leasing_staff` | 否 |
| `leasing.lease.preview_rent_periods` | `admin`、`leasing_staff` | 否 |
| `leasing.lease.renew` | `admin`、`leasing_staff` | 是 |
| `leasing.lease.view` | `admin`、`leasing_staff` | 否 |
| `leasing.lease.void` | `admin`、`leasing_staff` | 是 |
| `leasing.party.create` | `admin`、`leasing_staff` | 是 |
| `leasing.party.delete` | `admin` | 是 |
| `leasing.party.find_by_identity` | `admin`、`leasing_staff` | 否 |
| `leasing.party.list` | `admin`、`leasing_staff` | 否 |
| `leasing.party.update` | `admin`、`leasing_staff` | 是 |
| `leasing.party.view` | `admin`、`leasing_staff` | 否 |
| `leasing.party.view_identity` | `admin`、`leasing_staff` | 是 |
| `leasing.property.create` | `admin`、`leasing_staff` | 是 |
| `leasing.property.delete` | `admin` | 是 |
| `leasing.property.end` | `admin`、`leasing_staff` | 是 |
| `leasing.property.list` | `admin`、`leasing_staff` | 否 |
| `leasing.property.restore` | `admin`、`leasing_staff` | 是 |
| `leasing.property.update` | `admin`、`leasing_staff` | 是 |
| `leasing.property.view` | `admin`、`leasing_staff` | 否 |
| `leasing.receipt.create` | `admin`、`leasing_staff` | 是 |
| `leasing.receipt.void` | `admin`、`leasing_staff` | 是 |
| `leasing.room.create` | `admin`、`leasing_staff` | 是 |
| `leasing.room.deactivate` | `admin`、`leasing_staff` | 是 |
| `leasing.room.delete` | `admin` | 是 |
| `leasing.room.list` | `admin`、`leasing_staff` | 否 |
| `leasing.room.restore` | `admin`、`leasing_staff` | 是 |
| `leasing.room.update` | `admin`、`leasing_staff` | 是 |
| `leasing.room.view` | `admin`、`leasing_staff` | 否 |
| `leasing.workbench.list` | `admin`、`leasing_staff` | 否 |
| `platform.profile.view` | 所有登入者 | 否 |
| `platform.role.list` | `admin` | 否 |
| `platform.user.assign_roles` | `admin` | 是 |
| `platform.user.create` | `admin` | 是 |
| `platform.user.deactivate` | `admin` | 是 |
| `platform.user.list` | `admin` | 否 |
| `platform.user.update` | `admin` | 是 |
| `platform.user.view` | `admin` | 否 |

## 例外操作

以下操作不檢查權限。

| 操作 | 類別 | 稽核 | 執行者 |
| --- | --- | --- | --- |
| `platform.admin.bootstrap` | 系統 | 是 | `system:bootstrap` |
| `platform.idempotency_key.purge` | 系統 | 否 | `system:jobs` |
| `platform.login.begin` | 未登入 | 否 | 無 |
| `platform.login.complete` | 未登入 | 否 | 無 |
| `platform.login.test` | 未登入 | 否 | 無 |
| `platform.session.end` | 未登入 | 否 | 無 |
| `platform.session.resolve` | 未登入 | 否 | 無 |
| `platform.user.first_login` | 系統 | 是 | `system:login` |
