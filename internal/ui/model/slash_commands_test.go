package model

import (
	"context"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/catwalk/v3/pkg/catwalk"
	"github.com/charmbracelet/crush/internal/commands"
	"github.com/charmbracelet/crush/internal/config"
	"github.com/charmbracelet/crush/internal/permission"
	"github.com/charmbracelet/crush/internal/session"
	"github.com/charmbracelet/crush/internal/skills"
	"github.com/charmbracelet/crush/internal/ui/completions"
	"github.com/charmbracelet/crush/internal/ui/dialog"
	"github.com/charmbracelet/crush/internal/ui/util"
	"github.com/charmbracelet/crush/internal/usage"
	"github.com/charmbracelet/crush/internal/workspace"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/require"
)

type summarizeCall struct {
	sessionID    string
	instructions string
}

// slashWorkspace extends the shared test workspace with the few workspace
// calls exercised by slash command handlers.
type slashWorkspace struct {
	*testWorkspace
	summarizeCalls []summarizeCall
	summarizeErr   error
	readSkillCalls []string
	readSkillBody  string
	sessions       []session.Session
	disabledSkills []string
	enabledSkills  []string
}

func (w *slashWorkspace) AgentSummarize(_ context.Context, sessionID, instructions string) error {
	w.summarizeCalls = append(w.summarizeCalls, summarizeCall{sessionID: sessionID, instructions: instructions})
	return w.summarizeErr
}

func (w *slashWorkspace) ReadSkill(_ context.Context, skillID string) ([]byte, skills.SkillReadResult, error) {
	w.readSkillCalls = append(w.readSkillCalls, skillID)
	return []byte(w.readSkillBody), skills.SkillReadResult{}, nil
}

func (w *slashWorkspace) ListSessions(context.Context) ([]session.Session, error) {
	return w.sessions, nil
}

func (w *slashWorkspace) SkillsDisabled(context.Context) ([]string, error) {
	return w.disabledSkills, nil
}

func (w *slashWorkspace) SkillsEnabled(context.Context) ([]string, error) {
	return w.enabledSkills, nil
}

// newSlashTestUI builds a chat-mode test UI over a slashWorkspace.
func newSlashTestUI(t *testing.T, sessionID string) (*UI, *slashWorkspace) {
	t.Helper()
	u, base := newPlanUI(t, sessionID)
	if base.cfg.Options == nil {
		base.cfg.Options = &config.Options{TUI: &config.TUIOptions{}}
	}
	ws := &slashWorkspace{testWorkspace: base}
	u.com.Workspace = ws
	u.mode = uiInputModeCode
	u.agentBusyCache.set(false)
	u.permModeCache.set(permission.PermissionModeNormal)
	return u, ws
}

func infoRow(rows []dialog.InfoRow, label string) (dialog.InfoRow, bool) {
	for _, row := range rows {
		if row.Label == label {
			return row, true
		}
	}
	return dialog.InfoRow{}, false
}

func infoMsg(t *testing.T, cmd tea.Cmd) util.InfoMsg {
	t.Helper()
	require.NotNil(t, cmd)
	msg, ok := cmd().(util.InfoMsg)
	require.True(t, ok, "expected util.InfoMsg, got %T", msg)
	return msg
}

// configureSlashModel makes sel the configured coder model, backed by
// model's catalog metadata, so dialogs and updateCoderModel read it from
// config like they do at runtime.
func configureSlashModel(ws *slashWorkspace, sel config.SelectedModel, model catwalk.Model) {
	ws.cfg.Agents = map[string]config.Agent{
		config.AgentCoder: {Model: config.SelectedModelTypeLarge},
	}
	ws.cfg.Models = map[config.SelectedModelType]config.SelectedModel{
		config.SelectedModelTypeLarge: sel,
	}
	ws.cfg.Providers.Set(sel.Provider, config.ProviderConfig{
		ID:     sel.Provider,
		Name:   "Anthropic",
		Models: []catwalk.Model{model},
	})
}

func TestSlashCommandRegistryNamesAndAliases(t *testing.T) {
	t.Parallel()

	seen := make(map[string]string)
	for _, cmd := range slashCommands {
		require.NotEmpty(t, cmd.Name)
		require.NotEmpty(t, cmd.Description)
		require.NotNil(t, cmd.Run)
		for _, name := range append([]string{cmd.Name}, cmd.Aliases...) {
			if prev, dup := seen[name]; dup {
				t.Fatalf("slash command name %q defined by both %q and %q", name, prev, cmd.Name)
			}
			seen[name] = cmd.Name
			resolved, ok := findSlashCommand(name)
			require.Truef(t, ok, "name %q must resolve", name)
			require.Equalf(t, cmd.Name, resolved.Name, "name %q", name)
		}
	}
	_, ok := findSlashCommand("definitely-not-a-command")
	require.False(t, ok)
}

