<p align="center">
  <img src="./assets/hero-banner.svg" alt="lany-agent-cli — Lany.Xs · LanyXiaosheng" width="100%" />
</p>

<p align="center">
  <img src="https://img.shields.io/badge/Go-1.27+-00ADD8?style=for-the-badge&logo=go&logoColor=white" alt="Go 1.27+" />
  <img src="https://img.shields.io/badge/TUI-Bubble%20Tea%20v2-C084FC?style=for-the-badge" alt="Bubble Tea v2" />
  <img src="https://img.shields.io/badge/Gateway-Magpie%20%26%20CC--Switch-34D399?style=for-the-badge" alt="Magpie & CC-Switch" />
  <img src="https://img.shields.io/badge/UI-中文原生-38BDF8?style=for-the-badge" alt="中文原生" />
  <img src="https://img.shields.io/badge/License-FSL--1.1--MIT-64748B?style=for-the-badge" alt="License FSL-1.1-MIT" />
</p>

<p align="center">
  <strong>Lany.Xs · LanyXiaosheng 打造的极速、高颜值、原生中文终端 AI 编程智能体</strong>
</p>

<p align="center">
  <a href="#-界面全景预览">界面预览</a> •
  <a href="#-三套专属高颜值主题">专属主题</a> •
  <a href="#-magpie--cc-switch-原生兼容">本地代理兼容</a> •
  <a href="#-快速安装与使用">快速安装</a> •
  <a href="#-skills-与-mcp-扩展">Skills &amp; MCP</a> •
  <a href="./USER_GUIDE.md">📖 完整操作手册</a>
</p>

---

## ✨ 界面全景预览

基于 Go 原生编译与 **Bubble Tea v2 + Lip Gloss v2** 打造的双栏终端工作台：毫秒级冷启动、流式输出与大段 Diff 零闪烁，左侧专注对话与代码修改，右侧实时展示模型、上下文用量、修改文件、LSP、MCP 与 Skills 状态。

<p align="center">
  <img src="./assets/preview-main.svg" alt="lany-agent-cli 主界面预览" width="100%" />
</p>

---

## 🚀 核心特性

| 能力 | 说明 |
| :--- | :--- |
| ⚡ **极速单二进制** | Go 原生静态编译、零运行时依赖、毫秒级启动、内存占用低，拷到哪都能秒开 |
| 🎨 **高颜值终端美学** | 内置三套 Lany 专属配色 + 7 套经典主题，支持实时全屏预览、`Ctrl+E` 在线调色与终端透明背景 |
| 🇨🇳 **全中文原生体验** | 主命令帮助、命令面板（保留英文别名搜索）、主题/模型/会话弹窗、权限审批与退出横幅全面中文化 |
| 🔌 **Magpie & CC-Switch 零配置** | 自动探测 `127.0.0.1:3425` / `15721`，**回环强制直连绕过系统代理**，自动补全上下文与思考能力 |
| 🧩 **Skills · MCP · LSP 全生态** | 原生互通 `~/.agents/skills` / `~/.claude/skills`，支持 `stdio` / `http` / `sse` / `OAuth` MCP 与 LSP 自动诊断 |
| 🛡️ **独立配置与安全审批** | 独立配置空间 `~/.config/lany` 与独立 Socket，提供标准 / 规划 / YOLO / 超管四档工作模式 |

---

## 🎨 三套专属高颜值主题

进入界面后按 `Ctrl+P` 输入 **`主题`** 或 **`themes`** 即可上下键实时全屏预览，选中按 `Ctrl+E` 可直接进入在线调色器微调色板；搜索 **`透明`** 可一键继承 Ghostty / WezTerm / Warp / iTerm2 的毛玻璃背景。

<p align="center">
  <img src="./assets/preview-themes.svg" alt="lany-agent-cli 三套专属主题预览" width="100%" />
</p>

---

## 🔌 命令面板 & Magpie / CC-Switch 原生兼容

无需繁琐配置——只要本机开着 **Magpie**（默认 `127.0.0.1:3425`）或 **CC-Switch**（默认 `127.0.0.1:15721`），`lany-agent-cli` 启动时自动发现并接入它们代理出来的全部模型（Claude / GPT-5 / Codex / Gemini / Kimi / GLM / DeepSeek 等），自动处理 OpenAI / Anthropic 双协议与鉴权头，且本机回环流量强制直连，绝不会被 Clash / Surge 系统代理卡死。

<p align="center">
  <img src="./assets/preview-workflows.svg" alt="命令面板与 Magpie / CC-Switch 模型切换预览" width="100%" />
</p>

<details>
<summary><strong>📌 自定义 Magpie / CC-Switch 端口或密钥配置示例（点击展开）</strong></summary>

