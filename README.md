# lany-agent-cli

**Lany.Xs · LanyXiaosheng** — 极速、高颜值、原生中文的终端 AI 编程智能体（基于 Go + Bubble Tea v2 二次开发）。

> 完整使用手册（安装、快捷键、Skills、MCP、自定义命令、主题调色、Magpie / CC-Switch 接入）请查看 **[USER_GUIDE.md](./USER_GUIDE.md)**。

```text
  ██   ▄▀▄  █▄ █  ▀▄▀  │  Lany.Xs · LanyXiaosheng
  ██▄  █▀█  █ ▀█   █   │  lany-agent-cli · v1.0.0
  ─────────────────────┴─────────────────────────────────────
```

## 核心特性

- **极致性能与单二进制分发**：Go 原生编译，毫秒级冷启动，内置 Elm 架构 TUI（Bubble Tea v2 + Lip Gloss v2），流式输出与大段 Diff 渲染不闪烁。
- **专属高颜值内置主题**：
  - `lany-aurora`（默认）：极光蓝紫暗夜，深空曜石底 + 紫青渐变字标 + 专属代码高亮
  - `lany-ink`：水墨青瓷，东方极简暗色
  - `lany-daylight`：晴空纸白，高对比度浅色模式
  - 支持在终端内按 `ctrl+p` 输入 `主题` 或 `themes` 实时预览、切换与在线调色
- **全中文交互体验**：CLI 帮助、命令面板（同时保留英文别名搜索）、主题管理、历史会话、模型切换、工作模式、权限审批与退出横幅全面中文化。
- **原生兼容 Magpie 与 CC-Switch 本地代理**：
  - 自动探测本机运行的 **Magpie**（默认 `127.0.0.1:3425`）与 **CC-Switch**（默认 `127.0.0.1:15721`）
  - 本机回环请求强制直连，彻底绕过 Clash / Surge 等系统代理避免回环卡死
  - 自动兼容 OpenAI（Chat Completions / Responses）与 Anthropic Messages 双协议及鉴权头，自动补全上下文窗口、最大输出 Token、视觉与深度思考能力
- **独立配置空间**：默认配置位于 `~/.config/lany/lany.json`，数据目录 `~/.local/share/lany`，项目配置 `.lany/` / `lany.json` / `LANY.md`，与上游工具完全隔离。

## 快速构建与安装

需要 Go `1.27+`：

```bash
git clone https://github.com/LanyXiaosheng/lany-agent-cli.git
cd lany-agent-cli
go build -o lany-agent-cli .
```

将二进制软链接到 `PATH`（可选同时建短命令 `lany`）：

```bash
ln -sf "$(pwd)/lany-agent-cli" ~/.local/bin/lany-agent-cli
ln -sf "$(pwd)/lany-agent-cli" ~/.local/bin/lany
```

## 接入 Magpie / CC-Switch

默认端口运行时**免配置自动识别**；如需自定义端口或密钥，可在 `~/.config/lany/lany.json` 中配置：

```json
{
  "providers": {
    "magpie": {
      "name": "Magpie",
      "type": "magpie",
      "base_url": "http://127.0.0.1:3425/v1",
      "api_key": "magpie"
    },
    "ccswitch": {
      "name": "CC-Switch",
      "type": "ccswitch",
      "base_url": "http://127.0.0.1:15721",
      "api_key": "cc-switch"
    }
  }
}
```

## 开源致谢与协议

本项目基于 [charmbracelet/crush](https://github.com/charmbracelet/crush) 二次开发，遵循原项目协议 `FSL-1.1-MIT`（详见 [LICENSE.md](./LICENSE.md)）。
