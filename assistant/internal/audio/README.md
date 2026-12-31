# audio · 录音检测和播放

[vad.go](vad.go) 处理 16 kHz、八通道、16 位小端录音，每帧 20 毫秒。检测不到语音时返回 `ErrNoSpeech`。调用方在 [app/audio.go](../app/audio.go) 决定如何结束本轮录音。

## 修改入口

[wav.go](wav.go) 写音频头，识别上传用 16 kHz，管理页试听用 24 kHz。[resample.go](resample.go) 做线性插值，[loudness.go](loudness.go) 控制合成语音的峰值。[player.go](player.go) 管理连续播放使用的 `aplay` 子进程。

## 验证

在 [assistant 模块目录](../../README.md) 执行 `go test ./internal/audio`。

改阈值后检查静音、启动提示音、短促杂音和轻声说话。单元测试不能验证实机麦克风通道或扬声器音量。
