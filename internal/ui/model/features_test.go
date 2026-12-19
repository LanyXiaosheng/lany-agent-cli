package model

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/catwalk/v3/pkg/catwalk"
	"github.com/charmbracelet/crush/internal/agent/tools/mcp"
	"github.com/charmbracelet/crush/internal/commands"
	"github.com/charmbracelet/crush/internal/config"
	"github.com/charmbracelet/crush/internal/csync"
	"github.com/charmbracelet/crush/internal/history"
	"github.com/charmbracelet/crush/internal/lsp"
	"github.com/charmbracelet/crush/internal/message"
	"github.com/charmbracelet/crush/internal/session"
	"github.com/charmbracelet/crush/internal/skills"
	"github.com/charmbracelet/crush/internal/ui/dialog"
	"github.com/charmbracelet/crush/internal/ui/util"
	"github.com/charmbracelet/crush/internal/workspace"
	"github.com/stretchr/testify/require"
)

// featureWorkspace extends slashWorkspace with the session, message and
// config-mutation methods exercised by the newer slash commands and dialogs.
type featureWorkspace struct {
	*slashWorkspace
	workingDir   string
	session      session.Session
	messages     []message.Message
	userMessages []message.Message

	restoreCalls []string
	restoreErr   error
}

func (w *featureWorkspace) WorkingDir() string { return w.workingDir }

func (w *featureWorkspace) AgentQueuedPrompts(string) int { return 0 }

func (w *featureWorkspace) AgentModel() workspace.AgentModel { return workspace.AgentModel{} }

func (w *featureWorkspace) AgentSessionStatus(string) (bool, workspace.AgentModel) {
	return false, workspace.AgentModel{}
}

func (w *featureWorkspace) AgentRunningBackgroundJobs(string) int { return 0 }

func (w *featureWorkspace) AgentQueuedPromptsList(string) []string { return nil }

func (w *featureWorkspace) FileTrackerListReadFiles(context.Context, string) ([]string, error) {
	return nil, nil
}

func (w *featureWorkspace) SetCurrentSession(context.Context, string) error { return nil }

func (w *featureWorkspace) LSPGetStates() map[string]workspace.LSPClientInfo { return nil }

func (w *featureWorkspace) LSPGetDiagnosticCounts(string) lsp.DiagnosticCounts {
	return lsp.DiagnosticCounts{}
}

func (w *featureWorkspace) MCPGetStates() map[string]mcp.ClientInfo { return nil }

func (w *featureWorkspace) ListSkills(context.Context) ([]skills.CatalogEntry, error) {
	return nil, nil
}

func (w *featureWorkspace) ListMCPPrompts(context.Context) ([]commands.MCPPrompt, error) {
	return nil, nil
}

func (w *featureWorkspace) MCPPendingAuth() []mcp.PendingAuthServer { return nil }

func (w *featureWorkspace) MCPAuthURL(string) string { return "" }

func (w *featureWorkspace) MCPServersDisabled(context.Context) ([]string, error) { return nil, nil }

func (w *featureWorkspace) MCPServersEnabled(context.Context) ([]string, error) { return nil, nil }

func (w *featureWorkspace) SiteName() string { return "" }

func (w *featureWorkspace) GetSession(context.Context, string) (session.Session, error) {
	return w.session, nil
}

func (w *featureWorkspace) ListMessages(context.Context, string) ([]message.Message, error) {
	return w.messages, nil
}

func (w *featureWorkspace) ListUserMessages(context.Context, string) ([]message.Message, error) {
	return w.userMessages, nil
}

func (w *featureWorkspace) ListSessionHistory(context.Context, string) ([]history.File, error) {
	return nil, nil
}

func (w *featureWorkspace) ensureOptions() *config.Options {
	if w.cfg.Options == nil {
		w.cfg.Options = &config.Options{}
	}
	return w.cfg.Options
}

func (w *featureWorkspace) SetConfigField(_ config.Scope, key string, value any) error {
	return w.SetConfigFields(config.ScopeGlobal, map[string]any{key: value})
}

