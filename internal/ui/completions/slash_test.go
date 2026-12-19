package completions

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/require"
)

func newSlashTestCompletions() *Completions {
	return New(lipgloss.NewStyle(), lipgloss.NewStyle(), lipgloss.NewStyle())
}

func slashTestValues() ([]SlashCommandCompletionValue, []SkillCompletionValue) {
	return []SlashCommandCompletionValue{
		{Name: "clear", Description: "Alpha"},
		{Name: "compact", ArgumentHint: "[说明]", Description: "Beta"},
	}, []SkillCompletionValue{
		{Name: "foo", Description: "Gamma"},
		{Name: "bar", Description: "Delta"},
	}
}

func TestSetSlashCompletionsGroupsCommandsBeforeSkills(t *testing.T) {
	t.Parallel()

	c := newSlashTestCompletions()
	commands, skills := slashTestValues()
	c.SetSlashCompletions(commands, skills)

	require.True(t, c.IsOpen())
	// Two section headings sit between/above the four selectable entries.
	require.Len(t, c.filtered, 6)
	require.Equal(t, "命令", c.filtered[0].(*sectionHeaderItem).Text())
	require.Equal(t, "/clear  Alpha", c.filtered[1].(*CompletionItem).Text())
	require.Equal(t, "/compact [说明]  Beta", c.filtered[2].(*CompletionItem).Text())
	require.Equal(t, "技能", c.filtered[3].(*sectionHeaderItem).Text())
	require.Equal(t, "/foo  Gamma", c.filtered[4].(*CompletionItem).Text())
	require.Equal(t, "/bar  Delta", c.filtered[5].(*CompletionItem).Text())

	require.Equal(t, 1, c.list.Selected(), "the first selectable item skips the heading")
	width, height := c.Size()
	require.Equal(t, slashCardWidth, width, "slash card width is fixed")
	require.Equal(t, 9, height, "6 content rows plus border and footer chrome")

	rendered := ansi.Strip(c.Render())
	require.True(t, strings.Contains(rendered, "斜杠命令"))
	require.True(t, strings.Contains(rendered, "2 命令 · 2 技能"))
	require.True(t, strings.Contains(rendered, "命令"))
	require.True(t, strings.Contains(rendered, "技能"))
	// Slash lists render top-down in slice order.
	require.Less(t, strings.Index(rendered, "命令"), strings.Index(rendered, "技能"))
	require.Less(t, strings.Index(rendered, "/clear"), strings.Index(rendered, "/foo"))
	require.Contains(t, rendered, "▌ /clear", "the selected row carries the accent bar")
	require.Contains(t, rendered, "↑↓ 选择 · Enter 插入 · Esc 关闭")
}

func TestSlashCompletionsFilterDropsEmptySections(t *testing.T) {
	t.Parallel()

	c := newSlashTestCompletions()
	commands, skills := slashTestValues()
	c.SetSlashCompletions(commands, skills)

	c.Filter("foo")
	require.Len(t, c.filtered, 2, "only the skill heading and matching skill remain")
	require.Equal(t, "技能", c.filtered[0].(*sectionHeaderItem).Text())
	require.Equal(t, "/foo  Gamma", c.filtered[1].(*CompletionItem).Text())
	require.Equal(t, 1, c.list.Selected())

	c.Filter("compact")
	require.Len(t, c.filtered, 2)
	require.Equal(t, "命令", c.filtered[0].(*sectionHeaderItem).Text())
	require.Equal(t, "/compact [说明]  Beta", c.filtered[1].(*CompletionItem).Text())
	require.Equal(t, 1, c.list.Selected())

	c.Filter("zzzzzz")
	require.Empty(t, c.filtered)
	require.False(t, c.HasItems())
}

// Filtering down to no matches and then back to a matching query must show
// the matching rows again instead of an empty card.
func TestSlashCompletionsRefilterAfterEmptyShowsRows(t *testing.T) {
	t.Parallel()

	c := newSlashTestCompletions()
	commands, skills := slashTestValues()
	c.SetSlashCompletions(commands, skills)

	c.Filter("zzzzzz")
	require.Empty(t, c.filtered)
	require.NotContains(t, ansi.Strip(c.Render()), "Alpha")

	c.Filter("clear")
	require.NotEmpty(t, c.filtered)
	require.Contains(t, ansi.Strip(c.Render()), "Alpha", "the matched row must render, not just the header")

	c.Filter("zzzzzz")
	c.Filter("foo")
	require.Contains(t, ansi.Strip(c.Render()), "Gamma")
}

