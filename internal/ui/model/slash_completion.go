package model

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/crush/internal/slashrecent"
	"github.com/charmbracelet/crush/internal/ui/completions"
	"github.com/charmbracelet/crush/internal/ui/util"
)

// slashRecentLoadedMsg delivers the persisted recent slash names loaded
// off the UI goroutine.
type slashRecentLoadedMsg struct {
	names []string
}

// slashRecentPath returns the per-project recent-names file path, or "" when
// no data directory is available (tests, uninitialized config).
func (m *UI) slashRecentPath() string {
	cfg := m.com.Config()
	if cfg == nil || cfg.Options == nil {
		return ""
	}
	return slashrecent.FilePath(cfg.Options.DataDirectory)
}

// loadSlashRecent reads the persisted recent slash names on a command
// goroutine. It is a no-op when there is nowhere to persist state.
func (m *UI) loadSlashRecent() tea.Cmd {
	path := m.slashRecentPath()
	if path == "" {
		return nil
	}
	return func() tea.Msg {
		return slashRecentLoadedMsg{names: slashrecent.Load(path)}
	}
}

// applySlashRecentLoaded merges loaded names behind any entries recorded
// while the read was in flight and refreshes an open command card.
func (m *UI) applySlashRecentLoaded(names []string) {
	merged := make([]string, 0, len(m.slashRecent)+len(names))
	seen := make(map[string]struct{}, len(m.slashRecent)+len(names))
	add := func(list []string) {
		for _, name := range list {
			name = strings.TrimSpace(name)
			if name == "" {
				continue
			}
			if _, dup := seen[name]; dup {
				continue
			}
			seen[name] = struct{}{}
			merged = append(merged, name)
			if len(merged) >= slashrecent.MaxEntries {
				return
			}
		}
	}
	add(m.slashRecent)
	add(names)
	m.slashRecent = merged
	if m.completions != nil && m.completionsOpen && m.completionsTrigger == '/' {
		m.completions.SetSlashRecent(m.slashRecent)
	}
}

// recordSlashRecent records name as the most recently used slash entry and
// schedules a save off-thread. It returns nil when nothing needs saving.
func (m *UI) recordSlashRecent(name string) tea.Cmd {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil
	}
	updated := slashrecent.Insert(m.slashRecent, name, slashrecent.MaxEntries)
	m.slashRecent = updated
	if m.completions != nil && m.completionsOpen && m.completionsTrigger == '/' {
		m.completions.SetSlashRecent(updated)
	}
	path := m.slashRecentPath()
	if path == "" {
		return nil
	}
	snapshot := append([]string(nil), updated...)
	return func() tea.Msg {
		if err := slashrecent.Save(path, snapshot); err != nil {
			return util.ReportWarn("保存最近命令记录失败：" + err.Error())
		}
		return nil
	}
}

// withSlashRecent wraps a slash command's command so the entry is recorded
// in the recent list and persisted alongside it.
func (m *UI) withSlashRecent(name string, cmd tea.Cmd) tea.Cmd {
	save := m.recordSlashRecent(name)
	if save == nil {
		return cmd
	}
	if cmd == nil {
		return save
	}
	return tea.Batch(cmd, save)
}