func (w *featureWorkspace) SetConfigFields(_ config.Scope, fields map[string]any) error {
	opts := w.ensureOptions()
	for key, value := range fields {
		switch key {
		case "options.disable_auto_summarize":
			if b, ok := value.(bool); ok {
				opts.DisableAutoSummarize = b
			}
		case "options.auto_summarize_threshold":
			if n, ok := value.(int); ok {
				v := n
				opts.AutoSummarizeThreshold = &v
			}
		}
	}
	return nil
}

func (w *featureWorkspace) RemoveConfigField(_ config.Scope, key string) error {
	if key == "options.auto_summarize_threshold" {
		w.ensureOptions().AutoSummarizeThreshold = nil
	}
	return nil
}

func (w *featureWorkspace) AgentRestoreSummarize(_ context.Context, sessionID string) error {
	w.restoreCalls = append(w.restoreCalls, sessionID)
	return w.restoreErr
}

func newFeatureUI(t *testing.T, sessionID string) (*UI, *featureWorkspace) {
	t.Helper()
	u, base := newSlashTestUI(t, sessionID)
	fw := &featureWorkspace{
		slashWorkspace: base,
		workingDir:     t.TempDir(),
	}
	if sessionID != "" {
		fw.session = session.Session{ID: sessionID, Title: "Test Session"}
	}
	u.com.Workspace = fw
	return u, fw
}

// runAllCmds executes a command tree, following batch/sequence wrappers, so
// side effects such as AgentRun and AgentSummarize happen.
func runAllCmds(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	msg := cmd()
	if msg == nil {
		return
	}
	if batch, ok := msg.(tea.BatchMsg); ok {
		for _, c := range batch {
			runAllCmds(c)
		}
		return
	}
	// tea.Sequence returns an unexported slice of commands; follow any slice
	// of tea.Cmd so sequence side effects execute too.
	rv := reflect.ValueOf(msg)
	cmdType := reflect.TypeOf(tea.Cmd(nil))
	if rv.Kind() == reflect.Slice && rv.Type().Elem() == cmdType {
		for i := range rv.Len() {
			c, _ := rv.Index(i).Interface().(tea.Cmd)
			runAllCmds(c)
		}
	}
}

func TestSlashAutocompactUpdatesConfigAndContextRows(t *testing.T) {
	t.Parallel()

	u, ws := newFeatureUI(t, "sess-1")
	u.agentReady = true
	u.agentModel = workspace.AgentModel{
		ModelCfg: config.SelectedModel{Provider: "anthropic", Model: "claude"},
		CatwalkCfg: catwalk.Model{
			ID:               "claude",
			Name:             "Claude",
			ContextWindow:    200000,
			DefaultMaxTokens: 20000,
		},
	}
	u.session.PromptTokens = 50000
	u.session.CompletionTokens = 10000

	msg := infoMsg(t, u.sendPrompt("/autocompact"))
	require.Equal(t, util.InfoTypeInfo, msg.Type)
	require.Contains(t, msg.Msg, "开启 · 默认余量触发")

	msg = infoMsg(t, u.sendPrompt("/autocompact 75%"))
	require.Contains(t, msg.Msg, "75%")
	require.NotNil(t, ws.cfg.Options.AutoSummarizeThreshold)
	require.Equal(t, 75, *ws.cfg.Options.AutoSummarizeThreshold)
	require.False(t, ws.cfg.Options.DisableAutoSummarize)

	rows := u.contextInfoRows()
	autoRow, ok := infoRow(rows, "自动压缩")
	require.True(t, ok)
	require.Equal(t, "开启 · 上下文达到 75% 时触发", autoRow.Value)
	triggerRow, ok := infoRow(rows, "压缩触发阈值")
	require.True(t, ok)
	require.Equal(t, "150,000（75%） · 还差 90,000", triggerRow.Value)

	msg = infoMsg(t, u.sendPrompt("/autocompact off"))
	require.Equal(t, "自动压缩已关闭", msg.Msg)
	require.True(t, ws.cfg.Options.DisableAutoSummarize)
	rows = u.contextInfoRows()
	triggerRow, _ = infoRow(rows, "压缩触发阈值")
	require.Equal(t, "已关闭", triggerRow.Value)
	autoRow, _ = infoRow(rows, "自动压缩")
	require.Equal(t, "关闭", autoRow.Value)

	msg = infoMsg(t, u.sendPrompt("/autocompact default"))
	require.Contains(t, msg.Msg, "恢复默认阈值")
	require.Nil(t, ws.cfg.Options.AutoSummarizeThreshold)

	msg = infoMsg(t, u.sendPrompt("/autocompact 120"))
	require.Equal(t, util.InfoTypeWarn, msg.Type)
	require.Contains(t, msg.Msg, "用法")
	msg = infoMsg(t, u.sendPrompt("/autocompact nope"))
	require.Equal(t, util.InfoTypeWarn, msg.Type)
}

