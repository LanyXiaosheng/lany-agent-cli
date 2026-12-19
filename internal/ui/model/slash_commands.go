package model

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/crush/internal/config"
	"github.com/charmbracelet/crush/internal/message"
	"github.com/charmbracelet/crush/internal/ui/common"
	"github.com/charmbracelet/crush/internal/ui/completions"
	"github.com/charmbracelet/crush/internal/ui/dialog"
	"github.com/charmbracelet/crush/internal/ui/styles"
	"github.com/charmbracelet/crush/internal/ui/util"
	"github.com/charmbracelet/crush/internal/usage"
	"github.com/dustin/go-humanize"
)

// slashCommand describes a built-in inline slash command available from the
// "/" completion popup and in the prompt editor.
type slashCommand struct {
	Name         string
	Aliases      []string
	Description  string
	ArgumentHint string
	Run          func(*UI, string) tea.Cmd
}

// slashCommands is the ordered list of built-in inline commands. User skills
// and file-based custom commands win name collisions: colliding built-ins
// are hidden from the popup and resolution checks custom sources first.
var slashCommands = []slashCommand{
	{
		Name:        "clear",
		Aliases:     []string{"new"},
		Description: "新建会话，清空当前对话",
		Run:         (*UI).runSlashClear,
	},
	{
		Name:         "compact",
		Aliases:      []string{"summarize", "compress"},
		Description:  "压缩会话上下文（加 preview 可先预览）",
		ArgumentHint: "[preview] [说明]",
		Run:          (*UI).runSlashCompact,
	},
	{
		Name:        "context",
		Description: "查看上下文窗口、自动压缩阈值与 Token 用量",
		Run:         (*UI).runSlashContext,
	},
	{
		Name:         "autocompact",
		Aliases:      []string{"autosummarize"},
		Description:  "查看或设置自动压缩阈值 / 开关",
		ArgumentHint: "[on|off|1-99%|default]",
		Run:          (*UI).runSlashAutocompact,
	},
	{
		Name:        "restore",
		Description: "恢复上一次压缩前的对话",
		Run:         (*UI).runSlashRestore,
	},
	{
		Name:        "usage",
		Description: "查看会话费用、Token 与提供商配额",
		Run:         (*UI).runSlashUsage,
	},
	{
		Name:        "model",
		Aliases:     []string{"models"},
		Description: "切换当前模型",
		Run:         (*UI).runSlashModel,
	},
	{
		Name:        "effort",
		Aliases:     []string{"reasoning", "thinking"},
		Description: "选择推理强度或切换深度思考",
		Run:         (*UI).runSlashEffort,
	},
	{
		Name:        "plan",
		Description: "切换到计划模式",
		Run:         (*UI).runSlashPlan,
	},
	{
		Name:        "mode",
		Aliases:     []string{"modes"},
		Description: "切换工作模式（标准 / 计划 / YOLO / 超管）",
		Run:         (*UI).runSlashMode,
	},
	{
		Name:        "sessions",
		Aliases:     []string{"session"},
		Description: "切换、重命名或删除历史会话",
		Run:         (*UI).runSlashSessions,
	},
	{
		Name:        "mcp",
		Aliases:     []string{"mcps"},
		Description: "管理 MCP 服务开关",
		Run:         (*UI).runSlashMCP,
	},
	{
		Name:        "skills",
		Description: "管理 Skills 开关",
		Run:         (*UI).runSlashSkills,
	},
	{
		Name:        "theme",
		Aliases:     []string{"themes"},
		Description: "切换主题配色",
		Run:         (*UI).runSlashTheme,
	},
	{
		Name:         "retry",
		Aliases:      []string{"again"},
		Description:  "重试上一条用户消息（加 edit 可先编辑）",
		ArgumentHint: "[edit]",
		Run:          (*UI).runSlashRetry,
	},
	{
		Name:         "history",
		Aliases:      []string{"hist"},
		Description:  "模糊搜索历史提示并载入输入框",
		ArgumentHint: "[关键词]",
		Run:          (*UI).runSlashHistory,
	},
	{
		Name:         "export",
		Description:  "导出当前会话为 Markdown 或 JSON 文件",
		ArgumentHint: "[md|json] [路径]",
		Run:          (*UI).runSlashExport,
	},
	{
		Name:         "find",
		Description:  "在当前会话中搜索并跳转到匹配消息",
		ArgumentHint: "<关键词>",
		Run:          (*UI).runSlashFind,
	},
	{
		Name:         "diff",
		Description:  "查看当前会话修改过的文件与增删统计",
		ArgumentHint: "[路径]",
		Run:          (*UI).runSlashDiff,
	},
	{
		Name:         "undo",
		Description:  "把会话修改过的文件恢复为会话前内容（加 --prev 回退到上一版本）",
		ArgumentHint: "<路径|all> [--prev]",
		Run:          (*UI).runSlashUndo,
	},
	{
		Name:        "permissions",
		Aliases:     []string{"perms", "allowlist"},
		Description: "查看并管理始终允许的工具与命令白名单",
		Run:         (*UI).runSlashPermissions,
	},
	{
		Name:         "fork",
		Aliases:      []string{"branch"},
		Description:  "从当前会话复制出一个新会话，原会话保持不变",
		ArgumentHint: "[新会话标题]",
		Run:          (*UI).runSlashFork,
	},
}

