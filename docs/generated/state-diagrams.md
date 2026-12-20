# 狀態流程圖

> 本檔由 `make generate` 產生，請勿手動修改。來源：`backend/` 各套件的狀態轉換表。

節點是 Go 常數名稱。轉換表沒有宣告起始狀態，因此圖上不標起點；指向終點的狀態不能再轉換。

## internal/catalog.ExampleTransitions

```mermaid
stateDiagram-v2
    state "Ready" as s_Ready
    state "Done" as s_Done
    s_Ready --> s_Done
    s_Done --> [*]
```
