# LiteVoice 设备操作指南

本仓库适配喜马拉雅小雅 AI-008。先确定用户要阅读、修改代码，还是实际操作音箱。只在用户要求部署、维护或卸载时操作相应设备。仓库里的测试不需要真实音箱。

## 先识别环境

1. 阅读 README 的设备条件和 [AI 安装步骤](docs/AI_INSTALL.md)。当前支持 macOS 和 Linux 安装端。检查 Python 3.9+、Go 1.23+、adb、USB 授权和用户提供的型号。已有编译产物时仍需确认来源与目标架构。
2. 多台设备用 ANDROID_SERIAL 选择明确的目标。运行 `./xiaoya-ai doctor`。检查失败时按失败项诊断，保留原厂进程和日志。不要根据 ARM64 架构推断其他型号兼容。发现已有目录时区分运行中的安装和失败残留。
3. 安装检查会播放提示音，录音会短暂接管原厂麦克风。避开播放和通话时段。未经用户要求不改自启、音量、管理码或 NAS。

## 执行路径

- 新装且输出 FRESH 时运行 `./install.sh --prepare`。脚本负责构建、空间检查、传输校验、设备和网络检查。看到 INSTALL_OK 后让用户在本地终端运行 `./xiaoya-ai setup` 隐藏输入 DeepSeek Key。不要让用户把密钥发到聊天、写入命令行或交给代理。
- 遇到 EXISTING 时先运行 `./xiaoya-ai verify`。用户已要求升级时运行 `./build.sh && ./xiaoya-ai upgrade`。保留原配置。无法判定版本或目录用途时先诊断，禁止直接删除目录重装。
- 天气和管理页按需在本地终端执行 `./xiaoya-ai weather` 和 `./xiaoya-ai panel`。后者会生成新的管理码，不用于查询现有管理码。不要转录输出中的密码、录音、对话或完整日志。
- 用 `./xiaoya-ai verify` 核对进程和 READY voice。只有真实唤醒、提问和追问成功才可报告语音链路已实测。用户已要求自启时，验证通过后调用 `./xiaoya-ai autostart`。不主动重启整台音箱。
- 出现问题按安装指南区分 `rollback`、`no-autostart` 和 `uninstall`。卸载把数据留在设备，备份仍含敏感信息。USB 断开或恢复校验失败时先核对设备状态，不重试破坏性操作。

## 开发与交付

运行 `python3 -m unittest discover -s tests`、`(cd assistant && go test ./... && go vet ./...)` 和 `./build.sh`。检查 git diff 和新增文件，禁止提交密钥、家庭地址、设备标识、模型、二进制和个人数据。汇报已验证步骤、未验证项目、备份位置和恢复方法。
