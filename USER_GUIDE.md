# lany-agent-cli 完整操作手册

> **Lany.Xs · LanyXiaosheng** — 极速、高颜值、原生中文的终端优先 AI 编程智能体使用指南。

---

## 目录

1. [安装与全局快捷启动](#1-安装与全局快捷启动)
2. [日常使用与核心快捷键](#2-日常使用与核心快捷键)
3. [工作模式与权限控制](#3-工作模式与权限控制)
4. [模型配置（Magpie / CC-Switch / 自定义 API）](#4-模型配置magpie--cc-switch--自定义-api)
5. [如何添加和管理 Skills](#5-如何添加和管理-skills)
6. [如何添加和管理 MCP 服务](#6-如何添加和管理-mcp-服务)
7. [自定义斜杠命令（Prompt 模板）](#7-自定义斜杠命令prompt-模板)
8. [项目上下文（LANY.md / AGENTS.md）与 LSP](#8-项目上下文lanymd--agentsmd与-lsp)
9. [主题切换与在线调色](#9-主题切换与在线调色)
10. [非交互模式、管道与常用子命令](#10-非交互模式管道与常用子命令)
11. [配置文件层级与目录速查](#11-配置文件层级与目录速查)

---

## 1. 安装与全局快捷启动

### 从源码编译
```bash
git clone https://github.com/LanyXiaosheng/lany-agent-cli.git
cd lany-agent-cli
go build -o lany-agent-cli .
```

### 配置全局命令（推荐同时配置短命令 `lany`）
```bash
mkdir -p ~/.local/bin
ln -sf "$(pwd)/lany-agent-cli" ~/.local/bin/lany-agent-cli
ln -sf "$(pwd)/lany-agent-cli" ~/.local/bin/lany
```
之后在任意项目目录直接输入 `lany` 或 `lany-agent-cli` 即可秒开进入 TUI。

---

## 2. 日常使用与核心快捷键

### 常用交互操作
- **直接输入需求**：按 `Enter` 发送，按 `Ctrl+J` 或 `Shift+Enter` 换行。
- **引用项目文件**：在输入框打 `@` 呼出文件模糊搜索，选中即可把文件作为上下文附件。
- **呼出斜杠命令**：在输入框行首打 `/` 呼出内联补全，按「命令 / 技能」分组展示内置命令与可用 Skills，继续输入可模糊过滤；上下键选择、`Enter` 插入到输入框，再按 `Enter` 发送执行。按 `Ctrl+P` 可打开完整命令面板（支持 Tab 切换「系统 / 用户 / MCP」）。
- **粘贴图片 / 截屏**：按 `Ctrl+V` 直接粘贴剪贴板图片（需当前模型支持视觉能力），或 `Ctrl+F` 打开文件选择器。
- **终端内直接执行 Shell**：在输入框以 `!` 开头（如 `!git status`）可直接运行本地命令并把输出纳入当前会话上下文。

### 内置斜杠命令

| 命令 | 别名 | 作用 |
| :--- | :--- | :--- |
| `/clear` | `/new` | 新建会话，清空当前对话（等价于 `Ctrl+N`） |
| `/compact [说明]` | `/summarize` `/compress` | 压缩当前会话上下文；可选说明会作为压缩指令 |
| `/context` | — | 只读弹窗查看当前模型、上下文窗口、Token 用量、费用与推理强度 |
| `/usage` | — | 只读弹窗查看会话 Token / 费用与提供商配额（支持配额接口时自动刷新） |
| `/model` | `/models` | 打开模型切换面板（等价于 `Ctrl+L`） |
| `/effort [级别]` | `/reasoning` `/thinking` | 打开推理强度面板，或直接 `/effort high` 设定级别；仅支持思考开关的模型可 `/effort on` / `off` 或直接切换 |
| `/plan` | — | 切换到计划（Plan）模式 |
| `/mode` | `/modes` | 打开工作模式菜单（标准 / 计划 / YOLO / 超管） |
| `/sessions` | `/session` | 切换、重命名或删除历史会话（等价于 `Ctrl+S`） |
| `/mcp` | `/mcps` | 管理 MCP 服务开关 |
| `/skills` | — | 管理 Skills 开关 |
| `/theme` | `/themes` | 打开主题配色面板 |

> 同名时 **Skill / 自定义命令优先于内置斜杠命令**，冲突的内置命令不会出现在补全列表里。未匹配到任何 Skill、自定义命令或内置命令的 `/xxx` 文本会按普通消息发给模型。

### 快捷键速查表

| 快捷键 | 功能 |
| :--- | :--- |
| `Ctrl+P` | 打开完整命令面板（支持 Tab 切换「系统 / 用户 / MCP」） |
| `/` | 在输入框行首打开内联斜杠补全（内置命令 + Skills，分组展示） |
| `Ctrl+L` | 切换主力模型 / 轻量模型 |
| `Ctrl+S` | 切换、重命名或删除历史会话 |
| `Ctrl+N` | 新建会话（等价于 `/clear`） |
| `Alt+M` / `Shift+Tab` | 打开工作模式菜单 / 快速轮换模式 |
| `Ctrl+Y` | 快速开关 YOLO 自动执行模式 |
| `Ctrl+B` | 显示 / 隐藏右侧信息栏 |
| `Ctrl+T` | 显示 / 隐藏待办清单（To-Dos）与消息队列 |
| `Ctrl+D` | 展开 / 收起工具调用详情 |
| `Ctrl+O` | 在外部编辑器（`$EDITOR`）中编辑长提示词 |
| `Tab` | 在输入框、对话区与侧边栏之间切换焦点 |
| `Esc` | 中断当前模型生成 / 关闭弹窗 |
| `Ctrl+G` | 展开 / 收起底部完整快捷键帮助 |
| `Ctrl+C` | 打开退出确认（连续按两次直接退出） |

---

## 3. 工作模式与权限控制

按 `Alt+M`（或点击左下角模式徽章）可随时切换 4 种模式，按 `Shift+Enter` 可将某模式设为默认启动模式：

| 模式 | 说明 | 命令行参数 |
| :--- | :--- | :--- |
| **标准（Normal）** | 改文件、执行命令前先弹窗确认（支持 `a` 允许、`s` 本会话允许、`d` 拒绝） | `lany --normal` |
| **规划（Plan）** | 只读分析代码库并先和你对齐实现方案，确认后再切换执行写代码 | `Shift+Tab` 切换 |
| **YOLO** | 自动放行常规读写与命令，但仍拦截高危破坏性命令 | `lany -y` |
| **超管（Sysadmin）** | 跳过全部确认且不做任何拦截（请仅在受控环境谨慎使用） | `lany -yy` 或 `lany --sysadmin` |

---

## 4. 模型配置（Magpie / CC-Switch / 自定义 API）

全局配置文件路径：`~/.config/lany/lany.json`（也可使用项目级 `./lany.json` 覆盖）。

### 4.1 Magpie 与 CC-Switch（零配置自动识别）
只要本机正在运行：
- **Magpie**：默认 `http://127.0.0.1:3425/v1`
- **CC-Switch**：默认 `http://127.0.0.1:15721`

启动 `lany` 会自动探测到它们（且**自动绕过 Clash/Surge 系统代理**，绝不卡环路），按 `Ctrl+L` 就能直接看到并选用它们代理出来的全部模型（自动补全上下文窗口、最大输出 Token、视觉与思考能力）。

如果你改过端口或设置了密钥，可在 `~/.config/lany/lany.json` 里显式声明：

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

> 也可以通过环境变量覆盖：`MAGPIE_BASE_URL`、`MAGPIE_API_KEY`、`CCSWITCH_BASE_URL`、`CCSWITCH_API_KEY`；若想关闭自动探测可设 `LANY_DISABLE_LOCAL_GATEWAYS=1`。

### 4.2 接入任意 OpenAI / Anthropic 兼容中转站
```json
{
  "providers": {
    "my-relay": {
      "name": "我的中转站",
      "type": "completions",
      "base_url": "https://api.example.com/v1",
      "api_key": "$MY_RELAY_API_KEY"
    },
    "my-claude-relay": {
      "name": "Claude 中转",
      "type": "messages",
      "base_url": "https://claude-relay.example.com",
      "api_key": "$MY_CLAUDE_KEY"
    }
  }
}
```
- `type` 支持：`completions`（OpenAI Chat）、`responses`（OpenAI Responses / Codex）、`messages`（Anthropic Messages）、`magpie`、`ccswitch`、`ollama`、`litellm`、`lmstudio`、`llamacpp`。
- 不写 `models` 数组时，Lany 会自动请求 `/v1/models` 发现可用模型；如果中转不支持 `/v1/models`，可以手动补上 `models` 列表：
```json
"models": [
  {
    "id": "claude-sonnet-4-6",
    "name": "Claude Sonnet 4.6",
    "context_window": 200000,
    "default_max_tokens": 16384
  }
]
```

---

## 5. 如何添加和管理 Skills

`lany-agent-cli` 原生遵循 **Agent Skills 开放标准**，每个 Skill 是一个包含 `SKILL.md` 的文件夹。

### 5.1 自动扫描目录（放入即生效，无需改配置）

**全局 Skills 目录**（所有项目通用）：
- `~/.config/lany/skills/`（专属目录）
- `~/.config/agents/skills/`
- `~/.agents/skills/`（与 Antigravity / Codex / Claude 等生态直接互通！）
- `~/.claude/skills/`

**项目级 Skills 目录**（仅当前仓库生效，优先级更高）：
- `.lany/skills/`
- `.agents/skills/`
- `.claude/skills/`
- `.cursor/skills/`

### 5.2 挂载自定义 Skills 文件夹（如你的总技能库）
在 `~/.config/lany/lany.json` 中追加任意目录：
```json
{
  "options": {
    "skills_paths": [
      "/Users/lany-xiaosheng/Desktop/990Pro/AI项目/02-Skills与智能体/lany-ui-skill/skills",
      "./my-project-skills"
    ]
  }
}
```
也支持环境变量 `LANY_SKILLS_DIR=/path/to/skills` 指定单一全局技能目录。

### 5.3 编写一个自己的 Skill
在 `~/.config/lany/skills/code-review/SKILL.md` 创建文件：

```markdown
---
name: code-review
description: 深度审查当前 Git Diff 的安全隐患、性能瓶颈与边界条件。
user-invocable: true
---

# 代码审查工作流

1. 先运行 `git diff` 查看全部改动；
2. 逐文件排查空指针、并发竞争、错误处理和性能退化；
3. 按「严重 / 建议 / 亮点」分级给出带行号的修复方案。
```

- Skill 默认即可被用户调用：在输入框行首直接输入 `/code-review 可选参数` 发送，或输入 `/` 从补全弹窗的「技能」分组选择；按 `Ctrl+P` → `Tab` 切到「用户」标签页，也可以 `user:code-review`（或项目级 `project:code-review`）手动触发。不希望用户调用时写 `user-invocable: false`（该 Skill 也不会出现在 `/` 补全或按斜杠名解析）。
- 正文里的 `$ARGUMENTS` 会替换为 `/code-review` 后面的参数；没有该占位符时参数会附加在 Skill 正文末尾。
- 如果只希望你手动触发、不希望模型自动调用，可追加 `disable-model-invocation: true`。
- `description` 尽量在前 200 字内写清触发词——注入模型提示词时描述超过 200 字符会被截断。

### 5.4 在界面中开关 / 禁用 Skills
- **界面开关**：按 `Ctrl+P` → 搜索「管理 Skills」（`skills`），按空格临时勾选启用或停用当前仓库的 Skill。
- **配置禁用**：在 `lany.json` 中配置：
```json
{
  "options": {
    "disabled_skills": ["不想启用的-skill-名"]
  }
}
```

---

## 6. 如何添加和管理 MCP 服务

支持 **3 种传输协议**：`stdio`（本地命令行进程）、`http`（Streamable HTTP）、`sse`（Server-Sent Events），且支持 **OAuth 2.1 自动授权**。

### 6.1 在 `~/.config/lany/lany.json`（全局）或 `./lany.json`（项目级）中配置

```json
{
  "mcp": {
    "filesystem": {
      "type": "stdio",
      "command": "npx",
      "args": ["-y", "@modelcontextprotocol/server-filesystem", "/path/to/dir"],
      "timeout": 15,
      "env": {
        "NODE_ENV": "production"
      }
    },
    "context7": {
      "type": "http",
      "url": "https://mcp.context7.com/mcp",
      "timeout": 15,
      "headers": {
        "CONTEXT7_API_KEY": "$CONTEXT7_API_KEY"
      }
    },
    "github": {
      "type": "http",
      "url": "https://api.githubcopilot.com/mcp/",
      "headers": {
        "Authorization": "Bearer $GH_PAT"
      },
      "disabled_tools": ["delete_repository"]
    },
    "linear": {
      "type": "http",
      "url": "https://mcp.linear.app/mcp",
      "oauth": true
    },
    "my-sse-server": {
      "type": "sse",
      "url": "https://example.com/mcp/sse",
      "headers": {
        "Authorization": "Bearer $MY_TOKEN"
      }
    }
  }
}
```

### 6.2 常用 MCP 字段说明
- `type`：`stdio`（默认）、`http`、`sse`
- `timeout`：启动/连接超时秒数（默认 10s，跑 `npx` 首次下载建议设 `30`）
- `disabled`: `true` — 保留配置但暂不启动
- `disabled_tools`: `["tool_a"]` — 隐藏该 MCP 的指定工具
- `enabled_tools`: `["tool_b"]` — 白名单模式，仅暴露指定工具
- `oauth`: `true` — 自动走 OAuth 2.1 浏览器登录流程（支持自动动态注册，或填写 `oauth_client_id` / `oauth_client_secret`）
- `sessionless`: `true` — 针对不返回 `Mcp-Session-Id` 的无状态 HTTP MCP 服务

### 6.3 也可以用脚本式 `lanyrc` 添加 MCP
在 `~/.config/lany/lanyrc`（或项目根目录 `.lanyrc`）里直接用类命令语法声明：
```bash
mcp add context7 --type http --url "https://mcp.context7.com/mcp" --timeout 15
mcp add fetch --command uvx --args mcp-server-fetch --timeout 20
```

### 6.4 在界面中实时管理 MCP
- 首页与右侧边栏会实时显示所有 MCP 的在线状态（绿点在线 / 红点报错）与工具数量；
- 按 `Ctrl+P` → 搜索「管理 MCP 服务」（`mcps`）即可针对当前仓库一键开关。

---

## 7. 自定义斜杠命令（Prompt 模板）

把常用提示词写成 Markdown 文件，放进以下任意目录即可自动成为斜杠命令：
- **全局命令**：`~/.config/lany/commands/*.md`（调用名 `user:<文件名>`）
- **项目命令**：`.lany/commands/*.md`（调用名 `project:<文件名>`）
- **Claude Code 兼容**：`~/.claude/commands/*.md` 与项目 `.claude/commands/*.md` 也会被读取（同名时 lany 目录优先）

在输入框行首直接输入 `/fix-bug 登录页报错` 发送，或输入 `/` 从补全弹窗的「技能」分组选择即可内联调用；也可以在 `Ctrl+P` → `Tab`「用户」里选择，按弹窗提示填参数。自定义命令与 Skills 同名时，优先于内置斜杠命令（例如自建 `/theme` 命令会覆盖内置主题面板）。

支持 Claude Code 风格 YAML frontmatter（可选）：

```markdown
---
description: 排查并修复一个 bug
argument-hint: "<issue> [scope]"
allowed-tools: Read, Edit, Bash
---
请排查并修复以下问题：$ARGUMENTS

要求：
1. 先复现问题并定位根因；
2. 给出最小侵入式改动；
3. 补充单元测试并运行验证。
```

- `$ARGUMENTS` 替换为全部参数；`$1`…`$9` 和 `$ISSUE` 这类大写变量按空格分词依次替换（同一变量出现多次用同一个值）；正文没有占位符时参数追加在末尾。
- frontmatter 的 `description` 与 `argument-hint` 会显示在 `/` 补全弹窗中。
- `$大写变量名` 也兼容原有交互式入参：按 `Ctrl+P` → `Tab` 切到「用户」→ 选择 `user:fix-bug`，会弹出参数输入框填完后自动发给模型。

---

## 8. 项目上下文（LANY.md / AGENTS.md）与 LSP

### 项目上下文文件
`lany-agent-cli` 会自动读取以下上下文指引文件，无需手动 `@` 引用：
- **全局**：`~/.config/lany/LANY.md`、`~/.config/AGENTS.md`
- **项目级**：`LANY.md`、`LANY.local.md`、`AGENTS.md`、`CLAUDE.md`、`GEMINI.md`、`.cursorrules`
- 在新项目里运行 `Ctrl+P` →「初始化项目上下文」（`init`），Lany 会自动分析仓库并生成 `AGENTS.md`。

### 接入 LSP（让 Agent 具备 IDE 级跳转与报错诊断）
在 `lany.json` 中配置语言服务器（如 Go / TypeScript / Python）：
```json
{
  "lsp": {
    "go": {
      "command": "gopls"
    },
    "typescript": {
      "command": "typescript-language-server",
      "args": ["--stdio"]
    }
  }
}
```
配置后，Lany 每次改完代码都会自动通过 LSP 检查编译错误与类型诊断，并自动修复。

---

## 9. 主题切换与在线调色

内置 **3 套 Lany 专属主题** + 7 套经典主题：
- `lany-aurora`（默认 · 极光蓝紫暗夜）
- `lany-ink`（水墨青瓷 · 东方暗色）
- `lany-daylight`（晴空纸白 · 浅色）

**操作方式**：
1. 按 `Ctrl+P` → 搜索「切换主题配色」（`themes`）；
2. 上下方向键**实时全屏预览**效果，`Enter` 应用；
3. 选中任意主题按 `Ctrl+E` 可直接进入**在线调色器**微调每一个色值并保存到 `~/.config/lany/themes/<名称>.json`；
4. 按 `Ctrl+P` → 搜索「透明背景」（`transparent`）可一键继承你的终端透明/毛玻璃背景（完美适配 Ghostty / WezTerm / Warp / iTerm2）。

---

## 10. 非交互模式、管道与常用子命令

```bash
# 单次任务（直接输出结果并退出，适合脚本与自动化）
lany-agent-cli run "解释当前目录的 Makefile 做了什么"

# 配合 Linux/macOS 管道处理文本或日志
git diff | lany-agent-cli run "用中文写一段简洁规范的 commit message"

# 恢复最近一次会话 / 指定会话
lany-agent-cli -C
lany-agent-cli -s <会话哈希>

# 查看当前生效的配置与数据目录
lany-agent-cli dirs

# 查看所有可用模型
lany-agent-cli models

# 查看 Token 消耗与费用统计
lany-agent-cli stats

# 查看历史会话 / 清理数据库
lany-agent-cli session list

# 查看运行日志（排查 MCP / 模型连接问题时非常有用）
lany-agent-cli logs --follow

# 纯净模式启动（不加载任何配置、Skills 与历史会话）
lany-agent-cli --clean
```

---

## 11. 配置文件层级与目录速查

配置按从低到高优先级自动合并（后者覆盖前者）：
1. 系统级：`/etc/lany/lany.json`
2. 全局配置：`~/.config/lany/lany.json` 与 `~/.config/lany/lanyrc`
3. 全局数据态：`~/.local/share/lany/lany.json`（UI 内切换主题/模型时自动写入）
4. 项目级：`./lany.json` → `./.lany.json` → `./lanyrc` → `./.lanyrc`

| 用途 | 默认路径 |
| :--- | :--- |
| 全局配置 | `~/.config/lany/lany.json` |
| 全局上下文 | `~/.config/lany/LANY.md` |
| 全局 Skills | `~/.config/lany/skills/`（同时自动扫描 `~/.agents/skills/`、`~/.claude/skills/`） |
| 全局自定义命令 | `~/.config/lany/commands/*.md` |
| 自定义主题文件 | `~/.config/lany/themes/*.json` |
| 会话数据库与缓存 | `~/.local/share/lany/`、项目内 `.lany/` |
| 后台通信 Socket | `/tmp/lany-<uid>.sock`（macOS 为 `$TMPDIR/lany-<uid>.sock`） |