func TestSlashCompletionNavigationSkipsHeadings(t *testing.T) {
	t.Parallel()

	c := newSlashTestCompletions()
	commands, skills := slashTestValues()
	c.SetSlashCompletions(commands, skills)

	// Order: [命令 header, clear, compact, 技能 header, foo, bar], selected=1.
	require.Equal(t, 1, c.list.Selected())

	c.selectNext()
	require.Equal(t, 2, c.list.Selected())
	c.selectNext()
	require.Equal(t, 4, c.list.Selected(), "navigating down crosses the skills heading")
	c.selectNext()
	require.Equal(t, 5, c.list.Selected())
	c.selectNext()
	require.Equal(t, 1, c.list.Selected(), "wrapping to the start skips headings")

	c.selectPrev()
	require.Equal(t, 5, c.list.Selected(), "wrapping to the end lands on the last item")
	c.selectPrev()
	require.Equal(t, 4, c.list.Selected())
	c.selectPrev()
	require.Equal(t, 2, c.list.Selected(), "navigating up crosses back over the skills heading")
}

func TestSlashCompletionSelectionEmitsCommandValue(t *testing.T) {
	t.Parallel()

	c := newSlashTestCompletions()
	commands, skills := slashTestValues()
	c.SetSlashCompletions(commands, skills)

	msg, handled := c.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	require.True(t, handled)
	require.False(t, c.IsOpen(), "selecting closes the popup by default")
	selection, ok := msg.(SelectionMsg[SlashCommandCompletionValue])
	require.True(t, ok, "got %T", msg)
	require.Equal(t, "clear", selection.Value.Name)
	require.False(t, selection.KeepOpen)
}

func TestSlashCompletionEnterOnEmptyClosesAndFallsThrough(t *testing.T) {
	t.Parallel()

	c := newSlashTestCompletions()
	commands, skills := slashTestValues()
	c.SetSlashCompletions(commands, skills)
	c.Filter("zzzzzz")

	msg, handled := c.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	require.False(t, handled, "an empty result list must not swallow enter")
	require.Nil(t, msg)
	require.False(t, c.IsOpen())
}

func renderSlashLines(t *testing.T, c *Completions) []string {
	t.Helper()
	out := c.Render()
	lines := strings.Split(out, "\n")
	require.NotEmpty(t, lines)
	for i, line := range lines {
		require.Equalf(t, slashCardWidth, ansi.StringWidth(line), "line %d width: %q", i, ansi.Strip(line))
	}
	return lines
}

func TestSlashCardLayoutAlignmentAndChrome(t *testing.T) {
	t.Parallel()

	c := newSlashTestCompletions()
	c.SetSlashCompletions(
		[]SlashCommandCompletionValue{
			{Name: "clear", Description: "新建会话，清空当前对话"},
			{Name: "compact", ArgumentHint: "[说明]", Description: "压缩当前会话上下文"},
			{Name: "dbs-agent-migration", Description: "一个特别长的描述，用来确认描述列会被正确截断而不撑破卡片边框"},
		},
		[]SkillCompletionValue{
			{Name: "dbs", Description: "商业工具箱（主入口）"},
		},
	)

	lines := renderSlashLines(t, c)
	stripped := make([]string, len(lines))
	for i, line := range lines {
		stripped[i] = ansi.Strip(line)
	}
	require.True(t, strings.HasPrefix(stripped[0], "╭─ ◆ 斜杠命令 ─"))
	require.True(t, strings.HasSuffix(stripped[0], "─╮"))
	require.True(t, strings.HasPrefix(stripped[len(stripped)-1], "╰"))
	require.True(t, strings.HasSuffix(stripped[len(stripped)-1], "╯"))
	for _, line := range stripped[1 : len(stripped)-1] {
		require.True(t, strings.HasPrefix(line, "│"), line)
		require.True(t, strings.HasSuffix(line, "│"), line)
	}

	descColumn := func(desc string) int {
		for _, line := range lines {
			if idx := strings.Index(line, desc); idx >= 0 {
				return ansi.StringWidth(line[:idx])
			}
		}
		t.Fatalf("description %q not found", desc)
		return 0
	}
	col1 := descColumn("新建会话，清空当前对话")
	col2 := descColumn("压缩当前会话上下文")
	require.Equal(t, col1, col2, "descriptions start in the same column")
	require.Contains(t, ansi.Strip(c.Render()), "│   ◇ 技能 ─", "later sections align the label and trail a rule")
}

