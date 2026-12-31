# panel · 管理页与设置

[panel.html](panel.html) 通过 [panel.go](panel.go) 的 `go:embed` 编进程序。修改页面后需要重新编译。接口包括 `/settings`、`/volume` 和 `/preview`。

## 修改入口

增加选项时同步修改 [settings.go](settings.go) 的字段、默认值、`Valid` 校验和页面控件。保留未知字段拒绝逻辑。音量立即生效，其他设置保存后生效。NAS 试听失败时不得静默回退到计费的云端。 没有配置 `tts-url` 时默认走云端，不能保存依赖 NAS 的设置。

## 验证

在 [assistant 模块目录](../../README.md) 执行 `go test ./internal/panel`。

修改音量接口后运行 `go test ./internal/app -run TestMasterRange`，验证页面百分比与设备音量的换算。