func TestSlashCompletionValuesRespectUserPrecedence(t *testing.T) {
	t.Parallel()

	u, _ := newSlashTestUI(t, "")

	builtins, skillValues := u.slashCompletionValues()
	require.Len(t, builtins, len(slashCommands), "no skills means every builtin is listed")
	require.Empty(t, skillValues)
	require.Equal(t, "clear", builtins[0].Name)
	require.Equal(t, "compact", builtins[1].Name)
	require.Equal(t, "[说明]", builtins[1].ArgumentHint)

	u.skillEntries = []skills.CatalogEntry{
		{ID: "/skills/foo/SKILL.md", Name: "foo", Description: "Foo skill", UserInvocable: true},
		{ID: "/skills/hidden/SKILL.md", Name: "hidden", UserInvocable: false},
		{ID: "/skills/plan/SKILL.md", Name: "plan", Description: "Plan skill", UserInvocable: true},
	}
	u.customCommands = []commands.CustomCommand{
		{ID: "user:models", Name: "user:models", Description: "Custom model picker"},
		{ID: "user:new", Name: "user:new", Description: "Custom new command"},
	}

	builtins, skillValues = u.slashCompletionValues()
	require.Equal(t, []string{"foo", "plan", "models", "new"}, []string{
		skillValues[0].Name, skillValues[1].Name, skillValues[2].Name, skillValues[3].Name,
	})
	names := make([]string, len(builtins))
	for i, cmd := range builtins {
		names[i] = cmd.Name
	}
	require.NotContains(t, names, "plan", "skill name hides the builtin")
	require.NotContains(t, names, "model", "custom command alias hides the builtin")
	require.NotContains(t, names, "clear", "custom command alias hides the builtin")
	require.Contains(t, names, "context")
	require.Contains(t, names, "compact")
}

func TestSendPromptRoutesBuiltinPlanToModeSwitch(t *testing.T) {
	t.Parallel()

	u, ws := newSlashTestUI(t, "sess-1")
	cmd := u.sendPrompt("/plan")
	require.NotNil(t, cmd)
	require.Empty(t, ws.runPrompts, "builtin commands must not be sent to the model")

	applyModeSwitchMsg(u, cmd)
	require.Equal(t, uiInputModePlan, u.mode)
	require.Equal(t, config.AgentPlan, ws.setMainCalledWith)
	require.Empty(t, ws.runPrompts)
}

func TestSendPromptContextOpensInfoDialog(t *testing.T) {
	t.Parallel()

	u, ws := newSlashTestUI(t, "sess-1")
	u.agentReady = true
	u.agentModel = workspace.AgentModel{
		ModelCfg: config.SelectedModel{Provider: "anthropic", Model: "claude"},
		CatwalkCfg: catwalk.Model{
			ID:            "claude",
			Name:          "Claude",
			ContextWindow: 200000,
			Reasoning: catwalk.Reasoning{
				Thinking:           catwalk.ThinkingToggleable,
				EffortLevels:       catwalk.NewEffortLevels("low", "high"),
				DefaultEffortLevel: "high",
			},
		},
	}
	u.session.PromptTokens = 50000
	u.session.CompletionTokens = 10000
	u.session.Cost = 0.42

	cmd := u.sendPrompt("/context")
	require.Nil(t, cmd)
	require.True(t, u.dialog.ContainsDialog(dialog.InfoID))
	_, ok := u.dialog.Dialog(dialog.InfoID).(*dialog.Info)
	require.True(t, ok)

	rows := u.contextInfoRows()
	modelRow, ok := infoRow(rows, "当前模型")
	require.True(t, ok)
	require.Equal(t, "Claude（anthropic）", modelRow.Value)
	usedRow, _ := infoRow(rows, "已用 Token")
	require.Equal(t, "60,000", usedRow.Value)
	windowRow, _ := infoRow(rows, "上下文窗口")
	require.Equal(t, "200,000（30.0%）", windowRow.Value)
	remainRow, _ := infoRow(rows, "剩余上下文")
	require.Equal(t, "140,000", remainRow.Value)
	costRow, _ := infoRow(rows, "会话费用")
	require.Equal(t, "$0.4200", costRow.Value)
	effortRow, _ := infoRow(rows, "推理强度")
	require.Equal(t, "High", effortRow.Value)
	require.Empty(t, ws.runPrompts)
}