func TestSlashCardCapsHeightAndShowsOverflow(t *testing.T) {
	t.Parallel()

	commands := make([]SlashCommandCompletionValue, 20)
	for i := range commands {
		commands[i] = SlashCommandCompletionValue{
			Name:        "cmd" + string(rune('a'+i%26)),
			Description: "描述",
		}
	}
	skills := make([]SkillCompletionValue, 10)
	for i := range skills {
		skills[i] = SkillCompletionValue{
			Name:        "skill" + string(rune('a'+i%26)),
			Description: "技能描述",
		}
	}

	c := newSlashTestCompletions()
	c.SetSlashCompletions(commands, skills)

	width, height := c.Size()
	require.Equal(t, slashCardWidth, width)
	require.Equal(t, maxSlashRows+slashCardChrome, height, "card caps at 13 lines including chrome")

	lines := renderSlashLines(t, c)
	require.Len(t, lines, maxSlashRows+slashCardChrome)
	rendered := ansi.Strip(c.Render())
	require.Contains(t, rendered, "20 命令 · 10 技能")
	require.Contains(t, rendered, "↓ 还有", "hidden entries show a scroll hint")

	// Jumping to the last entry scrolls to the bottom and flips the hint up.
	c.selectPrev()
	rendered = ansi.Strip(c.Render())
	require.Contains(t, rendered, "↑ 还有", "scrolled-to-bottom shows entries above")
	require.NotContains(t, rendered, "↓ 还有")
}

func TestSlashCardFilterHeaderAndEmptyState(t *testing.T) {
	t.Parallel()

	c := newSlashTestCompletions()
	commands, skills := slashTestValues()
	c.SetSlashCompletions(commands, skills)

	c.Filter("foo")
	width, height := c.Size()
	require.Equal(t, slashCardWidth, width)
	require.Equal(t, 5, height, "skill heading and one match plus chrome")

	lines := renderSlashLines(t, c)
	top := ansi.Strip(lines[0])
	require.Contains(t, top, "╭─ ◆ /foo ")
	require.Contains(t, top, "1 项匹配 · 1 技能 ─╮")
	stripped := ansi.Strip(c.Render())
	require.Contains(t, stripped, "技能")
	require.Contains(t, stripped, "技能 ─", "every visible section heading trails a rule")
	require.Contains(t, stripped, "1 / 1")

	c.Filter("zzzzzz")
	require.True(t, c.HasDisplay(), "an empty-result slash card still explains how to proceed")
	require.False(t, c.HasItems())
	width, height = c.Size()
	require.Equal(t, slashCardWidth, width)
	require.Equal(t, 1+slashCardChrome, height)
	empty := renderSlashLines(t, c)
	require.Len(t, empty, 4)
	emptyText := ansi.Strip(c.Render())
	require.Contains(t, emptyText, "没有匹配的命令或技能 · Enter 直接发送")
	require.Contains(t, emptyText, "Enter 发送 · Esc 关闭")
	require.Contains(t, ansi.Strip(empty[0]), "0 项匹配")
}

