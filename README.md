# LiteVoice

让喜马拉雅小雅 **AI-008** 用 **DeepSeek 大模型**连续对话，用**高德地图天气 API** 查询实况和预报。说出原厂唤醒词，听到提示音后提问，回答播完即可追问。安装完成后可以拔掉 USB，电脑无需常开。

**推荐家庭方案：DeepSeek Flash 生成文字，NAS 负责朗读。** 中文用 Matcha，英文用 Piper，中英混合时自动分段。没有 NAS 也能使用，默认由 DeepSeek Stella 合成语音。

音箱端只需一个 Go 程序和原厂系统工具，管理页内嵌。音箱无需安装 Python、Docker 或数据库。语音识别和普通问答仍需联网。

[管理页面](#管理页面) · [服务与费用](#服务与费用) · [支持的设备](#支持的设备) · [功能和说法](#功能和说法) · [实现流程](#实现流程) · [为什么选择 Go](#为什么选择-go) · [快速开始](#快速开始) · [可选 NAS](#可选-nas) · [故障排查](#故障排查)

## 用 AI 安装

将下面这段话交给能操作本地终端的 Codex、Claude Code 或 Cursor。需要仓库访问权限，音箱需已授权 USB ADB。

> 请帮我安装 https://github.com/0x01111/LiteVoice 。我用的是小雅 AI-008。先阅读 AGENTS.md 并运行设备诊断。新装请自动编译、安装并验证，已有安装请保留数据。需要 API Key 时让我在本地终端输入。最后说明如何验证语音对话、升级和恢复。

也可自己运行 `./xiaoya-ai doctor`，确认是新设备后运行 `./install.sh`。已有安装请参考 [AI 安装、升级与回滚指南](docs/AI_INSTALL.md)。此流程需要电脑连接音箱，运行时不需要电脑。

## 管理页面

电脑和手机都可以在同一局域网内管理小雅。下图由仓库中的[管理页源码](assistant/panel.html)使用示例数据渲染。音量调整立即生效，模型、语音模式和语速等设置需点击“保存设置”。

**电脑端 · 家庭推荐配置**　DeepSeek Flash 生成回答，选择“仅 NAS”让 Matcha 和 Piper 负责中英文朗读。

![小雅电脑管理页，展示主音量、对话模型、仅 NAS 模式、语音增强和播放速度](docs/images/panel-desktop.png)

<details>
<summary>展开查看手机端 · 智能切换与云端回退</summary>

手机端采用单栏布局。示例中开启了 NAS 故障时改用 Stella 的选项，切换到云端合成可能产生费用。

<img src="docs/images/panel-mobile.png" alt="手机管理页，智能切换模式及 NAS 故障时使用 Stella 的选项" width="390">

</details>

## 服务与费用

### 一次提问会调用哪些服务？

以“苹果用英语怎么说？再造个句子”为例。小雅先把录音转成文字，DeepSeek 再生成类似“苹果是 apple。I ate an apple.”的文字回答。最后一步可以由云端或家里的 NAS 把同一段文字读出来。**更换朗读引擎不会更换对话模型。**

| 环节 | 本项目接入的接口 | 输入与输出 |
| --- | --- | --- |
| 语音识别（ASR） | DeepSeek `/v1/tools/asr` | 用户录音 → 问题文字 |
| 大模型对话 | DeepSeek `/chat/completions` | 问题、角色和上下文 → 流式文字回答。管理页可选 `deepseek-flash` 或 `deepseek-v4-pro` |
| 天气工具 | 高德 `/v3/config/district`、`/v3/weather/weatherInfo` | 必要时把城市名转成行政区划代码，再查天气，音箱将结果整理成可朗读的文字 |
| 云端语音合成（TTS） | DeepSeek `/v1/tools/tts`，音色 `stella` | 回答文字 → PCM 音频 |
| 自建语音合成（TTS） | NAS `POST /tts` | 回答文字 → Matcha 或 Piper 生成的 WAV 音频 |

例如“深圳明天要带伞吗？”会先经过 ASR。命中天气指令后，音箱直接查高德预报，再把天气结果交给 TTS，省去一次大模型推理。默认城市为深圳，可说“设置天气城市为杭州”。高德需要单独的 Web 服务 Key，使用 `./xiaoya-ai weather` 配置，重启助手后生效。

### 为什么优先把语音合成放到 NAS？

以一次家庭使用的费用分布为例，**云端朗读约占 94%**，其余约 6% 来自 Flash 对话和语音识别。这是该次用量的费用分布，不是单次问答报价或固定费率。实际金额取决于回答长度、使用频率和账户计费。

家里已有常开 NAS，尤其常听长回答、故事或练习英语时，建议先把 TTS 移到 NAS。这样仍保留云端模型生成的完整文字，日常朗读不再按云端 TTS 用量付费。NAS 会占用 CPU、内存和电力，ASR 和大模型调用仍可能产生费用。

| 管理页语音模式 | 朗读路径 | 适合谁 |
| --- | --- | --- |
| **仅 NAS（家庭推荐）** | 中文 Matcha，英文 Piper，混合句分别合成。NAS 不可用时不会自动转付费云端 | 已有常开 NAS，希望控制朗读费用 |
| 智能切换 | 日常语音优先走 NAS，英语陪练、讲故事等场景可直接走 Stella。还可开启 NAS 故障时的云端回退 | 愿意为部分场景的云端音色付费 |
| 仅云端 | 新合成全部使用 Stella | 没有 NAS 或希望先快速体验 |

如果希望英文也始终用 Piper，请选“仅 NAS”。智能切换中的“故障回退”只控制 NAS 失败后的处理，关闭它仍可能在英语陪练等场景使用 Stella。

## 支持的设备

**开发预览版。** 目前只有 AI-008 有实机运行记录。日常使用版已在该设备上运行，仓库版经过编译、单元测试和已有设备识别，尚未在空白设备上完成全流程安装验证。

| 设备 | 支持情况 | 使用方式 |
| --- | --- | --- |
| 喜马拉雅小雅 AI-008，原厂 Orion 系统 | 当前适配目标 | 音箱负责唤醒、录音、工具执行、记忆和播放。不同固件需逐项核对下表 |
| 小雅其他型号、不同音频驱动或改装固件 | 未验证 | 先核对原厂进程、日志和声卡。仅型号相近或 CPU 相同无法确定兼容 |
| 树莓派、其他 ARM64 Linux 主机 | 暂无通用适配 | 需要替换唤醒、麦克风控制和声卡配置 |
| 普通蓝牙音箱 | 无法独立运行 | 仅具备蓝牙音频输入的设备无法安装本程序 |
| macOS、Linux 电脑 | 构建与安装端 | 使用 Go、Python 3 和 ADB。Windows 原生安装流程未验证 |
| 家庭 NAS | 可选服务端 | 可接入兼容的语音合成、对话记录或声纹服务。仓库不含这些服务的部署包 |

### 安装前核对

建议先查看机身型号，再用下方只读命令检查固件。安装脚本会检查 ARM64、原厂可执行文件和数据目录，无法自动验证所有录音参数或恢复机制。

| 检查项 | 当前实现要求 |
| --- | --- |
| 系统和权限 | Linux，`uname -m` 返回 `aarch64`。已授权 ADB，能写入 `/userdata` 和 `/tmp`，有权控制原厂进程 |
| 原厂唤醒 | `/oem/OrionOSClient` 和 `watch_orion_service.sh` 在运行。唤醒后 `/userdata/user.log` 会追加 `OrionCore onKeyWordDetected ` 标记 |
| 录音 | ALSA `hw:0,0`，8 通道、16 kHz、16 位小端 PCM。程序通过 `/proc/asound/card0/pcm0c/sub0/status` 核对麦克风占用者 |
| 播放与音量 | `aplay` 的 `default` 输出支持单声道 24 kHz、16 位 PCM。当前 `amixer` 的 `Master` 映射按硬件 0–99 档实现 |
| 存储 | 主程序约 6–7 MiB（依 Go 版本而异），另需给语音缓存、提醒、记忆、日志及待同步记录留出空间 |
| 网络 | 云端接口需要 HTTPS。管理页依赖 `wlan0` 的私有 IPv4 地址和端口 8080 |
| 可选自启 | 需要固件存在可修改的 `/data/cfg/rockchip_test/auto_reboot.sh`，并提供 `flock` 等工具 |

以下命令假定只连接一台已授权设备。唤醒日志检查只打印是否匹配，不输出私人日志。

```sh
adb devices
adb shell 'uname -m; df -h /userdata; ls -l /oem/OrionOSClient'
adb shell 'pidof OrionOSClient; pidof watch_orion_service.sh; cat /proc/asound/card0/pcm0c/sub0/status'
adb shell 'for x in arecord aplay amixer setsid nohup sha256sum; do command -v "$x" || echo "missing $x"; done'
adb shell 'amixer get Master; ip -4 addr show wlan0'
# 用原厂唤醒词唤醒一次后执行
adb shell 'grep -q "OrionCore onKeyWordDetected " /userdata/user.log && echo WAKE_MARKER_FOUND'
```

**原厂功能会受到短暂影响。** 录音前程序暂停原厂守护脚本并终止占用麦克风的 OrionOSClient，录音后恢复守护脚本，由它重新启动原厂客户端。程序另设超时恢复机制。期间原厂语音或音乐可能中断。若固件无法自动恢复原厂客户端，请勿启用自启动。

## 功能和说法

| 功能 | 可以这样说或操作 | 实际行为 |
| --- | --- | --- |
| 连续问答 | “春天用英语怎么说？” → “用它造个句子。” | 上一轮播完后继续听。一次唤醒最多 12 次录音循环，普通模型问答保留最近 10 组作为短期上下文 |
| 结束对话 | “结束对话” | 退出本次会话。已准备告别音频时播放“对话结束，下次再聊”，缺少文件时使用提示音 |
| 角色切换 | “有哪些角色？”“切换成故事大王” | 内置小雅、英语老师、故事大王和百科博士，角色选择保存在设备上，次日恢复默认角色 |
| 长期记忆 | “记住我喜欢英文短句”“查看记忆”“忘记英文短句” | 支持跨会话保存和删除，部分信息需确认。相关记忆可随问题一起发给模型 |
| 主音量 | “把音量调到百分之六十”“当前音量” | 语音和网页支持 0–100%。回读硬件实际值，相邻百分比可能对应同一档。0 是最低档，未必完全静音 |
| 设备控制 | “打开蓝牙”“蓝牙状态”“设备状态”“现在几点” | 调用设备本地工具，蓝牙操作依赖原厂脚本和蓝牙命令 |
| 提醒和闹钟 | “十分钟后提醒我喝水”“每天晚上八点提醒我学习英语”“查看提醒”“取消1号提醒” | 支持相对时间、指定时间和每天重复，最多 8 条。按 UTC+8 运行，需要音箱开机且助手在运行 |
| 天气 | “今天天气怎么样？”“上海明天天气怎么样？” | 需配置高德 Web 服务 Key，未指定城市时默认深圳，可说“设置天气城市为杭州” |
| 管理页 | 在浏览器调音量、选择模型和语音模式 | 支持回答风格、语速 90%–110%、原始或 +4/+6 dB 语音增强。主音量立即生效，合成预览在浏览器播放 |
| 对话记录 | 在配套 NAS 页面按日期查看 | 需独立历史服务，可记录问题、回答、处理状态和合成来源。断网时暂存待发送记录 |
| 声音锁定（实验性） | “请锁定我的声音”“解除声音锁定” | 需要 NAS 声纹接口。发送最多 5 秒音频提取特征，仅本轮会话有效。多人重叠发言可能误判，不能用于身份认证 |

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

1. **听清问题。** [主程序](assistant/main.go) 发现唤醒标记后接管录音。[语音活动检测](assistant/stream.go) 每 20 毫秒处理一帧，根据环境噪声判断开始和停顿，每次录音最长 14 秒。当前采用轮流说话的方式，请等播放结束再追问。
2. **区分操作和问答。** 第一条由[本地工具](assistant/tools.go)识别并交给[提醒调度器](assistant/reminders.go)保存，创建提醒无需模型推理，但要先成功合成并保存提醒音频。语音转文字与云端播报仍可能计费。第二条会结合[角色](assistant/roles.go)、[记忆](assistant/memory.go)和近期问答送入模型。模型也可请求查询设备状态、提醒和记忆。
3. **边生成边播报。** [流式管线](assistant/stream.go)将文本分句并按顺序排队，[语音模块](assistant/speech.go)选择合成服务。首段准备好即可播放，后续句子可提前合成。设备只在合成语音上应用语速与[峰值压缩](assistant/loudness.go)，主音量则影响整台音箱。
4. **保存与继续。** 普通问答写入本轮上下文。启用[历史同步](assistant/history.go)后，后台将记录发送到 NAS。下一次录音遇到静默、退出指令或达到循环上限时，会话结束并恢复等待唤醒。

## 为什么选择 Go

小雅 AI-008 的存储和内存有限。LiteVoice 把模型推理交给云端或 NAS，音箱负责录音、收发请求、安排播放和执行设备指令。选择 Go，主要是为了让这部分程序容易部署，并能同时处理多项任务。

- **在电脑上编译，往音箱传一个文件。** [构建脚本](build.sh)可以在 Mac 或 Linux 电脑上交叉编译 Linux ARM64 程序。项目只用 Go 标准库，连[管理页面](assistant/panel.go)也通过 `go:embed` 编进程序。用 Go 1.23.12 实测，生成的静态可执行文件约 **6.0 MiB**。音箱无需安装 Go 或单独的 Web 服务器，录音和播放仍依赖原厂系统的 `arecord`、`aplay` 等工具。
- **第一句先播，后面的句子接着合成。** 比如让小雅讲故事时，播放第一句的同时，程序可以继续接收 DeepSeek 返回的文字，并把后续句子送去合成。[流式处理代码](assistant/stream.go)用 goroutine 并行处理这些步骤，用 channel 按原文顺序交给播放器。这样用户不必等整篇故事合成完才听到开头。
- **限制排队任务，控制内存开销。** 如果模型生成文字的速度快于音箱朗读，程序会用有容量限制的队列控制待合成和待播放的任务数量。[主程序](assistant/main.go)还为 Go 运行时设置了 **18 MiB 的内存软限制**。实际进程占用可能超过这个值，外部音频进程也会额外占用内存。

这套设计能让合成与播放重叠进行。要进一步缩短从说完问题到听见第一句的等待时间，还需要分别测量语音识别、模型首次返回文字和首段语音合成的耗时。

## 快速开始

需要一台已联网、已授权 USB ADB 且可写入 /userdata 的 AI-008。电脑使用 macOS 或 Linux，安装 Go 1.23+、Python 3.9+ 和 adb。设备需有 OrionOSClient、原厂唤醒日志、ALSA 工具及相应系统命令。下列分步命令与一键安装二选一。安装只面向全新目录，遇到已有 /userdata/xya-ai 会退出。

```sh
./build.sh
./xiaoya-ai status
./xiaoya-ai install
./xiaoya-ai panel    # 可选，保存终端显示的管理码
./xiaoya-ai setup    # 交互输入 DeepSeek Key 并启动
./xiaoya-ai status
```

默认选择唯一已授权设备。多台设备时用 ANDROID_SERIAL 指定，ADB 可指定工具路径。看到 READY voice 后尝试唤醒并提问，说“结束对话”退出。管理页地址见启动日志中的 settings 行，通常使用音箱 WLAN 地址的 8080 端口。管理页使用明文 HTTP，仅限可信局域网。再次运行 panel 会重置管理码，重启助手后生效。

默认使用 DeepSeek 对话、ASR 和 TTS，账户需能访问程序所用接口，可能产生费用。录音及对话上下文会发送给云端，相关记忆也可能进入上下文。密钥和记忆保存在设备目录，请限制 ADB 访问。未配置历史服务时不会向 NAS 同步对话。

## 日常管理

- 停止用 `./xiaoya-ai stop`，等待约 9 秒后用 `./xiaoya-ai start`。配置调整后重启助手。
- `./xiaoya-ai weather` 交互输入高德 Web 服务 Key。默认深圳，可在设备目录中写入名为 weather-city 的六位城市行政区划代码文件（无换行）。提醒使用 UTC+8。
- `./xiaoya-ai autostart` 会备份并修改原厂 /data/cfg/rockchip_test/auto_reboot.sh，需固件支持。建议手动启动成功后再启用。用 `./xiaoya-ai no-autostart` 取消自动启动，保留启动脚本中的条件块。再执行 stop 可停止当前助手。forget 仅删除 DeepSeek 密钥，保留个人记忆和其他配置。

## 可选 NAS

### 家庭部署参考

这套方案使用一台绿联 DH4300 Plus NAS，在一个 Docker 容器中用 sherpa-onnx 在 CPU 上运行两种语音模型。音箱只访问 **5052**，无需启动旧的 5050 服务。语音合成也不依赖对话记录服务。

| 文本 | NAS 合成方式 |
| --- | --- |
| “今天深圳天气怎么样？” | Matcha Baker 中文模型和 Vocos 声码器 |
| “How are you today?” | Piper 的美式英语 Lessac Medium 音色 |
| “早上好，Good morning!” | 中文和英文分段合成，统一为 22050 Hz 单声道 WAV，再按原顺序拼接。切换语言时能听到两种音色 |

**部署范围。** 本仓库提供音箱客户端。以下步骤需要另行准备兼容的 NAS 服务或单独的 `nas-tts-lab` 项目及模型文件。仅克隆 LiteVoice 无法启动 NAS 容器。使用前请核对模型许可证，尤其是 Matcha Baker 的非商业使用限制。

1. 在准备好模型的独立 `nas-tts-lab` 项目中运行 `./stage.sh`，把生成的 `dist/nas-tts-lab` 目录上传到 NAS。在该目录运行 `docker compose up -d --build`，或在绿联 Docker 项目管理中按 Compose 文件部署。参考配置的容器内存上限为 768 MiB。
2. 将下面的 `nas.example` 换成音箱可访问的 NAS 内网地址。在同一网络的电脑上检查健康状态和中英文合成。健康检查应列出 `matcha` 和 `piper-en`，混合试听的响应头应包含 `X-Engine: Matcha + Piper`。服务仅供可信内网使用。

```sh
curl -fsS http://nas.example:5052/health
curl -fsS -D - http://nas.example:5052/tts \
  -H 'Content-Type: application/json' \
  -d '{"model":"matcha","sid":0,"text":"早上好，Good morning!"}' \
  -o preview.wav
```

3. 在连接音箱的电脑上，从 LiteVoice 目录运行以下命令。确认输出包含 `TTS_LOCAL_OK` 后再重启助手。

```sh
./xiaoya-ai tts 'http://nas.example:5052/tts?model=matcha'
./xiaoya-ai stop
sleep 9
./xiaoya-ai start
```

4. 在管理页将对话模型设为 **DeepSeek Flash**，语音模式设为**仅 NAS**。保存后可以请小雅用中英文分别回答，再试一句中英混合的翻译。地址中的 `model=matcha` 用于选择客户端的 WAV 接口。英文仍由服务端自动交给 Piper。若已启用对话记录，可通过每条回答的语音来源核对实际使用的引擎。

要停用 NAS 合成，先在管理页保存“仅云端”，再运行 `./xiaoya-ai tts off` 并重启助手。

### 可选对话记录

可选历史同步需要在设备目录提供 history-url（HTTPS 根地址）、nas.pem（可信证书）和 history-key（64 字节，无换行）。启用后将发送问题、回答和语音来源等信息。协议见 assistant/history.go。

## 故障排查

先运行 `./xiaoya-ai status` 查看助手进程和最近五行日志。下面按执行顺序列出常见问题。

| 现象 | 优先检查 |
| --- | --- |
| 找不到设备或同时连接多台 | 运行 `adb devices`。设备应显示为 `device`。多台设备请先设置 `export ANDROID_SERIAL=目标序列号` |
| 安装提示已有目录 | 脚本会保护原安装。先确认现有版本和备份，目录内可能有密钥、记忆和提醒，避免直接删除 |
| 启动后没有 `READY voice` | 检查联网状态和日志。出现 `key check HTTP 401` 或 `403` 时核对账户权限与密钥。停止助手后用 `./xiaoya-ai setup` 重新配置 |
| 原厂能唤醒，助手没有提示音 | 核对日志标记和录音占用者。`factory client unavailable` 表示原厂客户端、守护脚本或录音设备状态未满足要求 |
| 有提示音却没有回答 | 等提示音结束再说话。若出现 `VAD silent exit`，检查麦克风与环境噪声。若识别或合成报错，分别核对对应接口和账户权限 |
| 管理页打不开 | 确认执行过 `./xiaoya-ai panel` 并重启助手。用同一局域网内的浏览器打开启动日志里 settings 对应的地址，端口为 8080 |
| NAS 模式无声 | 在管理页切换到“仅云端”作对照。用 `./xiaoya-ai tts` 查看配置地址，检查音箱能否访问该地址、URL 是否含 `model=matcha`、服务是否返回兼容 WAV |
| 退出时只有提示音 | 缺少固定告别音频时会播放提示音。已配置密钥后可执行下方命令生成一次，可能产生语音合成费用 |

```sh
adb shell 'cd /userdata/xya-ai && ./assistant prepare-farewell'
```

## 开发

```sh
(cd assistant && go test ./... && go vet ./...)
./build.sh
```

生成的 xya-ai 为 Linux ARM64 二进制，CI 体积上限 8 MiB。内存占用需在设备上实测。请勿提交密钥、设备备份、录音或个人对话。

采用 Apache-2.0 许可证。仓库不含原厂固件、第三方模型权重或 NAS 服务。
