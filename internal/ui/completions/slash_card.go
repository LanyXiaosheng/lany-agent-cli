package completions

import (
	"fmt"
	"image/color"
	"slices"
	"strings"
	"unicode/utf8"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/crush/internal/ui/list"
	"github.com/charmbracelet/x/ansi"
	"github.com/sahilm/fuzzy"
)

const (
	slashNameColumn       = 20
	slashColumnGap        = 2
	minSlashDescColumn    = 14
	minSlashDescTextWidth = 34
	minSlashActionWidth   = 26
)

// SlashStyles holds the theme styles used by the slash command card.
type SlashStyles struct {
	Card        lipgloss.Style
	CardHeader  lipgloss.Style
	CardFooter  lipgloss.Style
	Border      lipgloss.Style
	Title       lipgloss.Style
	TitleInfo   lipgloss.Style
	Section     lipgloss.Style
	Divider     lipgloss.Style
	Name        lipgloss.Style
	Hint        lipgloss.Style
	Description lipgloss.Style
	Accent      lipgloss.Style
	Skill       lipgloss.Style
	Action      lipgloss.Style
	SelectedRow lipgloss.Style
	FooterKey   lipgloss.Style
	FooterDesc  lipgloss.Style
}

// slashItem carries structured data for one slash command or skill row.
type slashItem struct {
	name        string
	hint        string
	description string
	aliases     []string
	skill       bool
	section     string
	// action is the inline badge shown on the focused row ("执行", "插入" or
	// "补全"). It is refreshed whenever the query or item set changes.
	action string
	// nameCol is the shared name column width for the current list. It is
	// updated by Completions.updateSlashState so descriptions align.
	nameCol int
	styles  SlashStyles
}

// hasColor reports whether c is a real color. lipgloss returns NoColor
// rather than nil for an unset property, so comparing against nil alone
// would treat every unset color as set.
func hasColor(c color.Color) bool {
	if c == nil {
		return false
	}
	_, isNoColor := c.(lipgloss.NoColor)
	return !isNoColor
}