func TestSlashCompletionExactMatchExecutesAndTabInserts(t *testing.T) {
	t.Parallel()

	c := newSlashTestCompletions()
	commands := []SlashCommandCompletionValue{
		{Name: "clear", Aliases: []string{"new", "reset"}, Description: "新建会话"},
		{Name: "compact", Description: "压缩上下文"},
	}
	skills := []SkillCompletionValue{
		{Name: "dbs", Description: "商业工具箱"},
	}
	c.SetSlashCompletions(commands, skills)

	// Typing an exact command name arms execution with Enter.
	c.Filter("clear")
	require.Contains(t, ansi.Strip(c.Render()), "Enter 执行")
	require.Contains(t, ansi.Strip(c.Render()), "Tab 插入")
	msg, handled := c.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	require.True(t, handled)
	selection, ok := msg.(SelectionMsg[SlashCommandCompletionValue])
	require.True(t, ok, "got %T", msg)
	require.Equal(t, "clear", selection.Value.Name)
	require.True(t, selection.Execute, "exact match should execute")
	require.False(t, selection.KeepOpen)

	// Aliases are searchable and exact alias matches execute too.
	c.SetSlashCompletions(commands, skills)
	c.Filter("new")
	rendered := ansi.Strip(c.Render())
	require.Contains(t, rendered, "/clear")
	msg, handled = c.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	require.True(t, handled)
	selection, ok = msg.(SelectionMsg[SlashCommandCompletionValue])
	require.True(t, ok, "got %T", msg)
	require.Equal(t, "clear", selection.Value.Name)
	require.True(t, selection.Execute, "exact alias match should execute")
	require.Equal(t, "别名 /new /reset", c.slashFooterMeta())

	// A single alias fits in the footer alongside the scroll status.
	c.SetSlashCompletions([]SlashCommandCompletionValue{
		{Name: "clear", Aliases: []string{"new"}, Description: "新建会话"},
	}, skills)
	c.Filter("new")
	require.Contains(t, ansi.Strip(c.Render()), "别名 /new")

	// Tab inserts without executing, even when the name matches exactly.
	c.SetSlashCompletions(commands, skills)
	c.Filter("dbs")
	require.Contains(t, ansi.Strip(c.Render()), "Enter 执行")
	msg, handled = c.Update(tea.KeyPressMsg{Code: tea.KeyTab})
	require.True(t, handled)
	skillSelection, ok := msg.(SelectionMsg[SkillCompletionValue])
	require.True(t, ok, "got %T", msg)
	require.Equal(t, "dbs", skillSelection.Value.Name)
	require.False(t, skillSelection.Execute, "tab must insert, not execute")

	// A prefix query that is not an exact match inserts with Enter.
	c.SetSlashCompletions(commands, skills)
	c.Filter("com")
	require.Contains(t, ansi.Strip(c.Render()), "Enter 插入")
	msg, handled = c.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	require.True(t, handled)
	selection, ok = msg.(SelectionMsg[SlashCommandCompletionValue])
	require.True(t, ok, "got %T", msg)
	require.False(t, selection.Execute)
}

func TestSlashCardResponsiveBoundsAndLongNames(t *testing.T) {
	t.Parallel()

	c := newSlashTestCompletions()
	c.SetSlashCompletions(
		[]SlashCommandCompletionValue{
			{Name: "clear", Description: "新建会话，清空当前对话"},
			{Name: "dbs-chatroom-austrian", Description: "奥地利学派三人对话"},
		},
		[]SkillCompletionValue{
			{Name: "dbs", Description: "商业工具箱（主入口）"},
		},
	)

	longName := "dbs-chatroom-austrian"
	rendered := ansi.Strip(c.Render())
	require.Contains(t, rendered, longName, "long names widen the name column instead of truncating")
	descOffset := func(rendered, desc string) int {
		for _, line := range strings.Split(rendered, "\n") {
			if idx := strings.Index(line, desc); idx >= 0 {
				return ansi.StringWidth(line[:idx])
			}
		}
		t.Fatalf("description %q not found", desc)
		return 0
	}
	require.Equal(t, descOffset(rendered, "新建会话，清空当前对话"), descOffset(rendered, "奥地利学派三人对话"))

	// The card clamps to the available screen width and height.
	c.SetBounds(40, 6)
	width, height := c.Size()
	require.Equal(t, 40, width)
	require.Equal(t, 3+slashCardChrome, height, "max height counts chrome")
	lines := renderSlashLinesAt(t, c, 40)
	require.Len(t, lines, 3+slashCardChrome)
	for i, line := range lines {
		require.Equalf(t, 40, ansi.StringWidth(line), "line %d width: %q", i, ansi.Strip(line))
	}
	// At a narrow width descriptions are dropped rather than crushing names.
	c.SetBounds(30, 6)
	require.Equal(t, 30, func() int { w, _ := c.Size(); return w }())
	narrow := ansi.Strip(c.Render())
	require.Contains(t, narrow, "/clear")
	require.NotContains(t, narrow, "新建会话", "descriptions hide when there is no room")
}

