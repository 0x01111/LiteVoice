# 语音处理与技术选型

修改 Go 代码前，可先看[包目录与测试指南](../assistant/README.md)。

[返回 LiteVoice 首页](../README.md)

## 实现流程

```mermaid
flowchart TD
    A[原厂唤醒词] --> B[监听日志中的唤醒事件]
    B --> C[提示音与多通道录音]
    C --> D{检测到有效语音}
    D -->|否| A
    D -->|是| E[恢复原厂服务并调用 DeepSeek ASR]
    E --> F{识别后的文本}
    F -->|结束指令| G[告别语或提示音]
    G --> A
    F -->|明确指令| H[处理记忆、角色、设备或提醒等操作]
    F -->|天气| W[高德天气实况或预报]
    W --> K
    F -->|普通问题| I[组合角色、记忆和近期问答]
    I --> J[DeepSeek 流式生成文字并分句]
    J --> K[Stella 或 NAS 双语合成]
    H --> K
    K --> L[按顺序播放并预合成后续句子]
    L -->|未达到上限| C
    L -->|会话结束| A
```

以“十分钟后提醒我喝水”和“为什么运动后会口渴”为例，两句话都需要语音识别，但后续处理不同。

1. **听清问题。** [唤醒监听](../assistant/internal/app/wake.go) 发现唤醒标记后接管录音。[语音活动检测](../assistant/internal/audio/vad.go) 每 20 毫秒处理一帧，根据环境噪声判断开始和停顿，每次录音最长 14 秒。当前采用轮流说话的方式，请等播放结束再追问。
2. **区分操作和问答。** 第一条由[本地工具](../assistant/internal/app/tools.go)识别并交给[提醒调度器](../assistant/internal/reminder/reminders.go)保存，创建提醒无需模型推理，但要先成功合成并保存提醒音频。语音转文字与云端播报仍可能计费。第二条会结合[角色](../assistant/internal/conversation/roles.go)、[记忆](../assistant/internal/conversation/memory.go)和近期问答送入模型。模型也可请求查询设备状态、提醒和记忆。
3. **边生成边播报。** [流式管线](../assistant/internal/app/stream.go)将文本分句并按顺序排队，[语音模块](../assistant/internal/speech/client.go)选择合成服务。首段准备好即可播放，后续句子可提前合成。设备只在合成语音上应用语速与[峰值压缩](../assistant/internal/audio/loudness.go)，主音量则影响整台音箱。
4. **保存与继续。** 普通问答写入本轮上下文。启用[历史同步](../assistant/internal/nas/history.go)后，后台将记录发送到 NAS。下一次录音遇到静默、退出指令或达到循环上限时，会话结束并恢复等待唤醒。

## 一次提问会调用哪些服务？

以“苹果用英语怎么说？再造个句子”为例。小雅先把录音转成文字，DeepSeek 再生成类似“苹果是 apple。I ate an apple.”的文字回答。最后一步可以由云端或家里的 NAS 把同一段文字读出来。**更换朗读引擎不会更换对话模型。**

| 环节 | 本项目接入的接口 | 输入与输出 |
| --- | --- | --- |
| 语音识别（ASR） | DeepSeek `/v1/tools/asr` | 用户录音 → 问题文字 |
| 大模型对话 | DeepSeek `/chat/completions` | 问题、角色和上下文 → 流式文字回答。管理页可选 `deepseek-flash` 或 `deepseek-v4-pro` |
| 天气工具 | 高德 `/v3/config/district`、`/v3/weather/weatherInfo` | 必要时把城市名转成行政区划代码，再查天气，音箱将结果整理成可朗读的文字 |
| 云端语音合成（TTS） | DeepSeek `/v1/tools/tts`，音色 `stella` | 回答文字 → PCM 音频 |
| 自建语音合成（TTS） | NAS `POST /tts` | 回答文字 → Matcha 或 Piper 生成的 WAV 音频 |

例如“深圳明天要带伞吗？”会先经过 ASR。命中天气指令后，音箱直接查高德预报，再把天气结果交给 TTS，省去一次大模型推理。默认城市为深圳，可说“设置天气城市为杭州”。高德需要单独的 Web 服务 Key，使用 `./xiaoya-ai weather` 配置，重启助手后生效。

## 为什么选择 Go

小雅 AI-008 的存储和内存有限。LiteVoice 把模型推理交给云端或 NAS，音箱负责录音、收发请求、安排播放和执行设备指令。选择 Go，主要是为了让这部分程序容易部署，并能同时处理多项任务。

- **在电脑上编译，往音箱传一个文件。** [构建脚本](../build.sh)可以在 Mac 或 Linux 电脑上交叉编译 Linux ARM64 程序。项目只用 Go 标准库，连[管理页面](../assistant/internal/panel/panel.go)也通过 `go:embed` 编进程序。用 Go 1.23.12 实测，生成的静态可执行文件约 **6.0 MiB**。音箱无需安装 Go 或单独的 Web 服务器，录音和播放仍依赖原厂系统的 `arecord`、`aplay` 等工具。
- **第一句先播，后面的句子接着合成。** 比如让小雅讲故事时，播放第一句的同时，程序可以继续接收 DeepSeek 返回的文字，并把后续句子送去合成。[流式处理代码](../assistant/internal/app/stream.go)用 goroutine 并行处理这些步骤，用 channel 按原文顺序交给播放器。这样用户不必等整篇故事合成完才听到开头。
- **限制排队任务，控制内存开销。** 如果模型生成文字的速度快于音箱朗读，程序会用有容量限制的队列控制待合成和待播放的任务数量。[命令入口](../assistant/internal/app/cli.go)还为 Go 运行时设置了 **18 MiB 的内存软限制**。实际进程占用可能超过这个值，外部音频进程也会额外占用内存。

这套设计能让合成与播放重叠进行。要进一步缩短从说完问题到听见第一句的等待时间，还需要分别测量语音识别、模型首次返回文字和首段语音合成的耗时。
