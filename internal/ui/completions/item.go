package completions

import (
	"slices"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/crush/internal/ui/list"
	"github.com/charmbracelet/x/ansi"
	"github.com/rivo/uniseg"
	"github.com/sahilm/fuzzy"
)

// FileCompletionValue represents a file path completion value.
type FileCompletionValue struct {
	Path string
}

// ResourceCompletionValue represents a MCP resource completion value.
type ResourceCompletionValue struct {
	MCPName  string
	URI      string
	Title    string
	MIMEType string
}

// SkillCompletionValue represents an Agent Skill completion value.
type SkillCompletionValue struct {
	ID          string
	Name        string
	Description string
}

// SlashCommandCompletionValue represents a built-in slash command
// completion value.
type SlashCommandCompletionValue struct {
	Name         string
	Aliases      []string
	Description  string
	ArgumentHint string
}

// SlashArgumentCompletionValue represents one selectable argument value for
// a command that accepts an enumerated argument, such as /effort.
type SlashArgumentCompletionValue struct {
	Command     string
	Value       string
	Description string
	Current     bool
}

// CompletionItem represents an item in the completions list.
type CompletionItem struct {
	*list.Versioned

	text    string
	value   any
	match   fuzzy.Match
	focused bool
	cache   map[int]string
	// section names the group this item renders under (shared section
	// titles group items; an empty section renders ungrouped).
	section string
	// slash holds structured slash entry data when the item belongs to
	// the grouped slash command card.
	slash *slashItem

	// Styles
	normalStyle  lipgloss.Style
	focusedStyle lipgloss.Style
	matchStyle   lipgloss.Style
}

// NewCompletionItem creates a new completion item.
func NewCompletionItem(text string, value any, normalStyle, focusedStyle, matchStyle lipgloss.Style) *CompletionItem {
	return &CompletionItem{
		Versioned:    list.NewVersioned(),
		text:         text,
		value:        value,
		normalStyle:  normalStyle,
		focusedStyle: focusedStyle,
		matchStyle:   matchStyle,
	}
}

// Text returns the display text of the item.
func (c *CompletionItem) Text() string {
	return c.text
}

// Value returns the value of the item.
func (c *CompletionItem) Value() any {
	return c.value
}

// Filter implements [list.FilterableItem].
func (c *CompletionItem) Filter() string {
	return c.text
}

// SetMatch implements [list.MatchSettable].
func (c *CompletionItem) SetMatch(m fuzzy.Match) {
	if sameFuzzyMatch(c.match, m) {
		return
	}
	c.cache = nil
	c.match = m
	c.Bump()
}

// sameFuzzyMatch reports whether two fuzzy.Match values are
// observably equal. Because Match contains a slice (MatchedIndexes)
// it is not directly comparable with ==; we compare the scalar
// fields and then walk the indexes. SetMatch uses this to skip
// gratuitous version bumps when the same match is reapplied.
func sameFuzzyMatch(a, b fuzzy.Match) bool {
	return a.Str == b.Str &&
		a.Index == b.Index &&
		a.Score == b.Score &&
		slices.Equal(a.MatchedIndexes, b.MatchedIndexes)
}

// SetFocused implements [list.Focusable].
func (c *CompletionItem) SetFocused(focused bool) {
	if c.focused == focused {
		return
	}
	c.cache = nil
	c.focused = focused
	c.Bump()
}

// setStyles replaces the item's styles and drops its cached renders.
func (c *CompletionItem) setStyles(normalStyle, focusedStyle, matchStyle lipgloss.Style) {
	c.normalStyle = normalStyle
	c.focusedStyle = focusedStyle
	c.matchStyle = matchStyle
	c.cache = nil
	c.Bump()
}

// setSlashStyles replaces the slash card style set and drops cached
// renders so the next frame picks up the theme change.
func (c *CompletionItem) setSlashStyles(s SlashStyles) {
	if c.slash == nil {
		return
	}
	c.slash.styles = s
	c.cache = nil
	c.Bump()
}

// Render implements [list.Item].
func (c *CompletionItem) Render(width int) string {
	if c.slash != nil {
		return renderSlashItem(c.slash, c.focused, width, c.match)
	}
	return renderItem(
		c.normalStyle,
		c.focusedStyle,
		c.matchStyle,
		c.text,
		c.focused,
		width,
		c.cache,
		&c.match,
	)
}

