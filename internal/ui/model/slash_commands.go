package model

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/crush/internal/config"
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
		Description:  "压缩会话上下文",
		ArgumentHint: "[说明]",
		Run:          (*UI).runSlashCompact,
	},
	{
		Name:        "context",
		Description: "查看上下文窗口与 Token 用量",
		Run:         (*UI).runSlashContext,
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
	m.completions.SetSlashCompletions(commands, skills)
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
		Border:      c.Border,
		Title:       c.Title,
		TitleInfo:   c.TitleInfo,
		Section:     c.Section,
		Divider:     c.Divider,
		Name:        c.Name,
		Hint:        c.Hint,
		Description: c.Description,
		Accent:      c.Accent,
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
		return util.ReportWarn("Agent is busy, please wait before starting a new session...")
	}
	if cmd := m.newSession(); cmd != nil {
		return cmd
	}
	return nil
}

// runSlashCompact compacts the active session with optional instructions.
func (m *UI) runSlashCompact(args string) tea.Cmd {
	if !m.hasSession() {
		return util.ReportInfo("当前没有可压缩的会话")
	}
	if m.isAgentBusy() {
		return util.ReportWarn("Agent is busy, please wait before summarizing session...")
	}
	sessionID := m.session.ID
	instructions := strings.TrimSpace(args)
	return func() tea.Msg {
		if err := m.com.Workspace.AgentSummarize(context.Background(), sessionID, instructions); err != nil {
			return util.ReportError(err)()
		}
		return nil
	}
}

// runSlashContext opens a read-only info dialog with context usage details.
func (m *UI) runSlashContext(string) tea.Cmd {
	m.dialog.OpenDialog(dialog.NewInfo(m.com, "上下文用量", m.contextInfoRows()))
	return nil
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
		rows = append(rows, dialog.InfoRow{Label: "上下文窗口", Value: "未知"})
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
// and the provider's cached quota meters. An empty cache triggers a fetch.
func (m *UI) runSlashUsage(string) tea.Cmd {
	m.dialog.OpenDialog(dialog.NewInfo(m.com, "用量与配额", m.usageInfoRows()))
	if len(m.usageForCurrentModel()) == 0 {
		if _, ok := m.usageProviderConfig(); ok {
			return m.fetchUsage()
		}
	}
	return nil
}

// usageInfoRows builds the rows shown by /usage.
func (m *UI) usageInfoRows() []dialog.InfoRow {
	rows := make([]dialog.InfoRow, 0, 8)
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
	default:
		if _, ok := m.usageProviderConfig(); ok {
			rows = append(rows, dialog.InfoRow{Label: "配额", Value: "暂无缓存数据，已触刷新；稍后可再次输入 /usage"})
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
		return util.ReportError(errors.New("model configuration not found"))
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