编辑 `~/.config/lany/lany.json`（或项目根目录 `./lany.json`）：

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
      "api_key": "你的-token-或留空"
    }
  }
}
```

</details>

---

## 📦 快速安装与使用

### 一键安装（macOS / Linux，推荐）

```bash
curl -fsSL https://raw.githubusercontent.com/LanyXiaosheng/lany-agent-cli/master/scripts/install.sh | sh
```

脚本会自动识别系统与架构，从 [Releases](https://github.com/LanyXiaosheng/lany-agent-cli/releases) 下载最新版压缩包、校验 `checksums.txt`，安装到 `~/.local/bin/lany-agent-cli` 并创建短命令 `lany`。指定版本：`VERSION=v1.0.0 curl -fsSL ... | sh`。

**Windows**：从 [Releases](https://github.com/LanyXiaosheng/lany-agent-cli/releases) 下载 `lany-agent-cli_*_Windows_x86_64.zip`（ARM64 选 `*_Windows_arm64.zip`），解压后把 `lany-agent-cli.exe` 放进 `PATH` 中的目录。

也可以手动到 [Releases](https://github.com/LanyXiaosheng/lany-agent-cli/releases) 下载任意平台压缩包（含 shell 补全与 man 手册），用 `checksums.txt` 校验后解压使用。

### 从源码构建

需要 **Go 1.27+**（macOS 可通过 `brew install go` 安装）：

```bash
git clone https://github.com/LanyXiaosheng/lany-agent-cli.git
cd lany-agent-cli
go build -o lany-agent-cli .

# 配置全局命令（推荐同时建短命令 lany）
mkdir -p ~/.local/bin
ln -sf "$(pwd)/lany-agent-cli" ~/.local/bin/lany-agent-cli
ln -sf "$(pwd)/lany-agent-cli" ~/.local/bin/lany
```

### 常用启动方式
```bash
lany                                           # 交互式全屏 TUI
lany run "总结这个仓库的目录架构"                # 非交互单次执行
git diff | lany run "生成规范中文 commit 信息"  # 管道处理
lany -C                                        # 继续最近一次会话
lany -y                                        # YOLO 模式（自动放行常规操作）
```

---

## 🧩 Skills 与 MCP 扩展

### 添加 Skills（即放即用）
每个 Skill 是一个包含 `SKILL.md` 的文件夹，自动扫描以下目录：
- **全局**：`~/.config/lany/skills/`、`~/.agents/skills/`、`~/.claude/skills/`
- **项目级**：`.lany/skills/`、`.agents/skills/`、`.claude/skills/`、`.cursor/skills/`
- 在 `SKILL.md` 头部加上 `user-invocable: true`，按 `Ctrl+P` → `Tab` 切到「用户」页即可手动触发；也可在 `lany.json` 中通过 `options.skills_paths` 挂载任意技能库目录。

### 添加 MCP 服务（支持 `stdio` / `http` / `sse` / `OAuth`）
在 `~/.config/lany/lany.json` 中添加 `mcp` 配置，右侧边栏会实时显示在线状态与工具数：

```json
{
  "mcp": {
    "filesystem": {
      "type": "stdio",
      "command": "npx",
      "args": ["-y", "@modelcontextprotocol/server-filesystem", "/path/to/dir"],
      "timeout": 20
    },
    "context7": {
      "type": "http",
      "url": "https://mcp.context7.com/mcp",
      "headers": { "CONTEXT7_API_KEY": "$CONTEXT7_API_KEY" }
    },
    "linear": {
      "type": "http",
      "url": "https://mcp.linear.app/mcp",
      "oauth": true
    }
  }
}
```

---

## ⌨️ 高频快捷键速查

| 快捷键 | 功能 | 快捷键 | 功能 |
| :--- | :--- | :--- | :--- |
| `Ctrl+P` / `/` | 命令面板（中英文检索） | `@` | 模糊搜索并引用文件 |
| `Ctrl+L` | 切换主力 / 轻量模型 | `Ctrl+S` | 历史会话管理 |
| `Alt+M` / `Shift+Tab` | 切换工作模式 | `Ctrl+Y` | 快速开关 YOLO 模式 |
| `Ctrl+N` | 新建会话 | `Ctrl+B` | 显示 / 隐藏侧边栏 |
| `Ctrl+D` | 展开 / 收起工具详情 | `Ctrl+V` | 粘贴剪贴板图片 |

> 更多进阶玩法（自定义带参斜杠命令、LSP 语言服务、配置层级优先级、`lanyrc` 脚本化配置、非交互自动化）请阅读完整手册 👉 **[USER_GUIDE.md](./USER_GUIDE.md)**。

---

## 📄 致谢与开源协议

本项目由 **LanyXiaosheng（Lany.Xs）** 基于 [charmbracelet/crush](https://github.com/charmbracelet/crush) 深度定制开发，遵循原项目协议 `FSL-1.1-MIT`（详见 [LICENSE.md](./LICENSE.md)）。