// matches reports whether name is this command's name or one of its aliases.
func (c slashCommand) matches(name string) bool {
	return c.Name == name || slices.Contains(c.Aliases, name)
}

// collides reports whether the command or any alias is already taken by a
// skill or custom command.
func (c slashCommand) collides(taken map[string]struct{}) bool {
	if _, ok := taken[c.Name]; ok {
		return true
	}
	for _, alias := range c.Aliases {
		if _, ok := taken[alias]; ok {
			return true
		}
	}
	return false
}

// findSlashCommand resolves a built-in command by name or alias.
func findSlashCommand(name string) (slashCommand, bool) {
	for _, cmd := range slashCommands {
		if cmd.matches(name) {
			return cmd, true
		}
	}
	return slashCommand{}, false
}

// slashCompletionValues returns the built-in commands that are not shadowed
// by a skill or custom command, alongside the user-invocable skills and
// custom commands.
func (m *UI) slashCompletionValues() ([]completions.SlashCommandCompletionValue, []completions.SkillCompletionValue) {
	skills := m.skillCompletionValues()
	taken := make(map[string]struct{}, len(skills))
	for _, skill := range skills {
		if skill.Name != "" {
			taken[skill.Name] = struct{}{}
		}
	}
	commands := make([]completions.SlashCommandCompletionValue, 0, len(slashCommands))
	for _, cmd := range slashCommands {
		if cmd.collides(taken) {
			continue
		}
		commands = append(commands, completions.SlashCommandCompletionValue{
			Name:         cmd.Name,
			Aliases:      append([]string(nil), cmd.Aliases...),
			Description:  cmd.Description,
			ArgumentHint: cmd.ArgumentHint,
		})
	}
	return commands, skills
}

// setSlashCompletions refreshes the "/" popup with the built-in commands
// and user-invocable skills currently available.
func (m *UI) setSlashCompletions() {
	commands, skills := m.slashCompletionValues()
	m.completions.SetSlashCompletionsWithRecent(m.slashRecent, commands, skills)
}

// slashCardStyles maps the active theme's slash card styles into the
// completions component's style set.
func slashCardStyles(t *styles.Styles) completions.SlashStyles {
	if t == nil {
		return completions.SlashStyles{}
	}
	c := t.Completions
	return completions.SlashStyles{
		Card:        c.Card,
		CardHeader:  c.CardHeader,
		CardFooter:  c.CardFooter,
		Border:      c.Border,
		Title:       c.Title,
		TitleInfo:   c.TitleInfo,
		Section:     c.Section,
		Divider:     c.Divider,
		Name:        c.Name,
		Hint:        c.Hint,
		Description: c.Description,
		Accent:      c.Accent,
		Skill:       c.Skill,
		Action:      c.Action,
		SelectedRow: c.SelectedRow,
		FooterKey:   c.FooterKey,
		FooterDesc:  c.FooterDesc,
	}
}