func TestSlashCompletionPageAndMouseSelection(t *testing.T) {
	t.Parallel()

	commands := make([]SlashCommandCompletionValue, 20)
	for i := range commands {
		commands[i] = SlashCommandCompletionValue{
			Name:        "cmd" + string(rune('a'+i%26)),
			Description: "描述",
		}
	}
	c := newSlashTestCompletions()
	c.SetSlashCompletions(commands, nil)

	// PageDown advances by one visible page (height-1 rows).
	c.Update(tea.KeyPressMsg{Code: tea.KeyPgDown})
	require.Equal(t, 1+(maxSlashRows-1), c.list.Selected())

	c.Update(tea.KeyPressMsg{Code: tea.KeyHome})
	require.Equal(t, 1, c.list.Selected())

	c.Update(tea.KeyPressMsg{Code: tea.KeyEnd})
	require.Equal(t, len(commands), c.list.Selected())

	c.Update(tea.KeyPressMsg{Code: tea.KeyPgUp})
	require.Equal(t, len(commands)-(maxSlashRows-1), c.list.Selected())

	// Wheel moves selection and wraps at the ends.
	c.Update(tea.KeyPressMsg{Code: tea.KeyHome})
	require.Equal(t, 1, c.list.Selected())
	c.MoveSelection(1)
	require.Equal(t, 2, c.list.Selected())
	c.MoveSelection(-2)
	require.Equal(t, len(commands), c.list.Selected(), "moving up wraps to the last entry")
	c.MoveSelection(1)
	require.Equal(t, 1, c.list.Selected(), "moving down wraps to the first entry")

	// Clicking a visible row selects it; clicking a heading is ignored.
	clicked := newSlashTestCompletions()
	clicked.SetSlashCompletions(commands, nil)
	msg := clicked.ClickRow(0)
	require.Nil(t, msg, "the section heading row is not clickable")
	require.True(t, clicked.IsOpen())
	msg = clicked.ClickRow(1)
	selection, ok := msg.(SelectionMsg[SlashCommandCompletionValue])
	require.True(t, ok, "got %T", msg)
	first := clicked.allItems[0].(*CompletionItem).Value()
	require.Equal(t, first, selection.Value)
	require.False(t, selection.Execute)
}

func TestSlashSectionHeaderAlignsWithCardWidth(t *testing.T) {
	t.Parallel()

	base := lipgloss.NewStyle()
	c := New(base, base, base)
	c.SetSlashCompletions(
		[]SlashCommandCompletionValue{{Name: "clear", Description: "新建会话"}},
		[]SkillCompletionValue{{Name: "dbs", Description: "商业工具箱"}},
	)
	rendered := ansi.Strip(c.Render())
	lines := strings.Split(rendered, "\n")
	var commandHeader, skillHeader string
	for _, line := range lines {
		if strings.Contains(line, "│   ◆ 命令") {
			commandHeader = line
		}
		if strings.Contains(line, "│   ◇ 技能") {
			skillHeader = line
		}
	}
	require.NotEmpty(t, commandHeader)
	require.NotEmpty(t, skillHeader)
	require.Equal(t, ansi.StringWidth(commandHeader), ansi.StringWidth(skillHeader))
	trimmed := func(line string) string {
		return strings.TrimRight(strings.TrimSuffix(line, "│"), " ")
	}
	require.True(t, strings.HasSuffix(trimmed(commandHeader), "─"), "command header trails a rule")
	require.True(t, strings.HasSuffix(trimmed(skillHeader), "─"), "skill header trails a rule")
}

func TestHighlightSlashTextMarksMatchedBytes(t *testing.T) {
	t.Parallel()

	base := lipgloss.NewStyle()
	match := base.Bold(true).Underline(true)
	// "clear" at offset 1 with matched bytes for "ea".
	out := highlightSlashText("clear", 1, []int{3, 4}, base, match)
	stripped := ansi.Strip(out)
	require.Equal(t, "clear", stripped)
	require.NotEqual(t, base.Render("clear"), out)
	require.Contains(t, out, match.Render("ea"))
	require.Equal(t, base.Render("cl")+match.Render("ea")+base.Render("r"), out)
}

func renderSlashLinesAt(t *testing.T, c *Completions, width int) []string {
	t.Helper()
	lines := strings.Split(c.Render(), "\n")
	require.NotEmpty(t, lines)
	for i, line := range lines {
		require.Equalf(t, width, ansi.StringWidth(line), "line %d width: %q", i, ansi.Strip(line))
	}
	return lines
}

