# LiteVoice

小雅 AI-008 上的轻量语音助手，面向 Linux ARM64。沿用原厂唤醒，支持连续问答、角色切换、本地记忆、提醒、天气和语音增强。设备端使用一个 Go 程序和系统自带工具，管理页内嵌，无需在音箱上安装 Python、Docker 或数据库。

**开发预览版** · 已验证编译、单元测试和目标设备识别。尚未在空白设备上完成整套安装验证。其他型号和不同固件请先检查兼容性。

## 快速开始

需要一台已联网、已授权 USB ADB 且可写入 /userdata 的 AI-008。电脑使用 macOS 或 Linux，安装 Go 1.23+、Python 3 和 adb。设备需有 OrionOSClient、原厂唤醒日志、ALSA 工具及相应系统命令。安装只面向全新目录，遇到已有 /userdata/xya-ai 会退出。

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

本仓库只包含设备端。已有兼容服务可以执行以下命令，然后重启助手，在管理页选择语音模式。

```sh
./xiaoya-ai tts 'http://nas.example:5052/tts?model=matcha'
```

将示例域名替换为自己的地址。服务端接收 POST JSON（model、text、sid），返回单声道 16 位 PCM WAV。中英文切分由服务端负责。智能切换可能产生云端合成费用，仅 NAS 模式只限制语音合成，对话和识别仍走云端。停用前先在管理页保存“仅云端”，再运行 `./xiaoya-ai tts off` 并重启。

可选历史同步需要在设备目录提供 history-url（HTTPS 根地址）、nas.pem（可信证书）和 history-key（64 字节，无换行）。启用后将发送问题、回答和语音来源等信息。协议见 assistant/history.go。

## 开发

```sh
(cd assistant && go test ./... && go vet ./...)
./build.sh
```

生成的 xya-ai 为 Linux ARM64 二进制，CI 体积上限 8 MiB。内存占用需在设备上实测。请勿提交密钥、设备备份、录音或个人对话。

采用 Apache-2.0 许可证。仓库不含原厂固件、第三方模型权重或 NAS 服务。