// insertSlashCommandCompletion inserts "/name " for the selected built-in
// command, replacing the "/query" that opened the popup.
func (m *UI) insertSlashCommandCompletion(cmd completions.SlashCommandCompletionValue) tea.Cmd {
	return m.insertSlashCompletion(cmd.Name)
}

// runSlashClear starts a new session, matching the Ctrl+N behavior.
func (m *UI) runSlashClear(string) tea.Cmd {
	if m.isAgentBusy() {
		return util.ReportWarn("正在执行当前任务，请稍后再新建会话")
	}
	if cmd := m.newSession(); cmd != nil {
		return cmd
	}
	return nil
}

// runSlashCompact compacts the active session with optional instructions.
// Leading "preview" (or --preview) stages the checkpoint first instead of
// applying it, matching the palette's preview action.
func (m *UI) runSlashCompact(args string) tea.Cmd {
	if !m.hasSession() {
		return util.ReportInfo("当前没有可压缩的会话")
	}
	if m.isAgentBusy() {
		return util.ReportWarn("正在执行当前任务，请稍后再压缩会话")
	}
	sessionID := m.session.ID
	instructions := strings.TrimSpace(args)
	preview := false
	if rest, ok := strings.CutPrefix(instructions, "preview"); ok && (rest == "" || strings.HasPrefix(rest, " ")) {
		preview = true
		instructions = strings.TrimSpace(rest)
	} else if rest, ok := strings.CutPrefix(instructions, "--preview"); ok {
		preview = true
		instructions = strings.TrimSpace(rest)
	}
	return func() tea.Msg {
		if preview {
			result, err := m.com.Workspace.AgentSummarizePreview(context.Background(), sessionID, instructions)
			if err != nil {
				return util.ReportError(err)()
			}
			return previewCheckpointMsg{preview: result}
		}
		if err := m.com.Workspace.AgentSummarize(context.Background(), sessionID, instructions); err != nil {
			return util.ReportError(err)()
		}
		return nil
	}
}

// runSlashContext opens the live context usage dialog.
func (m *UI) runSlashContext(string) tea.Cmd {
	rows := m.contextInfoRows()
	if existing, ok := m.dialog.Dialog(dialog.ContextInfoID).(*dialog.Info); ok {
		existing.SetRows(rows)
		m.dialog.BringToFront(dialog.ContextInfoID)
	} else {
		m.dialog.OpenDialog(dialog.NewInfoWithID(m.com, dialog.ContextInfoID, "上下文用量", rows))
	}
	return nil
}

// refreshContextInfoDialog keeps the /context dialog current while session
// counters change or the auto-compaction policy is edited.
func (m *UI) refreshContextInfoDialog() {
	if info, ok := m.dialog.Dialog(dialog.ContextInfoID).(*dialog.Info); ok {
		info.SetRows(m.contextInfoRows())
	}
}

