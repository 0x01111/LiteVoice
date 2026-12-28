# 设备兼容与固件检查

[返回 LiteVoice 首页](../README.md)

**开发预览版。** 目前只有 AI-008 有实机运行记录。日常使用版已在该设备上运行，仓库版经过编译、单元测试和已有设备识别，尚未在空白设备上完成全流程安装验证。

| 设备 | 支持情况 | 使用方式 |
| --- | --- | --- |
| 喜马拉雅小雅 AI-008，原厂 Orion 系统 | 当前适配目标 | 音箱负责唤醒、录音、工具执行、记忆和播放。不同固件需逐项核对下表 |
| 小雅其他型号、不同音频驱动或改装固件 | 未验证 | 先核对原厂进程、日志和声卡。仅型号相近或 CPU 相同无法确定兼容 |
| 树莓派、其他 ARM64 Linux 主机 | 暂无通用适配 | 需要替换唤醒、麦克风控制和声卡配置 |
| 普通蓝牙音箱 | 无法独立运行 | 仅具备蓝牙音频输入的设备无法安装本程序 |
| macOS、Linux 电脑 | 构建与安装端 | 使用 Go、Python 3 和 ADB。Windows 原生安装流程未验证 |
| 家庭 NAS | 可选服务端 | 可接入兼容的语音合成、对话记录或声纹服务。仓库不含这些服务的部署包 |

**原厂功能会受到短暂影响。** 录音前程序暂停原厂守护脚本并终止占用麦克风的 OrionOSClient，录音后恢复守护脚本，由它重新启动原厂客户端。程序另设超时恢复机制。期间原厂语音或音乐可能中断。若固件无法自动恢复原厂客户端，请勿启用自启动。

## 安装前核对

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
