# reminder · 提醒与闹钟

[reminders.go](reminders.go) 负责时间表达式、重复规则、取消和本地保存。`Agenda.Request` 从调用方获得合成函数，`Fire` 从调用方获得播放函数。定时检查在 [app/tools.go](../app/tools.go)。

## 修改入口

设备沿用 UTC+8。修改相对或绝对时间规则时检查跨日、跨年和每日重复。提醒文字要经过敏感信息过滤，避免不合适的内容进入持久化音频。

## 验证

在 [assistant 模块目录](../../README.md) 执行 `go test ./internal/reminder`。

再运行 `go test ./internal/app -run TestReminderReload`，检查重新加载后触发和取消的行为。