func TestSlashCardSetStylesRestylesExistingItems(t *testing.T) {
	t.Parallel()

	base := lipgloss.NewStyle()
	c := New(base, base, base)
	c.SetSlashStyles(SlashStyles{
		Card:        base.Background(lipgloss.Color("#000000")),
		Name:        base.Foreground(lipgloss.Color("#d00000")),
		Description: base.Foreground(lipgloss.Color("#777777")),
	})
	commands, skills := slashTestValues()
	c.SetSlashCompletions(commands, skills)
	before := c.Render()

	restyled := SlashStyles{
		Card:        base.Background(lipgloss.Color("#101010")),
		Name:        base.Foreground(lipgloss.Color("#00d000")),
		Description: base.Foreground(lipgloss.Color("#999999")),
	}
	c.SetSlashStyles(restyled)
	after := c.Render()
	require.NotEqual(t, before, after)

	fresh := New(base, base, base)
	fresh.SetSlashStyles(restyled)
	fresh.SetSlashCompletions(commands, skills)
	require.Equal(t, fresh.Render(), after)
}

func TestSlashArgumentsFilterCurrentAndExactAction(t *testing.T) {
	t.Parallel()

	c := newSlashTestCompletions()
	c.SetSlashArguments("effort", []SlashArgumentCompletionValue{
		{Command: "effort", Value: "low"},
		{Command: "effort", Value: "high", Current: true},
		{Command: "effort", Value: "xhigh", Description: "更深入"},
	})
	rendered := ansi.Strip(c.Render())
	require.Contains(t, rendered, "◆ /effort 参数")
	require.Contains(t, rendered, "3 个可选值")
	require.Contains(t, rendered, "◆ 可选值")
	require.Contains(t, rendered, "● 当前")
	require.Contains(t, rendered, "↵ 补全", "focused non-exact argument offers completion")
	width, height := c.Size()
	require.Equal(t, slashCardWidth, width)
	require.Equal(t, 3+1+slashCardChrome, height)

	c.Filter("lo")
	require.Contains(t, ansi.Strip(c.Render()), "1 项匹配")
	msg, handled := c.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	require.True(t, handled)
	selection, ok := msg.(SelectionMsg[SlashArgumentCompletionValue])
	require.True(t, ok, "got %T", msg)
	require.Equal(t, "low", selection.Value.Value)
	require.False(t, selection.Execute, "a prefix does not execute")
	require.False(t, c.IsOpen())

	c.SetSlashArguments("effort", []SlashArgumentCompletionValue{
		{Command: "effort", Value: "low"},
		{Command: "effort", Value: "high", Current: true},
	})
	c.Filter("high")
	exact := ansi.Strip(c.Render())
	require.Contains(t, exact, "Enter 执行")
	require.Contains(t, exact, "↵ 执行")
	msg, handled = c.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	require.True(t, handled)
	selection, ok = msg.(SelectionMsg[SlashArgumentCompletionValue])
	require.True(t, ok, "got %T", msg)
	require.Equal(t, "high", selection.Value.Value)
	require.True(t, selection.Execute, "an exact argument value executes")

	c.SetSlashArguments("effort", []SlashArgumentCompletionValue{{Command: "effort", Value: "high"}})
	c.Filter("high")
	msg, handled = c.Update(tea.KeyPressMsg{Code: tea.KeyTab})
	require.True(t, handled)
	selection, ok = msg.(SelectionMsg[SlashArgumentCompletionValue])
	require.True(t, ok, "got %T", msg)
	require.False(t, selection.Execute, "tab inserts without executing")
}