// slashArgumentSuggestions returns enumerated arguments for a built-in
// command. /effort exposes the current model's effort levels (or on/off for
// toggle-only thinking models); /autocompact, /export, /compact and /retry
// offer their documented keyword arguments.
func (m *UI) slashArgumentSuggestions(name string) (string, []completions.SlashArgumentCompletionValue, bool) {
	cmd, ok := findSlashCommand(name)
	if !ok {
		return "", nil, false
	}
	switch cmd.Name {
	case "effort", "autocompact", "export", "compact", "retry":
	default:
		return "", nil, false
	}
	taken := make(map[string]struct{})
	for _, entry := range m.skillEntries {
		if entry.UserInvocable && entry.Name != "" {
			taken[entry.Name] = struct{}{}
		}
	}
	for _, custom := range m.customCommands {
		if custom.Skill != nil {
			continue
		}
		if n := custom.SlashName(); n != "" {
			taken[n] = struct{}{}
		}
	}
	if cmd.collides(taken) {
		return "", nil, false
	}
	switch cmd.Name {
	case "autocompact":
		return cmd.Name, m.autoCompactArgumentValues(cmd.Name), true
	case "export":
		return cmd.Name, []completions.SlashArgumentCompletionValue{
			{Command: cmd.Name, Value: "md", Description: "导出为 Markdown（默认）", Current: true},
			{Command: cmd.Name, Value: "json", Description: "导出为 JSON"},
		}, true
	case "compact":
		return cmd.Name, []completions.SlashArgumentCompletionValue{
			{Command: cmd.Name, Value: "preview", Description: "预览压缩摘要，不实际压缩"},
		}, true
	case "retry":
		return cmd.Name, []completions.SlashArgumentCompletionValue{
			{Command: cmd.Name, Value: "edit", Description: "先编辑上一条消息再重试"},
		}, true
	}
	agentModel, ok := m.currentModel()
	if !ok || !agentModel.CatwalkCfg.CanReason() {
		return "", nil, false
	}
	levels := agentModel.CatwalkCfg.ReasoningEffortLevels()
	if len(levels) > 0 {
		current := cmp.Or(agentModel.ModelCfg.ReasoningEffort, agentModel.CatwalkCfg.Reasoning.DefaultEffortLevel)
		values := make([]completions.SlashArgumentCompletionValue, 0, len(levels))
		for _, level := range levels {
			values = append(values, completions.SlashArgumentCompletionValue{
				Command: cmd.Name,
				Value:   level,
				Current: strings.EqualFold(level, current),
			})
		}
		return cmd.Name, values, true
	}
	on := agentModel.ModelCfg.Think
	return cmd.Name, []completions.SlashArgumentCompletionValue{
		{Command: cmd.Name, Value: "on", Description: "开启深度思考", Current: on},
		{Command: cmd.Name, Value: "off", Description: "关闭深度思考", Current: !on},
	}, true
}

// autoCompactArgumentValues lists the keyword values /autocompact accepts,
// marking the policy that is currently in effect.
func (m *UI) autoCompactArgumentValues(cmdName string) []completions.SlashArgumentCompletionValue {
	disabled, threshold := autoSummarizeOptions(m.com.Config())
	values := []completions.SlashArgumentCompletionValue{
		{Command: cmdName, Value: "on", Description: "开启自动压缩", Current: !disabled && threshold > 0},
		{Command: cmdName, Value: "off", Description: "关闭自动压缩", Current: disabled},
		{Command: cmdName, Value: "default", Description: "恢复默认触发阈值", Current: !disabled && threshold == 0},
	}
	thresholds := []int{50, 70, 80, 90}
	if threshold > 0 && !slices.Contains(thresholds, threshold) {
		thresholds = append(thresholds, threshold)
	}
	slices.Sort(thresholds)
	for _, pct := range thresholds {
		value := strconv.Itoa(pct) + "%"
		values = append(values, completions.SlashArgumentCompletionValue{
			Command:     cmdName,
			Value:       value,
			Description: "上下文使用达到 " + value + " 时触发压缩",
			Current:     !disabled && threshold == pct,
		})
	}
	return values
}

// tryStartSlashArguments switches an open command popup into argument mode
// once the cursor moves past the command name and whitespace. It returns
// true when the popup was switched (or is now showing argument values).
func (m *UI) tryStartSlashArguments(start, end, cursor int) bool {
	if m.completionsTrigger != '/' {
		return false
	}
	value := m.textarea.Value()
	if start < 0 || start >= len(value) || value[start] != '/' || end <= start+1 || cursor <= end {
		return false
	}
	if strings.TrimSpace(value[:start]) != "" || strings.TrimSpace(value[cursor:]) != "" {
		return false
	}
	name := value[start+1 : end]
	cmdName, values, ok := m.slashArgumentSuggestions(name)
	if !ok || len(values) == 0 {
		return false
	}
	argsStart := end
	for argsStart < cursor && unicode.IsSpace(rune(value[argsStart])) {
		argsStart++
	}
	argsQuery := value[argsStart:cursor]
	if strings.IndexFunc(argsQuery, unicode.IsSpace) >= 0 {
		return false
	}
	m.startSlashArguments(start, argsStart, cmdName, values, argsQuery)
	return true
}

