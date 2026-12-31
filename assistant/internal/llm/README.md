# llm · 大模型通信与流式断句

[client.go](client.go) 定义服务配置和 HTTP 客户端。[stream.go](stream.go) 解析 SSE 流和普通 JSON，返回完整答案或工具名，文本增量通过回调送到 [应用管线](../app/stream.go)。[splitter.go](splitter.go) 将流式文本按句或子句切分，同时保护小数和版本号不被截断。

## 修改入口

改响应解析时保留工具调用与文本的区别。请求必须继承调用方的上下文，不能把密钥、请求正文或用户对话写入错误日志。

## 验证

在 [assistant 模块目录](../../README.md) 执行 `go test ./internal/llm`。

再运行 `go test ./internal/app -run TestStream`，检查首段播放不必等到完整回答，并确认工具调用不会被直接朗读。