// runSlashAutocompact reads or changes the automatic compaction policy. It
// writes the same options keys as the config file so the change survives
// restarts and reaches the agent's live config immediately.
func (m *UI) runSlashAutocompact(args string) tea.Cmd {
	arg := strings.ToLower(strings.TrimSpace(args))
	if arg == "" {
		return util.ReportInfo("自动压缩：" + m.autoCompactSummary())
	}
	ws := m.com.Workspace
	if ws == nil {
		return util.ReportError(errors.New("workspace not initialized"))
	}
	switch arg {
	case "on", "true", "enable", "开":
		if err := ws.SetConfigField(config.ScopeGlobal, "options.disable_auto_summarize", false); err != nil {
			return util.ReportError(err)
		}
		m.refreshContextInfoDialog()
		return util.ReportInfo("自动压缩已开启：" + m.autoCompactSummary())
	case "off", "false", "disable", "关":
		if err := ws.SetConfigField(config.ScopeGlobal, "options.disable_auto_summarize", true); err != nil {
			return util.ReportError(err)
		}
		m.refreshContextInfoDialog()
		return util.ReportInfo("自动压缩已关闭")
	case "default", "auto", "reset", "默认":
		if err := ws.RemoveConfigField(config.ScopeGlobal, "options.auto_summarize_threshold"); err != nil {
			return util.ReportError(err)
		}
		m.refreshContextInfoDialog()
		return util.ReportInfo("自动压缩已恢复默认阈值：" + m.autoCompactSummary())
	}
	value := strings.TrimSuffix(arg, "%")
	percent, err := strconv.Atoi(value)
	if err != nil || percent < 1 || percent > 99 {
		return util.ReportWarn("用法：/autocompact on | off | 1-99% | default")
	}
	if err := ws.SetConfigFields(config.ScopeGlobal, map[string]any{
		"options.auto_summarize_threshold": percent,
		"options.disable_auto_summarize":   false,
	}); err != nil {
		return util.ReportError(err)
	}
	m.refreshContextInfoDialog()
	return util.ReportInfo(fmt.Sprintf("自动压缩阈值已设为 %d%%（%s）", percent, m.autoCompactSummary()))
}

// runSlashRestore undoes the most recent compaction of the active session.
func (m *UI) runSlashRestore(string) tea.Cmd {
	if !m.hasSession() {
		return util.ReportInfo("当前没有可恢复的会话")
	}
	if m.isAgentBusy() {
		return util.ReportWarn("正在执行当前任务，请稍后再恢复压缩")
	}
	sessionID := m.session.ID
	return tea.Sequence(
		func() tea.Msg {
			if err := m.com.Workspace.AgentRestoreSummarize(context.Background(), sessionID); err != nil {
				return util.ReportError(err)()
			}
			return util.NewInfoMsg("已恢复上一次压缩前的对话")
		},
		m.loadSession(sessionID),
	)
}

// contextInfoRows builds the rows shown by /context.
func (m *UI) contextInfoRows() []dialog.InfoRow {
	rows := make([]dialog.InfoRow, 0, 8)
	if model, ok := m.currentModel(); ok {
		name := cmp.Or(model.CatwalkCfg.Name, model.ModelCfg.Model, "未知模型")
		provider := model.ModelCfg.Provider
		if cfg := m.com.Config(); cfg != nil {
			if pc, found := cfg.Providers.Get(provider); found && pc.Name != "" {
				provider = pc.Name
			}
		}
		if provider != "" {
			name += "（" + provider + "）"
		}
		rows = append(rows, dialog.InfoRow{Label: "当前模型", Value: name})
	} else {
		rows = append(rows, dialog.InfoRow{Label: "当前模型", Value: "未配置"})
	}
	if !m.hasSession() {
		rows = append(rows, dialog.InfoRow{Label: "会话", Value: "暂无活动会话"})
		return rows
	}

	used := m.session.CompletionTokens + m.session.PromptTokens
	usageSuffix := ""
	if m.session.EstimatedUsage {
		usageSuffix = "（估算）"
	}
	rows = append(rows, dialog.InfoRow{Label: "已用 Token", Value: humanize.Comma(used) + usageSuffix})

	window := m.currentContextWindow()
	if window > 0 {
		percent := float64(used) / float64(window) * 100
		percentText := fmt.Sprintf("%.1f%%", percent)
		if m.session.EstimatedUsage {
			percentText = "约 " + percentText
		}
		rows = append(rows,
			dialog.InfoRow{Label: "上下文窗口", Value: fmt.Sprintf("%s（%s）", humanize.Comma(window), percentText)},
			dialog.InfoRow{Label: "剩余上下文", Value: humanize.Comma(max(int64(0), window-used))},
		)
	} else {
		rows = append(rows, dialog.InfoRow{Label: "上下文窗口", Value: "未知（不会自动压缩）"})
	}
	rows = append(rows, dialog.InfoRow{Label: "自动压缩", Value: m.autoCompactSummary()})
	if window > 0 {
		disabled, _ := autoSummarizeOptions(m.com.Config())
		if disabled {
			rows = append(rows, dialog.InfoRow{Label: "压缩触发阈值", Value: "已关闭"})
		} else if trigger := m.contextTriggerTokens(); trigger > 0 {
			triggerPercent := float64(trigger) / float64(window) * 100
			value := fmt.Sprintf("%s（%.0f%%）", humanize.Comma(trigger), triggerPercent)
			if used >= trigger {
				value += " · 已到达，下轮自动压缩"
			} else {
				value += " · 还差 " + humanize.Comma(trigger-used)
			}
			rows = append(rows, dialog.InfoRow{Label: "压缩触发阈值", Value: value})
		}
	}
	rows = append(rows, dialog.InfoRow{Label: "会话费用", Value: fmt.Sprintf("$%.4f", m.session.Cost)})

	if model, ok := m.currentModel(); ok && model.CatwalkCfg.CanReason() {
		if len(model.CatwalkCfg.ReasoningEffortLevels()) == 0 {
			thinking := "关闭"
			if model.ModelCfg.Think {
				thinking = "开启"
			}
			rows = append(rows, dialog.InfoRow{Label: "深度思考", Value: thinking})
		} else {
			effort := cmp.Or(model.ModelCfg.ReasoningEffort, model.CatwalkCfg.Reasoning.DefaultEffortLevel)
			rows = append(rows, dialog.InfoRow{Label: "推理强度", Value: common.FormatReasoningEffort(effort)})
		}
	}
	return rows
}

