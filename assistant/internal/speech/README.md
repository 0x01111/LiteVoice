# speech · 语音合成与缓存

[client.go](client.go) 的 `Synthesize` 根据模式、音色和回退设置选择服务。[cloud.go](cloud.go) 对长文本分段，[local.go](local.go) 处理 NAS 请求和 Matcha 音频转换。

## 修改入口

在 [cache.go](cache.go) 维护可缓存的公开固定短语。不要把自由问答加入缓存。取消请求后应停止重试，用户取消不能触发 NAS 故障冷却。

## 验证

在 [assistant 模块目录](../../README.md) 执行 `go test ./internal/speech`。

调整服务选择时运行 `go test ./internal/app -run "Test(LocalTTS|HybridVoice|NoCloud)"`，检查禁止回退和云端调用次数。