func (m *UI) startSlashArguments(start, argsStart int, cmdName string, values []completions.SlashArgumentCompletionValue, argsQuery string) {
	m.completionsOpen = true
	m.completionsTrigger = '/'
	m.completionsStartIndex = start
	m.completionsArgCommand = cmdName
	m.completionsArgStart = argsStart
	m.completionsQuery = argsQuery
	m.completions.SetSlashArguments(cmdName, values)
	if argsQuery != "" {
		m.completions.Filter(argsQuery)
	}
}

// syncSlashArgumentsToCursor keeps the argument card filtered by the current
// argument prefix and closes it when the cursor leaves that argument.
func (m *UI) syncSlashArgumentsToCursor() {
	value := m.textarea.Value()
	cursor := m.textareaCursorOffset()
	start := m.completionsStartIndex
	argsStart := m.completionsArgStart
	cmdName := m.completionsArgCommand
	if start < 0 || start >= len(value) || value[start] != '/' ||
		argsStart < start || argsStart > len(value) || cursor < argsStart || cursor > len(value) {
		m.closeCompletions()
		return
	}
	if strings.TrimSpace(value[:start]) != "" || strings.TrimSpace(value[cursor:]) != "" {
		m.closeCompletions()
		return
	}
	prefix := value[start:argsStart]
	if len(prefix) < 2 {
		m.closeCompletions()
		return
	}
	relWs := strings.IndexFunc(prefix[1:], unicode.IsSpace)
	if relWs <= 0 {
		m.closeCompletions()
		return
	}
	name := prefix[1 : 1+relWs]
	if strings.TrimSpace(prefix[1+relWs:]) != "" {
		m.closeCompletions()
		return
	}
	cmd, ok := findSlashCommand(name)
	if !ok || cmd.Name != cmdName {
		m.closeCompletions()
		return
	}
	argsQuery := value[argsStart:cursor]
	if strings.IndexFunc(argsQuery, unicode.IsSpace) >= 0 {
		m.closeCompletions()
		return
	}
	m.completionsQuery = argsQuery
	m.completions.Filter(argsQuery)
}

// insertSlashArgumentCompletion replaces the current argument prefix with
// value and a trailing space, keeping the popup open state to the caller.
func (m *UI) insertSlashArgumentCompletion(value string) tea.Cmd {
	if value == "" {
		return nil
	}
	start := m.completionsArgStart
	cursor := m.textareaCursorOffset()
	text := m.textarea.Value()
	if start < 0 || start > cursor || cursor > len(text) {
		return nil
	}
	prevHeight := m.textarea.Height()
	m.textarea.SetValue(text[:start] + value + " " + text[cursor:])
	m.setTextareaCursorOffset(start + len(value) + 1)
	return m.handleTextareaHeightChange(prevHeight)
}

// executeSlashArgumentCompletion runs the command with value when the whole
// prompt is that command plus the argument; otherwise it inserts the value.
func (m *UI) executeSlashArgumentCompletion(value string) tea.Cmd {
	cmdName := m.completionsArgCommand
	if cmdName == "" {
		return m.insertSlashArgumentCompletion(value)
	}
	start := m.completionsStartIndex
	cursor := m.textareaCursorOffset()
	text := m.textarea.Value()
	if start < 0 || start >= len(text) || start > cursor || cursor > len(text) ||
		strings.TrimSpace(text[:start]) != "" || strings.TrimSpace(text[cursor:]) != "" {
		return m.insertSlashArgumentCompletion(value)
	}
	return m.executeSlashPrompt("/" + cmdName + " " + value)
}