func TestContextSwitchWarningThresholds(t *testing.T) {
	t.Parallel()

	cfg := &config.Config{Options: &config.Options{}}
	threshold := 75
	cfg.Options.AutoSummarizeThreshold = &threshold

	warn, ok := contextSwitchWarningFor(150000, "Small", 200000, 20000, cfg)
	require.True(t, ok)
	require.Equal(t, int64(150000), warn.Trigger)
	require.Equal(t, "Small", warn.ModelName)
	_, ok = contextSwitchWarningFor(149999, "Small", 200000, 20000, cfg)
	require.False(t, ok)

	// With auto-compaction disabled the fallback is 80% of the window.
	cfg.Options.DisableAutoSummarize = true
	_, ok = contextSwitchWarningFor(159999, "Small", 200000, 20000, cfg)
	require.False(t, ok)
	_, ok = contextSwitchWarningFor(160000, "Small", 200000, 20000, cfg)
	require.True(t, ok)

	_, ok = contextSwitchWarningFor(0, "Small", 200000, 20000, cfg)
	require.False(t, ok)
	_, ok = contextSwitchWarningFor(1000, "Small", 0, 0, cfg)
	require.False(t, ok)
}

func TestContextWarningOneClickCompaction(t *testing.T) {
	t.Parallel()

	u, ws := newFeatureUI(t, "sess-1")
	u.dialog.OpenDialog(dialog.NewContextWarning(u.com, "sess-1", "提醒", []dialog.InfoRow{
		{Label: "提醒", Value: "建议压缩"},
	}))
	cmd := u.handleDialogAction(dialog.ActionCompactSession{SessionID: "sess-1"})
	require.False(t, u.dialog.ContainsDialog(dialog.ContextWarningID))
	runAllCmds(cmd)
	require.Equal(t, []summarizeCall{{sessionID: "sess-1"}}, ws.summarizeCalls)

	// A stale session ID must not compact the current session.
	u2, ws2 := newFeatureUI(t, "sess-1")
	runAllCmds(u2.handleDialogAction(dialog.ActionCompactSession{SessionID: "other"}))
	require.Empty(t, ws2.summarizeCalls)
}

func TestSlashRetryResendsAndEditsLastPrompt(t *testing.T) {
	t.Parallel()

	u, ws := newFeatureUI(t, "sess-1")
	ws.agentReady = true
	ws.userMessages = []message.Message{
		{Role: message.User, Parts: []message.ContentPart{message.TextContent{Text: "hidden continuation", Hidden: true}}},
		{Role: message.User, Parts: []message.ContentPart{
			message.TextContent{Text: "fix the bug"},
			message.BinaryContent{Path: "/tmp/shot.png", MIMEType: "image/png", Data: []byte{1, 2, 3}},
		}},
	}

	msg := u.sendPrompt("/retry")()
	retry, ok := msg.(retryPromptMsg)
	require.True(t, ok)
	require.True(t, retry.found)
	require.Equal(t, "fix the bug", retry.prompt)
	require.Len(t, retry.attachments, 1)
	require.Equal(t, "shot.png", retry.attachments[0].FileName)
	require.Equal(t, "image/png", retry.attachments[0].MimeType)
	require.Equal(t, []byte{1, 2, 3}, retry.attachments[0].Content)

	_, cmd := u.Update(retry)
	runAllCmds(cmd)
	require.Equal(t, []string{"fix the bug"}, ws.runPrompts)

	// "edit" loads the prompt into the editor instead of sending it.
	edit := u.sendPrompt("/retry edit")()
	retry, ok = edit.(retryPromptMsg)
	require.True(t, ok)
	require.True(t, retry.edit)
	_, cmd = u.Update(retry)
	runAllCmds(cmd)
	require.Equal(t, "fix the bug", u.textarea.Value())
	require.Equal(t, uiFocusEditor, u.focus)
	require.Equal(t, []string{"fix the bug"}, ws.runPrompts, "edit must not resend")

	// Busy blocks a resend but still allows loading for edit.
	u.agentBusyCache.set(true)
	warn := infoMsg(t, u.sendPrompt("/retry"))
	require.Equal(t, util.InfoTypeWarn, warn.Type)
	require.NotNil(t, u.sendPrompt("/retry edit"))

	// No eligible messages reports cleanly.
	ws.userMessages = nil
	u.agentBusyCache.set(false)
	retry, ok = u.sendPrompt("/retry")().(retryPromptMsg)
	require.True(t, ok)
	require.False(t, retry.found)
	_, cmd = u.Update(retry)
	require.True(t, hasInfoMsg(collectInfoMsgs(cmd), "没有可重试"))
}