// withBackground applies bg to style unless the style already sets an
// explicit background.
func withBackground(style lipgloss.Style, bg color.Color) lipgloss.Style {
	if !hasColor(bg) || hasColor(style.GetBackground()) {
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

// highlightSlashText renders text with matched byte positions highlighted.
// base is the byte offset of text in the completion's filter string.
func highlightSlashText(text string, base int, matched []int, baseStyle, matchStyle lipgloss.Style) string {
	if text == "" {
		return ""
	}
	if len(matched) == 0 {
		return baseStyle.Render(text)
	}
	hasMatch := false
	for _, idx := range matched {
		if rel := idx - base; rel >= 0 && rel < len(text) {
			hasMatch = true
			break
		}
	}
	if !hasMatch {
		return baseStyle.Render(text)
	}

	var out strings.Builder
	segStart := 0
	segMatched := false
	flush := func(end int) {
		if end <= segStart {
			return
		}
		segment := text[segStart:end]
		if segMatched {
			out.WriteString(matchStyle.Render(segment))
		} else {
			out.WriteString(baseStyle.Render(segment))
		}
	}

	first := true
	for i := 0; i < len(text); {
		_, size := utf8.DecodeRuneInString(text[i:])
		if size <= 0 {
			size = 1
		}
		next := i + size
		match := false
		for _, idx := range matched {
			if rel := idx - base; rel >= i && rel < next {
				match = true
				break
			}
		}
		if first {
			segMatched = match
			first = false
		} else if match != segMatched {
			flush(i)
			segStart = i
			segMatched = match
		}
		i = next
	}
	flush(len(text))
	return out.String()
}

// slashMatchOffsets returns the byte offsets of the hint and description in
// the filter text built by SetSlashCompletions and SetSlashArguments.
func slashMatchOffsets(sl *slashItem) (hintOff, descOff int) {
	off := len(sl.name)
	if sl.hint != "" {
		off++ // Space between the name and the argument hint.
		hintOff = off
		off += len(sl.hint)
	}
	if sl.description != "" {
		off += 2 // Two spaces before the description.
		descOff = off
	}
	return hintOff, descOff
}

// renderSlashItem renders one slash command, skill, or argument row at the
// width of the card interior.
func renderSlashItem(sl *slashItem, focused bool, width int, match fuzzy.Match) string {
	if width <= 0 {
		return ""
	}

	ss := sl.styles
	cardBg := ss.Card.GetBackground()
	rowBg := cardBg
	if focused {
		if selectedBg := ss.SelectedRow.GetBackground(); hasColor(selectedBg) {
			rowBg = selectedBg
		}
	}

	rowPad := withBackground(lipgloss.NewStyle(), rowBg)
	nameBase := ss.Name
	if sl.skill {
		nameBase = ss.Skill
	}
	nameStyle := withBackground(nameBase, rowBg)
	hintStyle := withBackground(ss.Hint, rowBg)
	if strings.HasPrefix(sl.hint, "●") {
		hintStyle = withBackground(ss.Action, rowBg)
	}
	descStyle := withBackground(ss.Description, rowBg)
	accentStyle := withBackground(ss.Accent, rowBg)
	actionStyle := withBackground(ss.Action, rowBg)
	matchNameStyle := withBackground(ss.Accent, rowBg)
	matchHintStyle := withBackground(ss.Name, rowBg)
	matchDescStyle := withBackground(ss.Name, rowBg)

	if width < 4 {
		return rowPad.Render(strings.Repeat(" ", width))
	}

	action := ""
	if sl.action != "" && width >= minSlashActionWidth {
		action = "↵ " + sl.action
	}
	actionLabelW := ansi.StringWidth(action)
	actionAreaW := 0
	if actionLabelW > 0 {
		actionAreaW = slashColumnGap + actionLabelW
	}
	textWidth := width - 4 - actionAreaW
	if textWidth < 1 {
		textWidth = 1
	}

	nameCol := sl.nameCol
	if nameCol <= 0 {
		nameCol = slashNameColumn
	}
	gap := slashColumnGap
	descCol := 0
	if textWidth >= minSlashDescTextWidth {
		maxName := textWidth - gap - minSlashDescColumn
		nameCol = min(nameCol, maxName)
		nameCol = max(1, nameCol)
		descCol = textWidth - nameCol - gap
		if descCol < minSlashDescColumn {
			descCol = 0
			gap = 0
			nameCol = textWidth
		}
	} else {
		gap = 0
		nameCol = textWidth
	}

	gutter := rowPad.Render("  ")
	if focused {
		gutter = accentStyle.Render("▌") + rowPad.Render(" ")
	}

	hintOff, descOff := slashMatchOffsets(sl)

	name := truncateTo(sl.name, nameCol)
	nameW := ansi.StringWidth(name)
	hint := ""
	if sl.hint != "" && nameCol-nameW-1 > 0 {
		hint = truncateTo(sl.hint, nameCol-nameW-1)
		if hint != "" {
			nameW += 1 + ansi.StringWidth(hint)
		}
	}

	cell := highlightSlashText(name, 0, match.MatchedIndexes, nameStyle, matchNameStyle)
	if hint != "" {
		cell += rowPad.Render(" ") +
			highlightSlashText(hint, hintOff, match.MatchedIndexes, hintStyle, matchHintStyle)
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
		cell += highlightSlashText(desc, descOff, match.MatchedIndexes, descStyle, matchDescStyle)
	}
	descW := ansi.StringWidth(desc)
	if pad := descCol - descW; pad > 0 {
		cell += rowPad.Render(strings.Repeat(" ", pad))
	}

	line := rowPad.Render(" ") + gutter + cell
	if actionAreaW > 0 {
		line += rowPad.Render(strings.Repeat(" ", slashColumnGap))
		if focused {
			line += actionStyle.Render(action)
		} else {
			line += rowPad.Render(strings.Repeat(" ", actionLabelW))
		}
	}
	line += rowPad.Render(" ")
	return line
}

// renderSlashSectionHeader renders a section label aligned with the
// completion names with a faint trailing rule that never shifts the label.
func renderSlashSectionHeader(title string, ss SlashStyles, width int) string {
	if width <= 0 {
		return ""
	}

	bg := ss.Card.GetBackground()
	rowPad := withBackground(lipgloss.NewStyle(), bg)
	labelStyle := withBackground(ss.Section, bg)
	label := title
	switch title {
	case slashSectionCommands:
		label = "◆ " + title
		labelStyle = withBackground(ss.Title, bg)
	case slashSectionSkills:
		label = "◇ " + title
		labelStyle = withBackground(ss.Skill, bg)
	case slashSectionRecent:
		label = "↺ " + title
		labelStyle = withBackground(ss.Action, bg)
	case slashSectionArgs:
		label = "◆ " + title
		labelStyle = withBackground(ss.Title, bg)
	}
	dividerStyle := withBackground(ss.Divider, bg)

	if width < 4 {
		return rowPad.Render(strings.Repeat(" ", width))
	}

	textWidth := width - 4
	label = truncateTo(label, textWidth)
	labelWidth := ansi.StringWidth(label)
	body := labelStyle.Render(label)
	if ruleWidth := textWidth - labelWidth - 1; ruleWidth > 0 {
		body += rowPad.Render(" ") + dividerStyle.Render(strings.Repeat("─", ruleWidth))
	} else {
		body += rowPad.Render(strings.Repeat(" ", max(0, textWidth-labelWidth)))
	}

	return rowPad.Render(" ") + rowPad.Render("  ") + body + rowPad.Render(" ")
}

// renderSlashCard wraps the visible slash list rows in the rounded card
// frame with its tinted header band, body, footer band, and scroll hint.
func (c *Completions) renderSlashCard() string {
	width := c.width
	if width <= 0 {
		width = slashCardWidth
	}
	inner := max(0, width-2)

	ss := c.slashStyles
	cardBg := ss.Card.GetBackground()
	headerBg := cardBg
	if bg := ss.CardHeader.GetBackground(); hasColor(bg) {
		headerBg = bg
	}
	footerBg := cardBg
	if bg := ss.CardFooter.GetBackground(); hasColor(bg) {
		footerBg = bg
	}
	cardBorder := withBackground(ss.Border, cardBg)
	footerBorder := withBackground(ss.Border, footerBg)
	cardPad := withBackground(ss.Card, cardBg)

	lines := make([]string, 0, c.height+slashCardChrome)
	lines = append(lines, c.renderSlashTop(width, headerBg))

	if len(c.filtered) == 0 {
		msg := "没有匹配的命令或技能 · Enter 直接发送"
		if c.slashArgs {
			msg = "没有匹配的参数 · Enter 直接发送"
		}
		if c.query == "" {
			if c.slashArgs {
				msg = "没有可用的参数 · Esc 关闭"
			} else {
				msg = "没有可用的命令或技能 · Esc 关闭"
			}
		}
		rowPad := withBackground(lipgloss.NewStyle(), cardBg)
		emptyStyle := withBackground(ss.TitleInfo, cardBg)
		empty := rowPad.Render(" ") + rowPad.Render("  ") +
			emptyStyle.Render(truncateTo(msg, max(0, inner-4))) +
			rowPad.Render(" ")
		lines = append(lines, cardBorder.Render("│")+fitStyledWidth(empty, inner, cardPad)+cardBorder.Render("│"))
	} else {
		for _, line := range strings.Split(c.list.List.Render(), "\n") {
			line = fitStyledWidth(line, inner, cardPad)
			lines = append(lines, cardBorder.Render("│")+line+cardBorder.Render("│"))
		}
	}

	footer := c.renderSlashFooter(inner)
	lines = append(lines, footerBorder.Render("│")+footer+footerBorder.Render("│"))
	lines = append(lines, footerBorder.Render("╰"+strings.Repeat("─", inner)+"╯"))
	return strings.Join(lines, "\n")
}

type slashInfoKind int

const (
	slashInfoNeutral slashInfoKind = iota
	slashInfoCommand
	slashInfoSkill
)

type slashInfoSegment struct {
	text string
	kind slashInfoKind
}

func truncateInfoSegments(segs []slashInfoSegment, width int) []slashInfoSegment {
	if width <= 0 {
		return nil
	}
	out := make([]slashInfoSegment, 0, len(segs))
	rem := width
	for _, seg := range segs {
		if rem <= 0 {
			break
		}
		text := truncateTo(seg.text, rem)
		if text == "" {
			break
		}
		out = append(out, slashInfoSegment{text: text, kind: seg.kind})
		rem -= ansi.StringWidth(text)
	}
	return out
}

func segmentsWidth(segs []slashInfoSegment) int {
	w := 0
	for _, seg := range segs {
		w += ansi.StringWidth(seg.text)
	}
	return w
}

// renderSlashTop draws the top border as a tinted header band with the
// title and right-hand summary in distinct color roles.
func (c *Completions) renderSlashTop(width int, bg color.Color) string {
	inner := max(0, width-2)
	title, segs := c.slashHeader()
	title = strings.TrimSpace(title)

	ss := c.slashStyles
	border := withBackground(ss.Border, bg)
	titleStyle := withBackground(ss.Title, bg)
	neutralStyle := withBackground(ss.TitleInfo, bg)
	commandStyle := withBackground(ss.Title, bg)
	skillStyle := withBackground(ss.Skill, bg)
	styleFor := func(kind slashInfoKind) lipgloss.Style {
		switch kind {
		case slashInfoCommand:
			return commandStyle
		case slashInfoSkill:
			return skillStyle
		default:
			return neutralStyle
		}
	}

	if segmentsWidth(segs) > 0 && inner >= 9 {
		avail := inner - 7
		title = truncateTo(title, avail)
		rem := avail - ansi.StringWidth(title)
		shown := truncateInfoSegments(segs, rem)
		if infoW := segmentsWidth(shown); infoW > 0 {
			dashes := inner - 6 - ansi.StringWidth(title) - infoW
			var info strings.Builder
			for _, seg := range shown {
				info.WriteString(styleFor(seg.kind).Render(seg.text))
			}
			return border.Render("╭─ ") +
				titleStyle.Render(title) +
				border.Render(" ") +
				border.Render(strings.Repeat("─", max(1, dashes))) +
				border.Render(" ") +
				info.String() +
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

func (c *Completions) slashHeader() (title string, segs []slashInfoSegment) {
	if c.slashArgs {
		n := countSelectable(c.filtered)
		info := fmt.Sprintf("%d 项匹配", n)
		if c.query == "" {
			info = fmt.Sprintf("%d 个可选值", n)
		}
		return "◆ /" + c.slashArgCommand + " 参数", []slashInfoSegment{{text: info}}
	}

	if c.query != "" {
		n := countSelectable(c.filtered)
		if n == 0 {
			return "◆ /" + c.query, []slashInfoSegment{{text: "0 项匹配"}}
		}
		counts := make(map[string]int)
		for _, item := range c.filtered {
			if ci, ok := item.(*CompletionItem); ok {
				counts[ci.section]++
			}
		}
		segs = append(segs, slashInfoSegment{text: fmt.Sprintf("%d 项匹配", n)})
		if n := counts[slashSectionCommands]; n > 0 {
			segs = append(segs, slashInfoSegment{text: " · "}, slashInfoSegment{text: fmt.Sprintf("%d 命令", n), kind: slashInfoCommand})
		}
		if n := counts[slashSectionSkills]; n > 0 {
			segs = append(segs, slashInfoSegment{text: " · "}, slashInfoSegment{text: fmt.Sprintf("%d 技能", n), kind: slashInfoSkill})
		}
		return "◆ /" + c.query, segs
	}

	counts := make(map[string]int)
	for _, item := range c.allItems {
		if ci, ok := item.(*CompletionItem); ok {
			counts[ci.section]++
		}
	}
	if n := counts[slashSectionCommands]; n > 0 {
		segs = append(segs, slashInfoSegment{text: fmt.Sprintf("%d 命令", n), kind: slashInfoCommand})
	}
	if n := counts[slashSectionSkills]; n > 0 {
		if len(segs) > 0 {
			segs = append(segs, slashInfoSegment{text: " · "})
		}
		segs = append(segs, slashInfoSegment{text: fmt.Sprintf("%d 技能", n), kind: slashInfoSkill})
	}
	return "◆ 斜杠命令", segs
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

// renderSlashFooter renders keycap hints on the left, selected-item
// metadata or the group-switch hint when it fits, and the scroll status on
// the right at the card interior width.
func (c *Completions) renderSlashFooter(inner int) string {
	ss := c.slashStyles
	footerBg := ss.Card.GetBackground()
	if bg := ss.CardFooter.GetBackground(); hasColor(bg) {
		footerBg = bg
	}
	padStyle := withBackground(lipgloss.NewStyle(), footerBg)
	keyStyle := withBackground(ss.FooterKey, footerBg)
	descStyle := withBackground(ss.FooterDesc, footerBg)
	sepStyle := withBackground(ss.Divider, footerBg)
	metaStyle := withBackground(ss.TitleInfo, footerBg)

	paddedKey := keyStyle.GetHorizontalFrameSize() > 0
	key := func(k string) string {
		if paddedKey {
			return keyStyle.Render(k)
		}
		return keyStyle.Render(" " + k + " ")
	}
	desc := func(s string) string { return descStyle.Render(s) }
	sep := func() string { return sepStyle.Render(" ·") }

	body := max(0, inner-2)
	if !c.HasItems() {
		left := key("Enter") + desc("发送") + sep() + key("Esc") + desc("关闭")
		left = ansi.Truncate(left, body, "…")
		gap := max(0, body-ansi.StringWidth(left))
		return padStyle.Render(" ") + left + padStyle.Render(strings.Repeat(" ", gap)) + padStyle.Render(" ")
	}

	exact := c.selectedExactMatch()
	action := "插入"
	if c.slashArgs {
		if exact {
			action = "执行"
		} else {
			action = "补全"
		}
	} else if exact {
		action = "执行"
	}
	left := key("↑↓") + desc("选择") +
		sep() + key("Enter") + desc(action)
	if exact && !c.slashArgs {
		left += sep() + key("Tab") + desc("插入")
	}
	left += sep() + key("Esc") + desc("关闭")

	meta := ""
	if text := c.slashFooterMeta(); text != "" {
		meta = metaStyle.Render(text)
	}
	right := ""
	if text := c.slashFooterStatus(); text != "" {
		right = descStyle.Render(text)
	}

	leftW := ansi.StringWidth(left)
	metaW := ansi.StringWidth(meta)
	rightW := ansi.StringWidth(right)
	showMeta := metaW > 0
	showRight := rightW > 0
	metaIsAlias := strings.HasPrefix(meta, "别名")

	if showMeta && leftW+3+metaW > body {
		showMeta = false
	}
	if showRight {
		need := leftW + 1 + rightW
		if showMeta {
			need = leftW + 3 + metaW + 1 + rightW
		}
		if need > body {
			// Keep aliases visible (they document the selected command),
			// but let the scroll hint win over the section-switch hint.
			if showMeta && metaIsAlias {
				showRight = false
			} else if showMeta {
				showMeta = false
				if leftW+1+rightW > body {
					showRight = false
				}
			} else {
				showRight = false
			}
		}
	}
	if leftW > body {
		left = ansi.Truncate(left, body, "…")
		leftW = ansi.StringWidth(left)
		showMeta = false
		showRight = false
	}

	content := left
	used := leftW
	if showMeta {
		content += sepStyle.Render(" · ") + meta
		used += 3 + metaW
	}
	gap := max(0, body-used)
	if showRight {
		gap = max(0, gap-rightW-1)
		content += padStyle.Render(strings.Repeat(" ", gap+1)) + right
	} else {
		content += padStyle.Render(strings.Repeat(" ", gap))
	}
	return padStyle.Render(" ") + content + padStyle.Render(" ")
}

func (c *Completions) slashFooterMeta() string {
	if !c.selectedSelectable() {
		return ""
	}
	item, ok := c.filtered[c.list.Selected()].(*CompletionItem)
	if !ok || item.slash == nil {
		return ""
	}
	if len(item.slash.aliases) > 0 {
		aliases := make([]string, 0, len(item.slash.aliases))
		for _, alias := range item.slash.aliases {
			if alias != "" {
				aliases = append(aliases, "/"+alias)
			}
		}
		if len(aliases) > 0 {
			return "别名 " + strings.Join(aliases, " ")
		}
	}
	sections := c.selectableSections()
	if len(sections) > 1 && item.slash.section != "" {
		idx := slices.Index(sections, item.slash.section)
		if idx < 0 {
			idx = 0
		}
		next := sections[(idx+1)%len(sections)]
		return "Alt+↓ " + slashSectionLabel(next)
	}
	return ""
}

func (c *Completions) selectableSections() []string {
	var sections []string
	seen := make(map[string]struct{})
	for _, item := range c.filtered {
		ci, ok := item.(*CompletionItem)
		if !ok || ci.section == "" {
			continue
		}
		if _, dup := seen[ci.section]; dup {
			continue
		}
		seen[ci.section] = struct{}{}
		sections = append(sections, ci.section)
	}
	return sections
}

func slashSectionLabel(section string) string {
	switch section {
	case slashSectionCommands:
		return "命令"
	case slashSectionSkills:
		return "技能"
	case slashSectionRecent:
		return "最近"
	case slashSectionArgs:
		return "可选值"
	}
	return section
}

func slashItemIsSkill(ci *CompletionItem) bool {
	_, ok := ci.Value().(SkillCompletionValue)
	return ok
}

func (c *Completions) slashFooterStatus() string {
	start, end := c.list.VisibleItemIndices()
	selected := c.list.Selected()
	before, after, total, pos := 0, 0, 0, 0
	beforeSkills, afterSkills := 0, 0
	for i, item := range c.filtered {
		ci, ok := item.(*CompletionItem)
		if !ok {
			continue
		}
		total++
		if i == selected {
			pos = total
		}
		switch {
		case i < start:
			before++
			if slashItemIsSkill(ci) {
				beforeSkills++
			}
		case i > end:
			after++
			if slashItemIsSkill(ci) {
				afterSkills++
			}
		}
	}

	status := func(prefix string, count, skills int) string {
		s := fmt.Sprintf("%s %d 项", prefix, count)
		if skills > 0 {
			s += " · 含技能"
		}
		return s
	}
	switch {
	case before > 0 && after > 0:
		return fmt.Sprintf("↑ %d · ↓ %d", before, after)
	case after > 0:
		return status("↓ 还有", after, afterSkills)
	case before > 0:
		return status("↑ 还有", before, beforeSkills)
	case total > 0:
		return fmt.Sprintf("%d / %d", max(pos, 1), total)
	default:
		return ""
	}
}
