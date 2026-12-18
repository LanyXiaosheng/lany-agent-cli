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
	require.Equal(t, 68, width, "slash card width is fixed")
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
	require.True(t, strings.HasPrefix(stripped[0], "╭─ 斜杠命令 ─"))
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
	require.Contains(t, ansi.Strip(c.Render()), "│   技能 ─", "later sections align the label and trail a rule")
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
	require.Equal(t, maxSlashRows+slashCardChrome, height, "card caps at 12 lines including chrome")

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
	require.Contains(t, top, "╭─ /foo ")
	require.Contains(t, top, "1 项匹配 ─╮")
	stripped := ansi.Strip(c.Render())
	require.Contains(t, stripped, "技能")
	require.NotContains(t, stripped, "── 技能", "a first visible section heading uses no rule")
	require.Contains(t, stripped, "1 / 1")

	c.Filter("zzzzzz")
	require.Equal(t, "", c.Render())
	_, height = c.Size()
	require.Equal(t, 0, height)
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
