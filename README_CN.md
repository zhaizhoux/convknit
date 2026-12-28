# convknit

**纯 Go 零依赖多轮 LLM 对话原子上下文压缩与 API 协议不变量审计 CLI。**

彻底根除 Agent 生产环境中的 `context_length_exceeded` 与 `tool_calls` 孤儿消息 HTTP 400 报错：将 `assistant(tool_calls)` 与对应 `tool` 返回视为不可拆分原子组，优先头尾折叠超大工具输出，再按最旧原子组安全裁剪，同时置顶保护 `system` 提示词与末尾用户意图。

## 核心特性

- **6 项 API 不变量与上下文预算审计（`CV001`–`CV006`）**：检出孤儿工具返回、未响应 `tool_calls`、上下文溢出、相邻同角色冲突（破坏 Anthropic 严格交替）、超大工具输出与非首条 `system` 消息。
- **原子化安全压缩（`convknit fit`）**：自动清理孤儿消息、头尾折叠超大工具输出、按不可拆原子组丢弃最旧历史并合并同角色消息，确保压缩后 `100/100` 零 HTTP 400 隐患。

## 快速开始

```bash
go install github.com/zhaizhoux/convknit/cmd/convknit@latest

# 1) 100% 离线体验审计 → 原子压缩 → 复检全流程
convknit demo

# 2) 校验并压缩多轮对话 JSON
convknit check session.json --max-tokens 8192 --reserve-output 1024
convknit fit session.json --max-tokens 8192 --reserve-output 1024 --out fitted.json
```

## 开源协议

MIT License — 详见 [LICENSE](LICENSE)。