func TestSlashRecentGroupShownAndHiddenWhenFiltering(t *testing.T) {
	t.Parallel()

	c := newSlashTestCompletions()
	c.SetSlashCompletionsWithRecent(
		[]string{"compact", "dbs"},
		[]SlashCommandCompletionValue{
			{Name: "clear", Description: "Alpha"},
			{Name: "compact", ArgumentHint: "[说明]", Description: "Beta"},
		},
		[]SkillCompletionValue{
			{Name: "dbs", Description: "Gamma"},
			{Name: "foo", Description: "Delta"},
		},
	)

	rendered := ansi.Strip(c.Render())
	require.Contains(t, rendered, "↺ 最近")
	require.Less(t, strings.Index(rendered, "↺ 最近"), strings.Index(rendered, "◆ 命令"))
	require.Contains(t, rendered, "2 命令 · 2 技能", "header counts exclude recent clones")
	require.Equal(t, 1, c.list.Selected(), "first recent entry is selected")
	recent, ok := c.filtered[1].(*CompletionItem)
	require.True(t, ok)
	require.Equal(t, slashSectionRecent, recent.section)
	require.Equal(t, "compact", recent.Value().(SlashCommandCompletionValue).Name)

	// Non-empty queries search the base list only, so the group disappears.
	c.Filter("dbs")
	filtered := ansi.Strip(c.Render())
	require.NotContains(t, filtered, "↺ 最近")
	require.Contains(t, filtered, "/dbs")
	require.Equal(t, 1, c.list.Selected())
	require.Equal(t, slashSectionSkills, c.filtered[1].(*CompletionItem).section)

	c.Filter("")
	require.Contains(t, ansi.Strip(c.Render()), "↺ 最近")

	c.SetSlashRecent([]string{"clear"})
	rerendered := ansi.Strip(c.Render())
	require.Contains(t, rerendered, "↺ 最近")
	require.Equal(t, "clear", c.filtered[1].(*CompletionItem).Value().(SlashCommandCompletionValue).Name)

	// Updating recent names does not disturb an open argument card.
	c.SetSlashArguments("effort", []SlashArgumentCompletionValue{{Command: "effort", Value: "high"}})
	c.SetSlashRecent([]string{"clear"})
	args := ansi.Strip(c.Render())
	require.Contains(t, args, "◆ /effort 参数")
	require.NotContains(t, args, "↺ 最近")
}

func TestSlashSectionJumpAndFooterHint(t *testing.T) {
	t.Parallel()

	c := newSlashTestCompletions()
	c.SetSlashCompletions(
		[]SlashCommandCompletionValue{
			{Name: "clear", Description: "Alpha"},
			{Name: "compact", Description: "Beta"},
		},
		[]SkillCompletionValue{
			{Name: "dbs", Description: "Gamma"},
			{Name: "foo", Description: "Delta"},
		},
	)

	require.Equal(t, 1, c.list.Selected())
	require.Equal(t, "Alt+↓ 技能", c.slashFooterMeta())
	require.Contains(t, ansi.Strip(c.Render()), "Alt+↓ 技能")

	msg, handled := c.Update(tea.KeyPressMsg{Code: tea.KeyDown, Mod: tea.ModAlt})
	require.True(t, handled, "alt+down is consumed by the slash card")
	require.Nil(t, msg)
	require.Equal(t, 4, c.list.Selected(), "jumps to the first skill")
	require.Equal(t, "Alt+↓ 命令", c.slashFooterMeta())

	_, handled = c.Update(tea.KeyPressMsg{Code: tea.KeyUp, Mod: tea.ModAlt})
	require.True(t, handled)
	require.Equal(t, 1, c.list.Selected(), "alt+up jumps back to the first command")
}