func TestSendPromptUsageShowsSessionAndQuotaState(t *testing.T) {
	t.Parallel()

	u, _ := newSlashTestUI(t, "sess-1")
	u.session.PromptTokens = 1200
	u.session.CompletionTokens = 300
	u.session.Cost = 0.0123

	cmd := u.sendPrompt("/usage")
	require.Nil(t, cmd)
	require.True(t, u.dialog.ContainsDialog(dialog.InfoID))
	rows := u.usageInfoRows()
	inRow, _ := infoRow(rows, "输入 Token")
	require.Equal(t, "1,200", inRow.Value)
	outRow, _ := infoRow(rows, "输出 Token")
	require.Equal(t, "300", outRow.Value)
	costRow, _ := infoRow(rows, "会话费用")
	require.Equal(t, "$0.0123", costRow.Value)
	quotaRow, _ := infoRow(rows, "配额")
	require.Equal(t, "当前提供商未声明用量查询接口", quotaRow.Value)

	fraction := usageMeterRow(usage.Meter{
		Group:    "Claude",
		Label:    "5h",
		Left:     0.25,
		Blocked:  true,
		HasReset: true,
		ResetAt:  time.Now().Add(2*time.Hour + 30*time.Minute + 30*time.Second),
	})
	require.Equal(t, "Claude · 5h", fraction.Label)
	require.Contains(t, fraction.Value, "已用 75%")
	require.Contains(t, fraction.Value, "已限流")
	require.Contains(t, fraction.Value, "2小时30分钟后重置")

	amount := usageMeterRow(usage.Meter{Label: "credits", Left: 42.5})
	require.Equal(t, "credits", amount.Label)
	require.Equal(t, "剩余 42.5", amount.Value)
	require.Equal(t, "即将重置", usageResetText(time.Now().Add(-time.Minute)))
	require.Equal(t, "30分钟后重置", usageResetText(time.Now().Add(30*time.Minute+30*time.Second)))
}

func TestSendPromptCompactCallsSummarize(t *testing.T) {
	t.Parallel()

	u, ws := newSlashTestUI(t, "sess-1")
	cmd := u.sendPrompt("/compact focus on the API changes")
	require.NotNil(t, cmd)
	require.Nil(t, cmd())
	require.Equal(t, []summarizeCall{{
		sessionID:    "sess-1",
		instructions: "focus on the API changes",
	}}, ws.summarizeCalls)

	busyUI, busyWS := newSlashTestUI(t, "sess-1")
	busyUI.agentBusyCache.set(true)
	msg := infoMsg(t, busyUI.sendPrompt("/compact"))
	require.Equal(t, util.InfoTypeWarn, msg.Type)
	require.Contains(t, msg.Msg, "busy")
	require.Empty(t, busyWS.summarizeCalls)

	noSessionUI, _ := newSlashTestUI(t, "")
	msg = infoMsg(t, noSessionUI.sendPrompt("/compact"))
	require.Equal(t, util.InfoTypeInfo, msg.Type)
	require.Contains(t, msg.Msg, "当前没有可压缩的会话")
}

func TestSendPromptClearStartsNewSession(t *testing.T) {
	t.Parallel()

	u, ws := newSlashTestUI(t, "sess-1")
	_ = u.sendPrompt("/clear")
	require.Nil(t, u.session, "the active session is cleared immediately")
	require.Equal(t, uiLanding, u.state)
	require.Empty(t, ws.runPrompts)

	busyUI, _ := newSlashTestUI(t, "sess-1")
	busyUI.agentBusyCache.set(true)
	msg := infoMsg(t, busyUI.sendPrompt("/clear"))
	require.Equal(t, util.InfoTypeWarn, msg.Type)
	require.NotNil(t, busyUI.session, "a busy agent keeps the current session")
}