// collectInfoMsgs executes a command tree and returns every util.InfoMsg
// produced by its leaves.
func collectInfoMsgs(cmd tea.Cmd) []util.InfoMsg {
	if cmd == nil {
		return nil
	}
	msg := cmd()
	if msg == nil {
		return nil
	}
	if info, ok := msg.(util.InfoMsg); ok {
		return []util.InfoMsg{info}
	}
	if batch, ok := msg.(tea.BatchMsg); ok {
		var out []util.InfoMsg
		for _, c := range batch {
			out = append(out, collectInfoMsgs(c)...)
		}
		return out
	}
	rv := reflect.ValueOf(msg)
	cmdType := reflect.TypeOf(tea.Cmd(nil))
	if rv.Kind() == reflect.Slice && rv.Type().Elem() == cmdType {
		var out []util.InfoMsg
		for i := range rv.Len() {
			c, _ := rv.Index(i).Interface().(tea.Cmd)
			out = append(out, collectInfoMsgs(c)...)
		}
		return out
	}
	return nil
}

func hasInfoMsg(msgs []util.InfoMsg, substr string) bool {
	for _, m := range msgs {
		if strings.Contains(m.Msg, substr) {
			return true
		}
	}
	return false
}

func TestSlashHistoryOpensPickerAndLoadsSelection(t *testing.T) {
	t.Parallel()

	u, _ := newFeatureUI(t, "sess-1")
	msg := infoMsg(t, u.sendPrompt("/history"))
	require.Contains(t, msg.Msg, "暂无历史提示")

	u.promptHistory.messages = []string{"first prompt", "deploy the service", "third"}
	require.Nil(t, u.sendPrompt("/history deploy"))
	require.True(t, u.dialog.ContainsDialog(dialog.HistoryID))

	cmd := u.handleDialogAction(dialog.ActionSelectHistory{Prompt: "deploy the service"})
	runAllCmds(cmd)
	require.False(t, u.dialog.ContainsDialog(dialog.HistoryID))
	require.Equal(t, "deploy the service", u.textarea.Value())
	require.Equal(t, uiFocusEditor, u.focus)
}