func TestSlashFilterUsesPrefixAnchoredFuzzyMatching(t *testing.T) {
	t.Parallel()

	c := newSlashTestCompletions()
	c.SetSlashCompletions(
		[]SlashCommandCompletionValue{
			{Name: "clear", Aliases: []string{"new"}, Description: "clear"},
			{Name: "compact", Description: "compress"},
			{Name: "context", Description: "context"},
			{Name: "effort", Aliases: []string{"reasoning"}, Description: "推理强度"},
		},
		[]SkillCompletionValue{
			{Name: "dbs", Description: "商业工具箱"},
			{Name: "foo", Description: "foo skill"},
		},
	)

	// Names must match from their first character: "foo" only matches the foo
	// skill, never /effort through description or alias text.
	c.Filter("foo")
	filtered := c.filtered
	require.Len(t, filtered, 2)
	require.Equal(t, "foo", filtered[1].(*CompletionItem).Value().(SkillCompletionValue).Name)

	// Descriptions are never searched.
	c.Filter("推理")
	require.Empty(t, c.filtered)

	// Plain prefixes match command and skill names.
	c.Filter("eff")
	require.Len(t, c.filtered, 2)
	require.Equal(t, "effort", c.filtered[1].(*CompletionItem).Value().(SlashCommandCompletionValue).Name)

	// Anchored fuzzy subsequences starting at name[0] still match ("efrt" -> effort).
	c.Filter("efrt")
	require.Len(t, c.filtered, 2)
	effort := c.filtered[1].(*CompletionItem)
	require.Equal(t, "effort", effort.Value().(SlashCommandCompletionValue).Name)
	require.Equal(t, []int{1, 2, 5, 6}, effort.match.MatchedIndexes,
		"matched byte indexes point at the displayed /effort name")

	// A substring that is not a prefix still needs the edit-distance typo
	// fallback: "ort" is three edits from every name, so it matches nothing;
	// "lear" is one edit from "clear" and is offered as a typo suggestion.
	c.Filter("ort")
	require.Empty(t, c.filtered)
	c.Filter("lear")
	require.Len(t, c.filtered, 2)
	require.Equal(t, "clear", c.filtered[1].(*CompletionItem).Value().(SlashCommandCompletionValue).Name)

	// Aliases also require a match from their first character.
	c.Filter("reas")
	require.Len(t, c.filtered, 2)
	require.Equal(t, "effort", c.filtered[1].(*CompletionItem).Value().(SlashCommandCompletionValue).Name)
	c.Filter("son")
	require.Empty(t, c.filtered)

	// Argument values use the same anchored prefix matching.
	c.SetSlashArguments("effort", []SlashArgumentCompletionValue{
		{Command: "effort", Value: "low"},
		{Command: "effort", Value: "high"},
		{Command: "effort", Value: "xhigh"},
	})
	c.Filter("low")
	require.Len(t, c.filtered, 2)
	c.Filter("high")
	require.Len(t, c.filtered, 2, "heading plus high; xhigh does not start with h")
	c.Filter("xh")
	require.Len(t, c.filtered, 2)
	c.Filter("ow")
	require.Empty(t, c.filtered)
}

func TestSlashCompletionsTypoFallback(t *testing.T) {
	t.Parallel()

	c := newSlashTestCompletions()
	c.SetSlashCompletions([]SlashCommandCompletionValue{
		{Name: "model", Description: "Choose model"},
		{Name: "export", Description: "Export session"},
		{Name: "history", Description: "Show history"},
		{Name: "effort", Description: "Reasoning effort"},
	}, nil)

	// The misspellings are the test input, not typos to fix.
	cases := map[string]string{
		"modle":   "/model", //nolint:misspell // Misspelled on purpose.
		"expro":   "/export",
		"histroy": "/history",
	}
	for query, want := range cases {
		c.Filter(query)
		require.NotEmpty(t, c.filtered, "query %q should fall back to a suggestion", query)
		var names []string
		for _, it := range c.filtered {
			if ci, ok := it.(*CompletionItem); ok {
				names = append(names, ci.slash.name)
			}
		}
		require.Contains(t, names, want, "query %q", query)
	}

	c.Filter("qqqqqq")
	require.Empty(t, c.filtered, "gibberish must not match anything")
}

func TestDamerauLevenshtein(t *testing.T) {
	t.Parallel()
	// The misspellings below are the function's input, not typos to fix.
	require.Equal(t, 1, damerauLevenshtein("model", "modle")) //nolint:misspell // Misspelled on purpose.
	require.Equal(t, 1, damerauLevenshtein("history", "histroy"))
	require.Equal(t, 2, damerauLevenshtein("export", "expro"))
	require.Equal(t, 0, damerauLevenshtein("same", "same"))
	require.Equal(t, 4, damerauLevenshtein("", "abcd"))
}

func TestWithBackgroundAppliesColor(t *testing.T) {
	t.Parallel()

	// lipgloss reports an unset background as NoColor rather than nil, so
	// the helper has to look at the color value, not just the interface.
	bg := lipgloss.Color("#123456")
	plain := lipgloss.NewStyle().Foreground(lipgloss.Color("#ffffff"))
	got := withBackground(plain, bg)
	_, isNoColor := got.GetBackground().(lipgloss.NoColor)
	require.False(t, isNoColor, "withBackground must apply the background")

	// A style that already sets a background keeps its own.
	own := lipgloss.NewStyle().Background(lipgloss.Color("#abcdef"))
	kept := withBackground(own, bg)
	require.Equal(t, own.GetBackground(), kept.GetBackground())

	// NoColor means "no background", so nothing is applied.
	noBg := withBackground(plain, lipgloss.NoColor{})
	_, isNoColor = noBg.GetBackground().(lipgloss.NoColor)
	require.True(t, isNoColor, "NoColor must not be applied as a background")
}