func TestSendPromptEffortSetsLevelAndTogglesThinking(t *testing.T) {
	t.Parallel()

	t.Run("sets reasoning effort", func(t *testing.T) {
		t.Parallel()
		u, ws := newSlashTestUI(t, "sess-1")
		configureSlashModel(ws,
			config.SelectedModel{Provider: "anthropic", Model: "claude", ReasoningEffort: "high"},
			catwalk.Model{
				ID:   "claude",
				Name: "Claude",
				Reasoning: catwalk.Reasoning{
					Thinking:           catwalk.ThinkingToggleable,
					EffortLevels:       catwalk.NewEffortLevels("low", "high"),
					DefaultEffortLevel: "high",
				},
			},
		)

		cmd := u.sendPrompt("/effort low")
		require.NotNil(t, cmd)
		require.Equal(t, "low", ws.cfg.Models[config.SelectedModelTypeLarge].ReasoningEffort)
		require.Empty(t, ws.runPrompts)

		msg := infoMsg(t, u.sendPrompt("/effort turbo"))
		require.Equal(t, util.InfoTypeWarn, msg.Type)
		require.Contains(t, msg.Msg, "low / high")

		// With no argument the picker opens instead of changing the value.
		require.Nil(t, u.sendPrompt("/effort"))
		require.True(t, u.dialog.ContainsDialog(dialog.ReasoningID))
	})

	t.Run("toggles thinking for toggle-only model", func(t *testing.T) {
		t.Parallel()
		u, ws := newSlashTestUI(t, "sess-1")
		configureSlashModel(ws,
			config.SelectedModel{Provider: "anthropic", Model: "claude", Think: true},
			catwalk.Model{
				ID:        "claude",
				Name:      "Claude",
				Reasoning: catwalk.Reasoning{Thinking: catwalk.ThinkingToggleable},
			},
		)

		require.NotNil(t, u.sendPrompt("/effort off"))
		require.False(t, ws.cfg.Models[config.SelectedModelTypeLarge].Think)
		require.NotNil(t, u.sendPrompt("/effort on"))
		require.True(t, ws.cfg.Models[config.SelectedModelTypeLarge].Think)
		require.NotNil(t, u.sendPrompt("/effort"))
		require.False(t, ws.cfg.Models[config.SelectedModelTypeLarge].Think)
		msg := infoMsg(t, u.sendPrompt("/effort maybe"))
		require.Equal(t, util.InfoTypeWarn, msg.Type)
	})

	t.Run("non reasoning model reports unsupported", func(t *testing.T) {
		t.Parallel()
		u, ws := newSlashTestUI(t, "sess-1")
		configureSlashModel(ws,
			config.SelectedModel{Provider: "anthropic", Model: "plain"},
			catwalk.Model{
				ID:        "plain",
				Name:      "Plain",
				Reasoning: catwalk.Reasoning{Thinking: catwalk.ThinkingNever},
			},
		)
		msg := infoMsg(t, u.sendPrompt("/effort high"))
		require.Equal(t, util.InfoTypeInfo, msg.Type)
		require.Contains(t, msg.Msg, "不支持")
	})
}

func TestSendPromptOpensBuiltinDialogs(t *testing.T) {
	t.Parallel()

	t.Run("sessions", func(t *testing.T) {
		t.Parallel()
		u, ws := newSlashTestUI(t, "sess-1")
		ws.sessions = []session.Session{{ID: "sess-1", Title: "Current"}}
		require.Nil(t, u.sendPrompt("/sessions"))
		require.True(t, u.dialog.ContainsDialog(dialog.SessionsID))
	})

	t.Run("skills", func(t *testing.T) {
		t.Parallel()
		u, _ := newSlashTestUI(t, "sess-1")
		require.NotNil(t, u.sendPrompt("/skills"))
		require.True(t, u.dialog.ContainsDialog(dialog.SkillsTogglesID))
	})

	t.Run("theme", func(t *testing.T) {
		t.Parallel()
		u, _ := newSlashTestUI(t, "sess-1")
		require.Nil(t, u.sendPrompt("/theme"))
		require.True(t, u.dialog.ContainsDialog(dialog.ThemeID))
	})

	t.Run("mcp without configured servers reports info", func(t *testing.T) {
		t.Parallel()
		u, _ := newSlashTestUI(t, "sess-1")
		msg := infoMsg(t, u.sendPrompt("/mcp"))
		require.Equal(t, util.InfoTypeInfo, msg.Type)
		require.Contains(t, msg.Msg, "当前没有配置 MCP 服务")
	})
}

