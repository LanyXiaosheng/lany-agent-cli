package completions

import (
	"fmt"
	"image/color"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/crush/internal/ui/list"
	"github.com/charmbracelet/x/ansi"
)

const (
	slashNameColumn = 20
	slashColumnGap  = 2
)

// SlashStyles holds the theme styles used by the slash command card.
type SlashStyles struct {
	Card        lipgloss.Style
	Border      lipgloss.Style
	Title       lipgloss.Style
	TitleInfo   lipgloss.Style
	Section     lipgloss.Style
	Divider     lipgloss.Style
	Name        lipgloss.Style
	Hint        lipgloss.Style
	Description lipgloss.Style
	Accent      lipgloss.Style
	SelectedRow lipgloss.Style
	FooterKey   lipgloss.Style
	FooterDesc  lipgloss.Style
}

// slashItem carries structured data for one slash command or skill row.
type slashItem struct {
	name        string
	hint        string
	description string
	styles      SlashStyles
}

func withBackground(style lipgloss.Style, bg color.Color) lipgloss.Style {
	if bg == nil {
		return style
	}
	return style.Background(bg)
}

func truncateTo(s string, width int) string {
	if width <= 0 {
		return ""
	}
	if ansi.StringWidth(s) <= width {
		return s
	}
	return ansi.Truncate(s, width, "…")
}

func fitStyledWidth(s string, width int, pad lipgloss.Style) string {
	if width <= 0 {
		return ""
	}
	w := ansi.StringWidth(s)
	if w > width {
		return ansi.Truncate(s, width, "…")
	}
	if w < width {
		return s + pad.Render(strings.Repeat(" ", width-w))
	}
	return s
}

// renderSlashItem renders one slash command or skill row at the width of
// the card interior.
func renderSlashItem(sl *slashItem, focused bool, width int) string {
	if width <= 0 {
		return ""
	}

	ss := sl.styles
	cardBg := ss.Card.GetBackground()
	rowBg := cardBg
	if focused {
		if selectedBg := ss.SelectedRow.GetBackground(); selectedBg != nil {
			rowBg = selectedBg
		}
	}

	rowPad := withBackground(lipgloss.NewStyle(), rowBg)
	nameStyle := withBackground(ss.Name, rowBg)
	hintStyle := withBackground(ss.Hint, rowBg)
	descStyle := withBackground(ss.Description, rowBg)
	accentStyle := withBackground(ss.Accent, rowBg)

	if width < 4 {
		return rowPad.Render(strings.Repeat(" ", width))
	}

	textWidth := width - 4 // Left/right padding and the gutter.
	nameCol := min(slashNameColumn, textWidth)
	gap := min(slashColumnGap, max(0, textWidth-nameCol))
	descCol := max(0, textWidth-nameCol-gap)

	gutter := rowPad.Render("  ")
	if focused {
		gutter = accentStyle.Render("▌") + rowPad.Render(" ")
	}

	name := truncateTo(sl.name, nameCol)
	nameW := ansi.StringWidth(name)
	hint := ""
	if sl.hint != "" && nameCol-nameW-1 > 0 {
		hint = truncateTo(sl.hint, nameCol-nameW-1)
		if hint != "" {
			nameW += 1 + ansi.StringWidth(hint)
		}
	}

	cell := nameStyle.Render(name)
	if hint != "" {
		cell += rowPad.Render(" ") + hintStyle.Render(hint)
	}
	if pad := nameCol - nameW; pad > 0 {
		cell += rowPad.Render(strings.Repeat(" ", pad))
	}
	if gap > 0 {
		cell += rowPad.Render(strings.Repeat(" ", gap))
	}

	desc := ""
	if descCol > 0 {
		desc = truncateTo(sl.description, descCol)
	}
	descW := ansi.StringWidth(desc)
	cell += descStyle.Render(desc)
	if pad := descCol - descW; pad > 0 {
		cell += rowPad.Render(strings.Repeat(" ", pad))
	}

	return rowPad.Render(" ") + gutter + cell + rowPad.Render(" ")
}

// renderSlashSectionHeader renders a section label aligned with the
// completion names. Later sections trail a faint rule to the right edge
// without shifting the label column.
func renderSlashSectionHeader(title string, withRule bool, ss SlashStyles, width int) string {
	if width <= 0 {
		return ""
	}

	bg := ss.Card.GetBackground()
	rowPad := withBackground(lipgloss.NewStyle(), bg)
	sectionStyle := withBackground(ss.Section, bg)
	dividerStyle := withBackground(ss.Divider, bg)

	if width < 4 {
		return rowPad.Render(strings.Repeat(" ", width))
	}

	textWidth := width - 4
	label := truncateTo(title, textWidth)
	labelWidth := ansi.StringWidth(label)
	body := sectionStyle.Render(label)

	if withRule {
		if ruleWidth := textWidth - labelWidth - 1; ruleWidth > 0 {
			body += rowPad.Render(" ") + dividerStyle.Render(strings.Repeat("─", ruleWidth))
		} else {
			body += rowPad.Render(strings.Repeat(" ", max(0, textWidth-labelWidth)))
		}
	} else {
		body += rowPad.Render(strings.Repeat(" ", max(0, textWidth-labelWidth)))
	}

	return rowPad.Render(" ") + rowPad.Render("  ") + body + rowPad.Render(" ")
}

