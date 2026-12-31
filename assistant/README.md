# LiteVoice Go 开发指南

[main.go](main.go) 处理进程信号并调用 [app.Run](internal/app/cli.go)。项目使用单一 Go 模块，运行时配置相对于进程的工作目录读取。构建源码时要保留整个 `internal/`，包括嵌入的管理页面。

## 从哪里开始改

| 包 | 职责 |
| --- | --- |
| [app](internal/app/README.md) | 应用入口、配置装配、对话编排与本地工具 |
| [audio](internal/audio/README.md) | 录音检测和播放 |
| [conversation](internal/conversation/README.md) | 角色、记忆、会话与中文数字/敏感词识别 |
| [llm](internal/llm/README.md) | 大模型流式通信与文本断句 |
| [nas](internal/nas/README.md) | 历史同步和说话人参考 |
| [panel](internal/panel/README.md) | 管理页与设置 |
| [reminder](internal/reminder/README.md) | 提醒与闹钟 |
| [speech](internal/speech/README.md) | 语音合成与缓存 |

## 追踪一次回答

1. [唤醒](internal/app/wake.go) 进入 [对话轮次](internal/app/turn.go)，录音后由 [语音检测](internal/audio/vad.go) 判断说话是否结束。
2. [对话流程](internal/app/dialog.go) 识别文字，处理本地命令，结合角色和记忆构造请求。
3. [流式调度](internal/app/stream.go) 把模型增量送入 [断句器](internal/llm/splitter.go)，将语音合成结果按原文顺序交给播放器。

各功能包通过参数接收时间、网络或设备操作，避免反向导入 `app`。算法和存储测试留在所属包，跨包流程测试放在 `internal/app`。

## 本地验证

在本目录使用 Go 1.23 或更新版本。单独执行 `go test` 只检查入口包，完整检查使用以下命令。

```sh
gofmt -l .
go test -count=1 ./...
go vet ./...
go test -race -count=1 ./...
```

从仓库根目录执行 `python3 -m unittest discover -s tests` 和 `./build.sh`。构建脚本生成 Linux ARM64 可执行文件 `xya-ai`。设备操作见 [安装指南](../docs/AI_INSTALL.md)。
