# 狀態流程圖

> 本檔由 `make generate` 產生，請勿手動修改。來源：`backend/` 各套件的狀態轉換表。

有中文對照表的轉換表顯示中文狀態名稱，其餘節點顯示 Go 常數名稱。轉換表沒有宣告起始狀態，因此圖上不標起點；指向終點的狀態不能再轉換。

## internal/catalog.ExampleTransitions

```mermaid
stateDiagram-v2
    state "Ready" as s_Ready
    state "Done" as s_Done
    s_Ready --> s_Done
    s_Done --> [*]
```

## internal/leasing/domain.facilityTransitions

```mermaid
stateDiagram-v2
    state "使用中" as s_Active
    state "已停用" as s_Inactive
    s_Active --> s_Inactive
    s_Inactive --> s_Active
```

## internal/leasing/domain.propertyTransitions

```mermaid
stateDiagram-v2
    state "代管中" as s_Managed
    state "已結束代管" as s_Ended
    s_Managed --> s_Ended
    s_Ended --> s_Managed
```

## internal/leasing/domain.roomTransitions

```mermaid
stateDiagram-v2
    state "可出租" as s_Rentable
    state "已停用" as s_RoomInactive
    s_Rentable --> s_RoomInactive
    s_RoomInactive --> s_Rentable
```