func renderItem(
	normalStyle, focusedStyle, matchStyle lipgloss.Style,
	text string,
	focused bool,
	width int,
	cache map[int]string,
	match *fuzzy.Match,
) string {
	if cache == nil {
		cache = make(map[int]string)
	}

	cached, ok := cache[width]
	if ok {
		return cached
	}

	innerWidth := width - 2 // Account for padding
	// Truncate if needed.
	if ansi.StringWidth(text) > innerWidth {
		text = ansi.Truncate(text, innerWidth, "…")
	}

	// Select base style. The match highlight inherits the row background;
	// on the focused row it must also inherit the focused foreground.
	// Otherwise a theme whose foreground matches the focused background
	// (e.g. a monochrome green palette) renders matched text invisibly.
	style := normalStyle
	matchStyle = matchStyle.Background(style.GetBackground())
	if focused {
		style = focusedStyle
		matchStyle = matchStyle.
			Background(style.GetBackground()).
			Foreground(style.GetForeground())
	}

	// Render full-width text with background.
	content := style.Padding(0, 1).Width(width).Render(text)

	// Apply match highlighting using StyleRanges.
	if len(match.MatchedIndexes) > 0 {
		var ranges []lipgloss.Range
		for _, rng := range matchedRanges(match.MatchedIndexes) {
			start, stop := bytePosToVisibleCharPos(text, rng)
			// Offset by 1 for the padding space.
			ranges = append(ranges, lipgloss.NewRange(start+1, stop+2, matchStyle))
		}
		content = lipgloss.StyleRanges(content, ranges...)
	}

	cache[width] = content
	return content
}

// matchedRanges converts a list of match indexes into contiguous ranges.
func matchedRanges(in []int) [][2]int {
	if len(in) == 0 {
		return [][2]int{}
	}
	current := [2]int{in[0], in[0]}
	if len(in) == 1 {
		return [][2]int{current}
	}
	var out [][2]int
	for i := 1; i < len(in); i++ {
		if in[i] == current[1]+1 {
			current[1] = in[i]
		} else {
			out = append(out, current)
			current = [2]int{in[i], in[i]}
		}
	}
	out = append(out, current)
	return out
}

// bytePosToVisibleCharPos converts byte positions to visible character positions.
func bytePosToVisibleCharPos(str string, rng [2]int) (int, int) {
	bytePos, byteStart, byteStop := 0, rng[0], rng[1]
	pos, start, stop := 0, 0, 0
	gr := uniseg.NewGraphemes(str)
	for byteStart > bytePos {
		if !gr.Next() {
			break
		}
		bytePos += len(gr.Str())
		pos += max(1, gr.Width())
	}
	start = pos
	for byteStop > bytePos {
		if !gr.Next() {
			break
		}
		bytePos += len(gr.Str())
		pos += max(1, gr.Width())
	}
	stop = pos
	return start, stop
}

// sectionHeaderItem is a non-selectable heading shown above a group of
// completion items.
type sectionHeaderItem struct {
	*list.Versioned
	title string
	style lipgloss.Style

	slash       bool
	slashStyles SlashStyles
}

func newSectionHeaderItem(title string, normalStyle lipgloss.Style) *sectionHeaderItem {
	return &sectionHeaderItem{
		Versioned: list.NewVersioned(),
		title:     title,
		style:     normalStyle.Bold(true),
	}
}

func newSlashSectionHeaderItem(title string, slashStyles SlashStyles) *sectionHeaderItem {
	return &sectionHeaderItem{
		Versioned:   list.NewVersioned(),
		title:       title,
		slash:       true,
		slashStyles: slashStyles,
	}
}

// Text returns the heading text.
func (h *sectionHeaderItem) Text() string { return h.title }

// Filter returns an empty query value so headings never match a search.
func (h *sectionHeaderItem) Filter() string { return "" }

func (h *sectionHeaderItem) setStyles(normalStyle lipgloss.Style) {
	if h.slash {
		return
	}
	h.style = normalStyle.Bold(true)
	h.Bump()
}

func (h *sectionHeaderItem) setSlashStyles(s SlashStyles) {
	if !h.slash {
		return
	}
	h.slashStyles = s
	h.Bump()
}

// Render implements [list.Item].
func (h *sectionHeaderItem) Render(width int) string {
	if h.slash {
		return renderSlashSectionHeader(h.title, h.slashStyles, width)
	}
	return h.style.Padding(0, 1).Width(width).Render(h.title)
}

// Ensure CompletionItem implements the required interfaces.
var (
	_ list.Item           = (*CompletionItem)(nil)
	_ list.FilterableItem = (*CompletionItem)(nil)
	_ list.MatchSettable  = (*CompletionItem)(nil)
	_ list.Focusable      = (*CompletionItem)(nil)
	_ list.Item           = (*sectionHeaderItem)(nil)
)