func TestSlashExportWritesMarkdownAndJSON(t *testing.T) {
	t.Parallel()

	u, ws := newFeatureUI(t, "sess-abc123456")
	ws.messages = []message.Message{
		{ID: "m1", Role: message.User, Parts: []message.ContentPart{message.TextContent{Text: "hello"}}},
		{ID: "m2", Role: message.Assistant, Parts: []message.ContentPart{
			message.ReasoningContent{Thinking: "thinking hard"},
			message.TextContent{Text: "world"},
			message.ToolCall{ID: "t1", Name: "bash", Input: `{"cmd":"ls"}`},
			message.ToolResult{ToolCallID: "t1", Name: "bash", Content: "file.txt"},
		}},
	}

	msg := infoMsg(t, u.sendPrompt("/export md report.md"))
	require.Contains(t, msg.Msg, filepath.Join(ws.workingDir, "report.md"))
	md, err := os.ReadFile(filepath.Join(ws.workingDir, "report.md"))
	require.NoError(t, err)
	content := string(md)
	require.Contains(t, content, "# Test Session")
	require.Contains(t, content, "## 用户")
	require.Contains(t, content, "hello")
	require.Contains(t, content, "## 助手")
	require.Contains(t, content, "world")
	require.Contains(t, content, "thinking hard")
	require.Contains(t, content, `"cmd":"ls"`)
	require.Contains(t, content, "file.txt")

	msg = infoMsg(t, u.sendPrompt("/export json out.json"))
	require.Contains(t, msg.Msg, filepath.Join(ws.workingDir, "out.json"))
	data, err := os.ReadFile(filepath.Join(ws.workingDir, "out.json"))
	require.NoError(t, err)
	var exported sessionExport
	require.NoError(t, json.Unmarshal(data, &exported))
	require.Equal(t, "sess-abc123456", exported.SessionID)
	require.Equal(t, "Test Session", exported.Title)
	require.Len(t, exported.Messages, 2)
	require.Equal(t, "hello", exported.Messages[0].Text)
	require.Equal(t, "thinking hard", exported.Messages[1].Reasoning)
	require.Len(t, exported.Messages[1].ToolCalls, 1)
	require.Equal(t, "bash", exported.Messages[1].ToolCalls[0].Name)
	require.Len(t, exported.Messages[1].ToolResults, 1)

	// A directory target gets the default timestamped name inside it.
	dir := filepath.Join(ws.workingDir, "exports")
	require.NoError(t, os.MkdirAll(dir, 0o755))
	msg = infoMsg(t, u.sendPrompt("/export md exports"))
	require.Contains(t, msg.Msg, dir)
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	require.Len(t, entries, 1)
	require.True(t, strings.HasPrefix(entries[0].Name(), "lany-export-sess-abc-"))

	noSession, _ := newFeatureUI(t, "")
	info := infoMsg(t, noSession.sendPrompt("/export"))
	require.Contains(t, info.Msg, "没有可导出")
}

func TestParseExportArgs(t *testing.T) {
	t.Parallel()

	cases := []struct {
		in, format, path string
	}{
		{"", "md", ""},
		{"json", "json", ""},
		{"md out.md", "md", "out.md"},
		{"markdown dir/out.md", "md", "dir/out.md"},
		{"out.json", "md", "out.json"},
		{"json my dir/out.json", "json", "my dir/out.json"},
	}
	for _, tc := range cases {
		format, path := parseExportArgs(tc.in)
		require.Equal(t, tc.format, format, tc.in)
		require.Equal(t, tc.path, path, tc.in)
	}
}

func TestSlashRestoreAndCompactPreview(t *testing.T) {
	t.Parallel()

	u, ws := newFeatureUI(t, "sess-1")
	cmd := u.sendPrompt("/restore")
	require.NotNil(t, cmd)
	// The restore side effect runs first; the session reload command follows.
	runAllCmds(cmd)
	require.Equal(t, []string{"sess-1"}, ws.restoreCalls)

	previewCmd := u.sendPrompt("/compact preview focus on tests")
	require.NotNil(t, previewCmd)
	msg, ok := previewCmd().(previewCheckpointMsg)
	require.True(t, ok)
	require.Equal(t, "focus on tests", ws.previewCalls[0])
	_ = msg
}

// AgentRemoveQueuedPrompt lets queueWorkspace remove entries from its stub
// queue so the UI removal flow can be tested end to end.
func (w *queueWorkspace) AgentRemoveQueuedPrompt(_ string, index int) (string, bool) {
	if index < 0 || index >= len(w.queued) {
		return "", false
	}
	prompt := w.queued[index]
	w.queued = slices.Delete(slices.Clone(w.queued), index, index+1)
	return prompt, true
}