func TestSendPromptPreservesSkillAndCustomCommandPrecedence(t *testing.T) {
	t.Parallel()

	t.Run("custom command shadows builtin", func(t *testing.T) {
		t.Parallel()
		u, ws := newSlashTestUI(t, "sess-1")
		ws.agentReady = true
		u.customCommands = []commands.CustomCommand{{
			ID:      "user:theme",
			Name:    "user:theme",
			Content: "CUSTOM $ARGUMENTS",
		}}

		cmd := u.sendPrompt("/theme hello")
		require.NotNil(t, cmd)
		require.False(t, u.dialog.ContainsDialog(dialog.ThemeID), "custom command must win over the builtin")

		batch, ok := cmd().(tea.BatchMsg)
		require.True(t, ok)
		for _, nested := range batch {
			if nested != nil {
				nested()
			}
		}
		require.Equal(t, []string{"CUSTOM hello"}, ws.runPrompts)
	})

	t.Run("skill shadows builtin", func(t *testing.T) {
		t.Parallel()
		u, ws := newSlashTestUI(t, "sess-1")
		ws.readSkillBody = "---\nname: theme\ndescription: Theme skill\n---\nSKILL $ARGUMENTS"
		u.skillEntries = []skills.CatalogEntry{{
			ID:            "/skills/theme/SKILL.md",
			Name:          "theme",
			Description:   "Theme skill",
			UserInvocable: true,
		}}

		cmd := u.sendPrompt("/theme hello")
		require.NotNil(t, cmd)
		require.False(t, u.dialog.ContainsDialog(dialog.ThemeID), "skill must win over the builtin")
		msg, ok := cmd().(sendMessageMsg)
		require.True(t, ok, "got %T", msg)
		require.Contains(t, msg.Content, "<name>theme</name>")
		require.Contains(t, msg.Content, "SKILL hello")
		require.Contains(t, msg.Content, "/skills/theme/SKILL.md")
		require.Equal(t, []string{"/skills/theme/SKILL.md"}, ws.readSkillCalls)
	})

	t.Run("unknown slash falls through as prompt", func(t *testing.T) {
		t.Parallel()
		u, ws := newSlashTestUI(t, "sess-1")
		ws.agentReady = true

		cmd := u.sendPrompt("/unknown foo")
		require.NotNil(t, cmd)
		batch, ok := cmd().(tea.BatchMsg)
		require.True(t, ok)
		for _, nested := range batch {
			if nested != nil {
				nested()
			}
		}
		require.Equal(t, []string{"/unknown foo"}, ws.runPrompts)
	})
}

func TestSlashKeyOpensGroupedCompletionPopup(t *testing.T) {
	t.Parallel()

	u := newFrameTestUI(t)
	if ws, ok := u.com.Workspace.(*testWorkspace); ok {
		ws.cfg.Options = &config.Options{TUI: &config.TUIOptions{}}
	}
	u.focus = uiFocusEditor
	u.completions = completions.New(
		u.com.Styles.Completions.Normal,
		u.com.Styles.Completions.Focused,
		u.com.Styles.Completions.Match,
	)
	u.completions.SetSlashStyles(slashCardStyles(u.com.Styles))
	u.skillEntries = []skills.CatalogEntry{{
		ID:            "/skills/foo/SKILL.md",
		Name:          "foo",
		Description:   "Foo skill",
		UserInvocable: true,
	}}
	u.textarea.SetValue("")
	u.textarea.Focus()

	u.Update(tea.KeyPressMsg{Code: '/', Text: "/"})
	require.True(t, u.completionsOpen)
	require.Equal(t, byte('/'), u.completionsTrigger)
	require.Equal(t, "/", u.textarea.Value())

	rendered := ansi.Strip(u.completions.Render())
	require.Contains(t, rendered, "斜杠命令")
	require.Contains(t, rendered, "12 命令 · 1 技能")
	require.Contains(t, rendered, "│   命令")
	require.Contains(t, rendered, "/plan")
	require.NotContains(t, rendered, "/foo", "skills start below the fold when commands fill the viewport")
	require.Contains(t, rendered, "↓ 还有 5 项")

	u.completions.Filter("foo")
	filtered := ansi.Strip(u.completions.Render())
	require.Contains(t, filtered, "1 项匹配")
	require.Contains(t, filtered, "/foo")
	require.Contains(t, filtered, "│   技能")
	u.completions.Filter("")

	u.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	require.False(t, u.completionsOpen, "selecting inserts the command and closes the popup")
	require.Equal(t, "/clear ", u.textarea.Value(), "the first selectable command is inserted")
}
