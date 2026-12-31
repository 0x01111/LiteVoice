# app · 应用入口和对话流程

[runtime.go](runtime.go) 与 [config.go](config.go) 集中管理一次运行的配置与依赖状态，消除包级可变全局变量。[cli.go](cli.go) 的 `Run` 负责生产模式分发（`listen`、`once`），联调与自检子命令集中在 [diag.go](diag.go)。常驻模式从 [wake.go](wake.go) 进入 [turn.go](turn.go)，每次唤醒建立一个会话；[dialog.go](dialog.go) 决定本地答复、使用工具或请求模型。

## 修改入口

改配置路径看 [config.go](config.go)。改录音设备和进程交接看 [audio.go](audio.go)。改音量、蓝牙和提醒调度看 [tools.go](tools.go)，高德天气查询看 [weather.go](weather.go)。改首段播放顺序看 [stream.go](stream.go)，每个已放入 `orderCh` 的任务都要交付结果，取消时也要让等待方退出。

## 验证

在 [assistant 模块目录](../../README.md) 执行 `go test ./internal/app`。

跨包行为在这里测。`TestPipeline` 覆盖从识别到播放的数据流，`TestRecallAndSummary` 检查删除记忆后旧摘要不会写回。
