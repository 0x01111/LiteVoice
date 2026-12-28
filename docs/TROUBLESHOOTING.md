# 故障排查

[返回 LiteVoice 首页](../README.md)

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

升级失败或需要卸载时，请参阅[升级、回滚与退出](AI_INSTALL.md#升级回滚与退出)。