// runSlashUsage opens a read-only info dialog with session token/cost data
// and the provider's cached quota meters, then refreshes the quota in the
// background. The dialog updates in place when the fetch lands.
func (m *UI) runSlashUsage(string) tea.Cmd {
	rows := m.usageInfoRows()
	if existing, ok := m.dialog.Dialog(dialog.UsageInfoID).(*dialog.Info); ok {
		existing.SetRows(rows)
		m.dialog.BringToFront(dialog.UsageInfoID)
	} else {
		m.dialog.OpenDialog(dialog.NewInfoWithID(m.com, dialog.UsageInfoID, "用量与配额", rows))
	}
	if cmd := m.fetchUsage(); cmd != nil {
		m.usageLoading = true
		m.refreshUsageInfoDialog()
		return cmd
	}
	return nil
}

// refreshUsageInfoDialog rebuilds the /usage dialog rows when it is open so
// quota fetches land without reopening the dialog.
func (m *UI) refreshUsageInfoDialog() {
	if info, ok := m.dialog.Dialog(dialog.UsageInfoID).(*dialog.Info); ok {
		info.SetRows(m.usageInfoRows())
	}
}

// usageInfoRows builds the rows shown by /usage.
func (m *UI) usageInfoRows() []dialog.InfoRow {
	rows := make([]dialog.InfoRow, 0, 10)
	if model, ok := m.currentModel(); ok {
		name := cmp.Or(model.CatwalkCfg.Name, model.ModelCfg.Model, "未知模型")
		rows = append(rows, dialog.InfoRow{Label: "当前模型", Value: name})
	}
	if m.hasSession() {
		rows = append(rows,
			dialog.InfoRow{Label: "输入 Token", Value: humanize.Comma(m.session.PromptTokens)},
			dialog.InfoRow{Label: "输出 Token", Value: humanize.Comma(m.session.CompletionTokens)},
			dialog.InfoRow{Label: "会话费用", Value: fmt.Sprintf("$%.4f", m.session.Cost)},
		)
	}
	meters := m.usageForCurrentModel()
	switch {
	case len(meters) > 0:
		rows = append(rows, dialog.InfoRow{Label: "配额"})
		for _, meter := range meters {
			rows = append(rows, usageMeterRow(meter))
		}
		if m.usageErr != "" {
			rows = append(rows, dialog.InfoRow{Label: "配额状态", Value: "刷新失败，显示上次缓存"})
		}
	default:
		if _, ok := m.usageProviderConfig(); ok {
			switch {
			case m.usageLoading:
				rows = append(rows, dialog.InfoRow{Label: "配额", Value: "正在刷新配额…"})
			case m.usageErr != "":
				rows = append(rows, dialog.InfoRow{Label: "配额", Value: "刷新失败：" + m.usageErr})
			default:
				rows = append(rows, dialog.InfoRow{Label: "配额", Value: "暂无缓存数据"})
			}
		} else {
			rows = append(rows, dialog.InfoRow{Label: "配额", Value: "当前提供商未声明用量查询接口"})
		}
	}
	return rows
}