// renderSlashCard wraps the visible slash list rows in the rounded card
// frame with its title bar, footer hints, and scroll indicator.
func (c *Completions) renderSlashCard() string {
	width := c.width
	if width <= 0 {
		width = slashCardWidth
	}
	inner := width - 2

	bg := c.slashStyles.Card.GetBackground()
	border := withBackground(c.slashStyles.Border, bg)
	cardPad := withBackground(c.slashStyles.Card, bg)

	lines := make([]string, 0, c.height+slashCardChrome)
	lines = append(lines, c.renderSlashTop(width, bg))

	for _, line := range strings.Split(c.list.List.Render(), "\n") {
		line = fitStyledWidth(line, inner, cardPad)
		lines = append(lines, border.Render("│")+line+border.Render("│"))
	}

	footer := c.renderSlashFooter(inner)
	lines = append(lines, border.Render("│")+footer+border.Render("│"))
	lines = append(lines, border.Render("╰"+strings.Repeat("─", inner)+"╯"))
	return strings.Join(lines, "\n")
}

// renderSlashTop draws the top border with the title and right-hand summary.
func (c *Completions) renderSlashTop(width int, bg color.Color) string {
	inner := max(0, width-2)
	title, info := c.slashHeader()
	title = strings.TrimSpace(title)

	border := withBackground(c.slashStyles.Border, bg)
	titleStyle := withBackground(c.slashStyles.Title, bg)
	infoStyle := withBackground(c.slashStyles.TitleInfo, bg)

	if info != "" && inner >= 9 {
		// Keep one rule cell between title and info: "─ " + title + " "
		// + rule + " " + info + " ─".
		avail := inner - 7
		title = truncateTo(title, avail)
		rem := avail - ansi.StringWidth(title)
		info = truncateTo(info, rem)
		if info != "" {
			dashes := inner - 6 - ansi.StringWidth(title) - ansi.StringWidth(info)
			return border.Render("╭─ ") +
				titleStyle.Render(title) +
				border.Render(" ") +
				border.Render(strings.Repeat("─", max(1, dashes))) +
				border.Render(" ") +
				infoStyle.Render(info) +
				border.Render(" ─╮")
		}
	}

	title = truncateTo(title, max(0, inner-5))
	dashes := max(0, inner-5-ansi.StringWidth(title))
	return border.Render("╭─ ") +
		titleStyle.Render(title) +
		border.Render(" ") +
		border.Render(strings.Repeat("─", dashes)) +
		border.Render(" ─╮")
}

func (c *Completions) slashHeader() (title, info string) {
	if c.query != "" {
		return "/" + c.query, fmt.Sprintf("%d 项匹配", countSelectable(c.filtered))
	}

	counts := make(map[string]int)
	for _, item := range c.allItems {
		if ci, ok := item.(*CompletionItem); ok {
			counts[ci.section]++
		}
	}

	parts := make([]string, 0, 2)
	if n := counts[slashSectionCommands]; n > 0 {
		parts = append(parts, fmt.Sprintf("%d 命令", n))
	}
	if n := counts[slashSectionSkills]; n > 0 {
		parts = append(parts, fmt.Sprintf("%d 技能", n))
	}
	return "斜杠命令", strings.Join(parts, " · ")
}

func countSelectable(items []list.FilterableItem) int {
	n := 0
	for _, item := range items {
		if _, ok := item.(*CompletionItem); ok {
			n++
		}
	}
	return n
}

// renderSlashFooter renders the key hints on the left and scroll status on
// the right at the card interior width.
func (c *Completions) renderSlashFooter(inner int) string {
	bg := c.slashStyles.Card.GetBackground()
	padStyle := withBackground(lipgloss.NewStyle(), bg)
	keyStyle := withBackground(c.slashStyles.FooterKey, bg)
	descStyle := withBackground(c.slashStyles.FooterDesc, bg)
	sepStyle := withBackground(c.slashStyles.Divider, bg)

	left := keyStyle.Render("↑↓") + descStyle.Render(" 选择") +
		sepStyle.Render(" · ") + keyStyle.Render("Enter") + descStyle.Render(" 插入") +
		sepStyle.Render(" · ") + keyStyle.Render("Esc") + descStyle.Render(" 关闭")
	rightText := c.slashFooterStatus()
	right := ""
	if rightText != "" {
		right = descStyle.Render(rightText)
	}

	body := max(0, inner-2)
	leftW := ansi.StringWidth(left)
	rightW := ansi.StringWidth(right)
	if rightW > 0 && leftW+rightW+1 > body {
		right = ""
		rightW = 0
	}
	if leftW > body {
		left = ansi.Truncate(left, body, "…")
		leftW = ansi.StringWidth(left)
	}
	gap := max(0, body-leftW-rightW)
	content := left + padStyle.Render(strings.Repeat(" ", gap)) + right
	return padStyle.Render(" ") + content + padStyle.Render(" ")
}

func (c *Completions) slashFooterStatus() string {
	start, end := c.list.VisibleItemIndices()
	selected := c.list.Selected()
	before, after, total, pos := 0, 0, 0, 0
	for i, item := range c.filtered {
		if _, ok := item.(*CompletionItem); !ok {
			continue
		}
		total++
		if i == selected {
			pos = total
		}
		switch {
		case i < start:
			before++
		case i > end:
			after++
		}
	}

	switch {
	case before > 0 && after > 0:
		return fmt.Sprintf("↑ %d · ↓ %d", before, after)
	case after > 0:
		return fmt.Sprintf("↓ 还有 %d 项", after)
	case before > 0:
		return fmt.Sprintf("↑ 还有 %d 项", before)
	case total > 0:
		return fmt.Sprintf("%d / %d", max(pos, 1), total)
	default:
		return ""
	}
}
