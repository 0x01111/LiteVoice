# NAS 双语合成与对话记录

[返回 LiteVoice 首页](../README.md)

**部署范围。** 本仓库提供音箱客户端。以下步骤需要另行准备兼容的 NAS 服务或单独的 `nas-tts-lab` 项目及模型文件。仅克隆 LiteVoice 无法启动 NAS 容器。使用前请核对模型许可证，尤其是 Matcha Baker 的非商业使用限制。

## 家庭部署参考

这套方案使用一台绿联 DH4300 Plus NAS，在一个 Docker 容器中用 sherpa-onnx 在 CPU 上运行两种语音模型。音箱只访问 **5052**，无需启动旧的 5050 服务。语音合成也不依赖对话记录服务。

| 文本 | NAS 合成方式 |
| --- | --- |
| “今天深圳天气怎么样？” | Matcha Baker 中文模型和 Vocos 声码器 |
| “How are you today?” | Piper 的美式英语 Lessac Medium 音色 |
| “早上好，Good morning!” | 中文和英文分段合成，统一为 22050 Hz 单声道 WAV，再按原顺序拼接。切换语言时能听到两种音色 |

## 接入音箱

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

## 可选对话记录

可选历史同步需要在设备目录提供 history-url（HTTPS 根地址）、nas.pem（可信证书）和 history-key（64 字节，无换行）。启用后将发送问题、回答和语音来源等信息。协议见 [history.go](../assistant/internal/nas/history.go)。