// usageMeterRow formats one provider quota meter for the /usage dialog.
func usageMeterRow(meter usage.Meter) dialog.InfoRow {
	label := cmp.Or(meter.Name(), "配额")
	var value string
	if meter.IsFraction() {
		value = fmt.Sprintf("已用 %d%%", meter.PercentUsed())
	} else {
		value = fmt.Sprintf("剩余 %g", meter.Left)
	}
	if meter.Blocked {
		value += " · 已限流"
	}
	if meter.HasReset {
		value += " · " + usageResetText(meter.ResetAt)
	}
	return dialog.InfoRow{Label: label, Value: value}
}

// usageResetText renders a quota reset time as a short Chinese countdown.
func usageResetText(resetAt time.Time) string {
	d := time.Until(resetAt)
	if d <= 0 {
		return "即将重置"
	}
	days := int(d / (24 * time.Hour))
	d -= time.Duration(days) * 24 * time.Hour
	hours := int(d / time.Hour)
	d -= time.Duration(hours) * time.Hour
	mins := int(d / time.Minute)
	switch {
	case days > 0:
		return fmt.Sprintf("%d天%d小时后重置", days, hours)
	case hours > 0:
		return fmt.Sprintf("%d小时%d分钟后重置", hours, mins)
	default:
		return fmt.Sprintf("%d分钟后重置", max(1, mins))
	}
}

// retryPromptMsg carries the last user prompt fetched for /retry.
type retryPromptMsg struct {
	sessionID   string
	prompt      string
	attachments []message.Attachment
	edit        bool
	found       bool
	err         error
}

// runSlashRetry re-sends the last user prompt in the active session, or with
// "edit" loads it into the editor first so it can be changed before sending.
func (m *UI) runSlashRetry(args string) tea.Cmd {
	if !m.hasSession() {
		return util.ReportInfo("当前没有可重试的会话")
	}
	edit := strings.EqualFold(strings.TrimSpace(args), "edit")
	if !edit && m.isAgentBusy() {
		return util.ReportWarn("正在执行当前任务，请稍后再重试")
	}
	sessionID := m.session.ID
	ws := m.com.Workspace
	return func() tea.Msg {
		msgs, err := ws.ListUserMessages(context.Background(), sessionID)
		if err != nil {
			return retryPromptMsg{sessionID: sessionID, edit: edit, err: err}
		}
		for i := range msgs {
			msg := &msgs[i]
			if !msg.IsPrompt() || msg.Content().Hidden {
				continue
			}
			text := msg.Content().Text
			attachments := attachmentsFromMessage(msg)
			if strings.TrimSpace(text) == "" && len(attachments) == 0 {
				continue
			}
			return retryPromptMsg{
				sessionID:   sessionID,
				prompt:      text,
				attachments: attachments,
				edit:        edit,
				found:       true,
			}
		}
		return retryPromptMsg{sessionID: sessionID, edit: edit}
	}
}

// attachmentsFromMessage reconstructs user attachments stored as binary
// content parts on a persisted prompt.
func attachmentsFromMessage(msg *message.Message) []message.Attachment {
	var attachments []message.Attachment
	for _, bc := range msg.BinaryContent() {
		if len(bc.Data) == 0 {
			continue
		}
		name := bc.Path
		if name != "" {
			name = filepath.Base(name)
		}
		attachments = append(attachments, message.Attachment{
			FilePath: bc.Path,
			FileName: name,
			MimeType: bc.MIMEType,
			Content:  bc.Data,
		})
	}
	return attachments
}

