# nas · 历史同步和说话人参考

[history.go](history.go) 通过 `Client` 封装 HTTPS 配置、`history-outbox` 待发记录和 `/turn` 上传。`NewDialog` 的时间由调用方传入。只有上传成功后才删除对应文件。需要显式提供 HTTPS 地址（`history-url`）、可信证书（`nas.pem`）和 64 字节密钥（`history-key`）。

## 修改入口

[speaker.go](speaker.go) 通过 `(*Client).VoiceEmbedding` 调用 `/voice` 获取 192 维特征，用于本次会话的说话人匹配。不能用这个结果做身份认证。不要把证书、密钥、真实问答和声纹样本放进源码或测试夹具。

## 验证

在 [assistant 模块目录](../../README.md) 执行 `go test ./internal/nas`。

包内测试覆盖语音来源标记、说话人判断，以及上传失败保留待发记录、重试成功后清理。
