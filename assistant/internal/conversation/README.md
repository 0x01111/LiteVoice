# conversation · 角色、记忆与会话状态

[memory.go](memory.go) 定义 `Session` 和 `Store`。`Turns` 是当前问答上下文，`Summary` 用于可选的后台摘要。清空记忆时要同步更新版本计数，避免旧请求重新写入已删除的内容。

## 修改入口

[roles.go](roles.go) 处理角色别名、提示词和跨日重置。切换角色后清空旧对话，保留同一句中的后续问题。[identity.go](identity.go) 负责称呼和家庭关系匹配。[utterance.go](utterance.go) 提供中文数字解析和敏感信息过滤，改写入规则时同时检查它。

## 验证

在 [assistant 模块目录](../../README.md) 执行 `go test ./internal/conversation`。

修改角色后同时运行 `go test ./internal/app -run TestRoleInline`，检查角色提示词确实进入模型请求。