// runSlashHistory opens the fuzzy prompt history picker.
func (m *UI) runSlashHistory(args string) tea.Cmd {
	if len(m.promptHistory.messages) == 0 {
		return util.ReportInfo("暂无历史提示")
	}
	m.dialog.OpenDialog(dialog.NewHistory(m.com, m.promptHistory.messages, args))
	return nil
}

// runSlashModel opens the model picker.
func (m *UI) runSlashModel(string) tea.Cmd {
	return m.openDialog(dialog.ModelsID)
}

// runSlashEffort opens the reasoning effort picker, or toggles thinking
// mode for models with toggle-only reasoning. With an argument, it sets the
// level (or on/off for thinking models) directly.
func (m *UI) runSlashEffort(args string) tea.Cmd {
	agentModel, ok := m.currentModel()
	if !ok {
		return util.ReportError(errors.New("未找到当前模型配置"))
	}
	if !agentModel.CatwalkCfg.CanReason() {
		return util.ReportInfo("当前模型不支持推理强度或深度思考设置")
	}
	want := strings.TrimSpace(args)
	levels := agentModel.CatwalkCfg.ReasoningEffortLevels()
	if len(levels) > 0 {
		if want != "" {
			for _, level := range levels {
				if strings.EqualFold(level, want) || strings.EqualFold(common.FormatReasoningEffort(level), want) {
					effort := level
					return m.updateCoderModel(func(model *config.SelectedModel) string {
						model.ReasoningEffort = effort
						return "推理强度已设为 " + common.FormatReasoningEffort(effort)
					})
				}
			}
			return util.ReportWarn(fmt.Sprintf("不支持的推理强度 %q；可选值：%s", want, strings.Join(levels, " / ")))
		}
		return m.openDialog(dialog.ReasoningID)
	}
	if want != "" {
		switch strings.ToLower(want) {
		case "on", "true", "1", "enable", "开":
			return m.updateCoderModel(func(model *config.SelectedModel) string {
				model.Think = true
				return "深度思考已开启"
			})
		case "off", "false", "0", "disable", "关":
			return m.updateCoderModel(func(model *config.SelectedModel) string {
				model.Think = false
				return "深度思考已关闭"
			})
		default:
			return util.ReportWarn("该模型只支持深度思考开关，请使用 /effort on 或 /effort off")
		}
	}
	return m.updateCoderModel(func(model *config.SelectedModel) string {
		model.Think = !model.Think
		if model.Think {
			return "深度思考已开启"
		}
		return "深度思考已关闭"
	})
}

// runSlashPlan switches to plan mode.
func (m *UI) runSlashPlan(string) tea.Cmd {
	if cmd := m.selectMode(dialog.ModePlan); cmd != nil {
		return cmd
	}
	return util.ReportInfo("当前已是计划模式")
}

// runSlashMode opens the mode menu.
func (m *UI) runSlashMode(string) tea.Cmd {
	return m.openDialog(dialog.ModeMenuID)
}

// runSlashSessions opens the sessions dialog.
func (m *UI) runSlashSessions(string) tea.Cmd {
	return m.openDialog(dialog.SessionsID)
}

// runSlashMCP opens the MCP toggles dialog when any servers are configured.
func (m *UI) runSlashMCP(string) tea.Cmd {
	cfg := m.com.Config()
	if cfg == nil || len(cfg.MCP) == 0 {
		return util.ReportInfo("当前没有配置 MCP 服务")
	}
	return m.openDialog(dialog.MCPTogglesID)
}

// runSlashSkills opens the skills toggles dialog.
func (m *UI) runSlashSkills(string) tea.Cmd {
	return m.openDialog(dialog.SkillsTogglesID)
}

// runSlashTheme opens the theme picker.
func (m *UI) runSlashTheme(string) tea.Cmd {
	return m.openDialog(dialog.ThemeID)
}