func TestQueuedPromptUI_RemoveAndEdit(t *testing.T) {
	m, ws := newQueueUI(t)
	ws.queued = []string{"first", "second", "third"}
	m.promptQueue.SetFetched(slices.Clone(ws.queued))
	m.queueCursor = 1

	cmd := m.removeSelectedQueuedPrompt(false)
	require.NotNil(t, cmd)
	msg, ok := cmd().(queuePromptRemovedMsg)
	require.True(t, ok)
	require.True(t, msg.found)
	require.Equal(t, "second", msg.prompt)
	require.Equal(t, 1, msg.index)

	cmds := m.applyQueuedPromptRemoved(msg)
	require.Equal(t, []string{"first", "third"}, m.promptQueue.Items())
	require.Equal(t, []string{"first", "third"}, ws.queued)
	require.Equal(t, 1, m.queueCursor)
	requireHasInfo(t, cmds, "已从队列移除")

	// Removing the last item with edit puts it back in the editor.
	m.queueCursor = 1
	cmd = m.removeSelectedQueuedPrompt(true)
	msg, ok = cmd().(queuePromptRemovedMsg)
	require.True(t, ok)
	require.True(t, msg.edit)
	require.Equal(t, "third", msg.prompt)
	cmds = m.applyQueuedPromptRemoved(msg)
	require.Equal(t, []string{"first"}, m.promptQueue.Items())
	require.Equal(t, "third", m.textarea.Value())
	require.Equal(t, uiFocusEditor, m.focus)
	requireHasInfo(t, cmds, "已把队列消息移回输入框")

	// A stale/failed removal leaves the queue untouched and warns.
	stale := m.applyQueuedPromptRemoved(queuePromptRemovedMsg{
		sessionID: "s1", index: 0, found: false,
	})
	require.Equal(t, []string{"first"}, m.promptQueue.Items())
	requireHasInfo(t, stale, "队列已变化")
}

func requireHasInfo(t *testing.T, cmds []tea.Cmd, substr string) {
	t.Helper()
	for _, cmd := range cmds {
		if cmd == nil {
			continue
		}
		msg, ok := cmd().(util.InfoMsg)
		if !ok {
			continue
		}
		if strings.Contains(msg.Msg, substr) {
			return
		}
	}
	t.Fatalf("no info message containing %q", substr)
}

func TestModelSwitchWarningRows(t *testing.T) {
	t.Parallel()

	threshold := 75
	cfg := &config.Config{
		Options:   &config.Options{AutoSummarizeThreshold: &threshold},
		Providers: csync.NewMap[string, config.ProviderConfig](),
	}
	cfg.Providers.Set("anthropic", config.ProviderConfig{
		ID:   "anthropic",
		Name: "Anthropic",
		Models: []catwalk.Model{{
			ID:               "small",
			Name:             "Small",
			ContextWindow:    100000,
			DefaultMaxTokens: 10000,
		}},
	})

	rows := modelSwitchWarningRows(cfg, 80000, "anthropic", "small")
	require.Len(t, rows, 3)
	row, _ := infoRow(rows, "新模型")
	require.Equal(t, "Small（窗口 100K）", row.Value)
	row, _ = infoRow(rows, "当前上下文")
	require.Equal(t, "80K（80%）", row.Value)
	row, _ = infoRow(rows, "提醒")
	require.Contains(t, row.Value, "接近或超过")

	require.Nil(t, modelSwitchWarningRows(cfg, 70000, "anthropic", "small"))
	require.Nil(t, modelSwitchWarningRows(cfg, 80000, "anthropic", "missing"))

	rows = modelSwitchWarningRows(cfg, 120000, "anthropic", "small")
	row, _ = infoRow(rows, "提醒")
	require.Contains(t, row.Value, "超过新模型的上下文窗口")
}

func TestExportReasoningOnlyAssistantMessage(t *testing.T) {
	t.Parallel()

	sess := session.Session{ID: "sess-1", Title: "Reasoning"}
	msgs := []message.Message{{
		ID:    "m1",
		Role:  message.Assistant,
		Parts: []message.ContentPart{message.ReasoningContent{Thinking: "only thinking"}},
	}}
	md := formatSessionExportMarkdown(sess, msgs, time.Unix(0, 0))
	require.Contains(t, md, "## 助手")
	require.Contains(t, md, "only thinking")
	exported := buildSessionExportJSON(sess, msgs, time.Unix(0, 0))
	require.Len(t, exported.Messages, 1)
	require.Equal(t, "only thinking", exported.Messages[0].Reasoning)
}
