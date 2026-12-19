package completions

import (
	"cmp"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"unicode"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/crush/internal/agent/tools/mcp"
	"github.com/charmbracelet/crush/internal/fsext"
	"github.com/charmbracelet/crush/internal/ui/list"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/exp/ordered"
	"github.com/sahilm/fuzzy"
)

const (
	minHeight = 1
	maxHeight = 10
	minWidth  = 10
	maxWidth  = 100

	// The slash card shows at most 10 content rows, plus its top border,
	// footer, and bottom border, for 13 lines total. Extra matches stay in
	// the list and are reached by scrolling.
	maxSlashRows    = 10
	slashCardWidth  = 84
	slashCardChrome = 3

	slashSectionCommands = "命令"
	slashSectionSkills   = "技能"
	slashSectionRecent   = "最近"
	slashSectionArgs     = "可选值"

	maxSlashRecent = 3

	tierExactName = iota
	tierPrefixName
	tierPathSegment
	tierFallback
)

// SelectionMsg is sent when a completion is selected.
type SelectionMsg[T any] struct {
	Value    T
	KeepOpen bool // If true, insert without closing.
	Execute  bool // If true, run the selected command instead of inserting it.
}

// ClosedMsg is sent when the completions are closed.
type ClosedMsg struct{}

// CompletionItemsLoadedMsg is sent when files have been loaded for completions.
type CompletionItemsLoadedMsg struct {
	Files     []FileCompletionValue
	Resources []ResourceCompletionValue
}

// Completions represents the completions popup component.
type Completions struct {
	// Popup dimensions
	width  int
	height int

	// State
	open  bool
	query string

	// maxWidth and maxHeight bound the slash card to the space available
	// on screen. Zero means unconstrained.
	maxWidth  int
	maxHeight int

	// Key bindings
	keyMap KeyMap

	// List component
	list *list.FilterableList

	// Styling
	normalStyle  lipgloss.Style
	focusedStyle lipgloss.Style
	matchStyle   lipgloss.Style
	slashStyles  SlashStyles

	// slashCard switches rendering to the grouped slash command card.
	slashCard bool
	// slashArgs switches the slash card into enumerated-argument mode and
	// remembers the canonical command whose arguments are being completed.
	slashArgs       bool
	slashArgCommand string
	// recent holds persisted most-recent slash names; recentItems holds
	// their rendered clones, shown at the top of the empty-query card.
	recent      []string
	recentItems []*CompletionItem

	allItems []list.FilterableItem
	filtered []list.FilterableItem

	// heightLimit caps the popup height for the flat file/resource list.
	heightLimit int
}

type namePriorityRule struct {
	tier  int
	match func(pathLower, baseLower, stemLower, queryLower string) bool
}

var namePriorityRules = []namePriorityRule{
	{
		tier: tierExactName,
		match: func(_ string, baseLower, stemLower, queryLower string) bool {
			return baseLower == queryLower || stemLower == queryLower
		},
	},
	{
		tier: tierPrefixName,
		match: func(_ string, baseLower, _ string, queryLower string) bool {
			return strings.HasPrefix(baseLower, queryLower)
		},
	},
	{
		tier: tierPathSegment,
		match: func(pathLower, _ string, _ string, queryLower string) bool {
			return hasPathSegment(pathLower, queryLower)
		},
	},
}

// New creates a new completions component.
func New(normalStyle, focusedStyle, matchStyle lipgloss.Style) *Completions {
	l := list.NewFilterableList()
	l.SetGap(0)
	l.SetReverse(true)

	return &Completions{
		keyMap:       DefaultKeyMap(),
		list:         l,
		normalStyle:  normalStyle,
		focusedStyle: focusedStyle,
		matchStyle:   matchStyle,
		heightLimit:  maxHeight,
	}
}

// SetStyles updates the styles used when rendering completion items.
// Existing items are not restyled; subsequent SetItems calls pick up the
// new styles.
func (c *Completions) SetStyles(normalStyle, focusedStyle, matchStyle lipgloss.Style) {
	c.normalStyle = normalStyle
	c.focusedStyle = focusedStyle
	c.matchStyle = matchStyle
	// Items loaded already copied the old styles.
	for _, item := range c.allItems {
		if ci, ok := item.(*CompletionItem); ok {
			ci.setStyles(normalStyle, focusedStyle, matchStyle)
		}
	}
	for _, ci := range c.recentItems {
		ci.setStyles(normalStyle, focusedStyle, matchStyle)
	}
	for _, item := range c.filtered {
		if h, ok := item.(*sectionHeaderItem); ok {
			h.setStyles(normalStyle)
		}
	}
}

// SetSlashStyles updates the theme styles used by the slash command card
// and restyles any slash entries already loaded.
func (c *Completions) SetSlashStyles(s SlashStyles) {
	c.slashStyles = s
	for _, item := range c.allItems {
		if ci, ok := item.(*CompletionItem); ok {
			ci.setSlashStyles(s)
		}
	}
	for _, ci := range c.recentItems {
		ci.setSlashStyles(s)
	}
	for _, item := range c.filtered {
		if h, ok := item.(*sectionHeaderItem); ok {
			h.setSlashStyles(s)
		}
	}
}

// IsOpen returns whether the completions popup is open.
func (c *Completions) IsOpen() bool {
	return c.open
}

// Query returns the current filter query.
func (c *Completions) Query() string {
	return c.query
}

// Size returns the visible size of the popup.
func (c *Completions) Size() (width, height int) {
	if c.slashCard {
		if !c.open {
			return c.width, 0
		}
		return c.width, c.height + slashCardChrome
	}
	visible := len(c.filtered)
	return c.width, min(visible, c.height)
}

// HasDisplay reports whether the popup has anything to draw, including an
// empty-result slash card that explains how to proceed.
func (c *Completions) HasDisplay() bool {
	if !c.open {
		return false
	}
	return len(c.filtered) > 0 || c.slashCard
}

// SetBounds limits the slash card to the width and height available on
// screen. A zero value for either dimension means unconstrained.
func (c *Completions) SetBounds(width, height int) {
	if c.maxWidth == width && c.maxHeight == height {
		return
	}
	c.maxWidth = width
	c.maxHeight = height
	if c.open && c.slashCard {
		c.updateSize()
	}
}

// KeyMap returns the key bindings.
func (c *Completions) KeyMap() KeyMap {
	return c.keyMap
}

// Open opens the completions with file items from the filesystem. Files that
// hostFiles names, the host application's open files, are listed first. It
// is called off the UI goroutine.
func (c *Completions) Open(depth, limit int, hostFiles func() []string) tea.Cmd {
	return func() tea.Msg {
		var msg CompletionItemsLoadedMsg
		var wg sync.WaitGroup
		wg.Go(func() {
			msg.Files = loadFiles(depth, limit, hostFiles())
		})
		wg.Go(func() {
			msg.Resources = loadMCPResources()
		})
		wg.Wait()
		return msg
	}
}

// SetSkills opens the popup with the given skill items and rebuilds the
// list. Unlike Open, no filesystem or MCP loading is involved.
func (c *Completions) SetSkills(skills []SkillCompletionValue) {
	c.SetSlashCompletions(nil, skills)
}

// SetSlashCompletions opens the popup with built-in slash commands and
// skills, grouped under section headings. Commands are listed first, after
// any recently used entries when the query is empty.
func (c *Completions) SetSlashCompletions(commands []SlashCommandCompletionValue, skills []SkillCompletionValue) {
	items := make([]list.FilterableItem, 0, len(commands)+len(skills))
	for _, cmd := range commands {
		text := "/" + cmd.Name
		if cmd.ArgumentHint != "" {
			text += " " + cmd.ArgumentHint
		}
		if cmd.Description != "" {
			text += "  " + cmd.Description
		}
		// Aliases are searchable but not highlighted in the row, so keep
		// them at the end of the filter text after the rendered columns.
		for _, alias := range cmd.Aliases {
			if alias != "" {
				text += " /" + alias
			}
		}
		item := NewCompletionItem(
			text,
			cmd,
			c.normalStyle,
			c.focusedStyle,
			c.matchStyle,
		)
		item.section = slashSectionCommands
		item.slash = &slashItem{
			name:        "/" + cmd.Name,
			hint:        cmd.ArgumentHint,
			description: cmd.Description,
			aliases:     append([]string(nil), cmd.Aliases...),
			section:     slashSectionCommands,
			styles:      c.slashStyles,
		}
		items = append(items, item)
	}
	for _, skill := range skills {
		text := "/" + skill.Name
		if skill.Description != "" {
			text += "  " + skill.Description
		}
		item := NewCompletionItem(
			text,
			skill,
			c.normalStyle,
			c.focusedStyle,
			c.matchStyle,
		)
		item.section = slashSectionSkills
		item.slash = &slashItem{
			name:        "/" + skill.Name,
			description: skill.Description,
			skill:       true,
			section:     slashSectionSkills,
			styles:      c.slashStyles,
		}
		items = append(items, item)
	}

	c.open = true
	c.query = ""
	c.allItems = items
	c.slashCard = true
	c.slashArgs = false
	c.slashArgCommand = ""
	c.list.SetReverse(false)
	c.buildRecentItems()
	c.applyNamePriorityFilter("")
	c.list.SetFilter("")
	c.list.Focus()
	c.updateSize()
}

// SetSlashCompletionsWithRecent is SetSlashCompletions with a most-recently
// used name list shown as its own group above the regular sections.
func (c *Completions) SetSlashCompletionsWithRecent(recent []string, commands []SlashCommandCompletionValue, skills []SkillCompletionValue) {
	c.recent = normalizeRecentNames(recent)
	c.SetSlashCompletions(commands, skills)
}

// SetSlashRecent replaces the most-recently used names and refreshes an
// open command card in place. It does not disturb an argument card.
func (c *Completions) SetSlashRecent(names []string) {
	c.recent = normalizeRecentNames(names)
	if !c.slashCard || c.slashArgs {
		return
	}
	c.buildRecentItems()
	if c.open {
		c.applyNamePriorityFilter(c.query)
		c.list.SetFilter(c.query)
		c.updateSize()
	}
}

// SetSlashArguments opens the popup in argument-completion mode for command,
// listing its enumerated values. Current marks the value already in effect.
func (c *Completions) SetSlashArguments(command string, values []SlashArgumentCompletionValue) {
	items := make([]list.FilterableItem, 0, len(values))
	for _, v := range values {
		text := v.Value
		hint := ""
		if v.Current {
			hint = "● 当前"
			text += " " + hint
		}
		if v.Description != "" {
			text += "  " + v.Description
		}
		item := NewCompletionItem(
			text,
			v,
			c.normalStyle,
			c.focusedStyle,
			c.matchStyle,
		)
		item.section = slashSectionArgs
		item.slash = &slashItem{
			name:        v.Value,
			hint:        hint,
			description: v.Description,
			section:     slashSectionArgs,
			styles:      c.slashStyles,
		}
		items = append(items, item)
	}

	c.open = true
	c.query = ""
	c.slashCard = true
	c.slashArgs = true
	c.slashArgCommand = command
	c.allItems = items
	c.recentItems = nil
	c.list.SetReverse(false)
	c.buildFiltered(append([]list.FilterableItem(nil), items...))
	c.list.SetFilter("")
	c.list.Focus()
	c.updateSize()
}

// normalizeRecentNames trims, dedupes, and caps a recent-name list.
func normalizeRecentNames(names []string) []string {
	out := make([]string, 0, min(len(names), slashrecentLimit))
	seen := make(map[string]struct{}, len(names))
	for _, name := range names {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		if _, dup := seen[name]; dup {
			continue
		}
		seen[name] = struct{}{}
		out = append(out, name)
		if len(out) >= slashrecentLimit {
			break
		}
	}
	return out
}

const slashrecentLimit = 20

// buildRecentItems clones up to maxSlashRecent base items matching c.recent.
func (c *Completions) buildRecentItems() {
	c.recentItems = nil
	if c.slashArgs || len(c.recent) == 0 {
		return
	}
	for _, name := range c.recent {
		if len(c.recentItems) >= maxSlashRecent {
			break
		}
		base := c.findSlashBaseItem(name)
		if base == nil || base.slash == nil {
			continue
		}
		clone := NewCompletionItem(
			base.text,
			base.value,
			base.normalStyle,
			base.focusedStyle,
			base.matchStyle,
		)
		clone.section = slashSectionRecent
		sl := *base.slash
		sl.section = slashSectionRecent
		clone.slash = &sl
		c.recentItems = append(c.recentItems, clone)
	}
}

func (c *Completions) findSlashBaseItem(name string) *CompletionItem {
	for _, it := range c.allItems {
		ci, ok := it.(*CompletionItem)
		if !ok {
			continue
		}
		switch v := ci.Value().(type) {
		case SlashCommandCompletionValue:
			if v.Name == name {
				return ci
			}
		case SkillCompletionValue:
			if v.Name == name {
				return ci
			}
		}
	}
	return nil
}

// SetItems sets the files and MCP resources and rebuilds the merged list.
func (c *Completions) SetItems(files []FileCompletionValue, resources []ResourceCompletionValue) {
	items := make([]list.FilterableItem, 0, len(files)+len(resources))

	// Add files first.
	for _, file := range files {
		item := NewCompletionItem(
			file.Path,
			file,
			c.normalStyle,
			c.focusedStyle,
			c.matchStyle,
		)
		items = append(items, item)
	}

	// Add MCP resources.
	for _, resource := range resources {
		item := NewCompletionItem(
			resource.MCPName+"/"+cmp.Or(resource.Title, resource.URI),
			resource,
			c.normalStyle,
			c.focusedStyle,
			c.matchStyle,
		)
		items = append(items, item)
	}

	c.open = true
	c.query = ""
	c.allItems = items
	c.slashCard = false
	c.filtered = append([]list.FilterableItem(nil), items...)
	c.list.SetReverse(true)
	c.heightLimit = maxHeight
	c.list.SetItems(c.filtered...)
	c.list.SetFilter("")
	c.list.Focus()

	c.width = maxWidth
	c.height = ordered.Clamp(len(items), int(minHeight), c.heightLimit)
	c.list.SetSize(c.width, c.height)
	c.selectFirstSelectable()
	c.list.ScrollToSelected()

	c.updateSize()
}

// Close closes the completions popup.
func (c *Completions) Close() {
	c.open = false
}

// Filter filters the completions with the given query.
func (c *Completions) Filter(query string) {
	if !c.open {
		return
	}

	if query == c.query {
		return
	}

	c.query = query
	c.applyNamePriorityFilter(query)

	c.updateSize()
}

func (c *Completions) applyNamePriorityFilter(query string) {
	if query == "" {
		c.showAllSlashItems()
		return
	}
	if c.slashCard {
		c.applySlashFilter(query)
		return
	}

	// Match against every item once and set the list items once, with the
	// final order. The list's own filter is bypassed: the popup renders the
	// list directly, so nothing re-filters it.
	matches := fuzzy.FindFrom(query, list.FilterableItemsSource(c.allItems))

	// Rank each match once up front rather than inside the comparator.
	type rankedItem struct {
		item list.FilterableItem
		tier int
	}
	queryLower := strings.ToLower(strings.TrimSpace(query))
	ranked := make([]rankedItem, len(matches))
	for i, match := range matches {
		item := c.allItems[match.Index]
		if ms, ok := item.(list.MatchSettable); ok {
			ms.SetMatch(match)
		}
		ranked[i] = rankedItem{item: item, tier: namePriorityTier(item.Filter(), queryLower)}
	}
	// Stable, so fuzzy score order is kept within a tier.
	slices.SortStableFunc(ranked, func(a, b rankedItem) int {
		return a.tier - b.tier
	})

	filtered := make([]list.FilterableItem, len(ranked))
	for i, r := range ranked {
		filtered[i] = r.item
	}
	c.buildFiltered(filtered)
	c.updateSlashState()
}

// showAllSlashItems rebuilds the empty-query slash list with recent entries
// first, then every base command and skill.
func (c *Completions) showAllSlashItems() {
	matched := make([]list.FilterableItem, 0, len(c.recentItems)+len(c.allItems))
	for _, item := range c.allItems {
		if ms, ok := item.(list.MatchSettable); ok {
			ms.SetMatch(fuzzy.Match{})
		}
	}
	for _, ci := range c.recentItems {
		ci.SetMatch(fuzzy.Match{})
		matched = append(matched, ci)
	}
	matched = append(matched, c.allItems...)
	c.buildFiltered(matched)
	c.updateSlashState()
}

// applySlashFilter filters slash entries by an anchored fuzzy match on the
// command or skill name (or one of its aliases). The first query character
// must match the first name character; later characters match in order, so
// descriptions and unrelated substrings never pull in unrelated entries.
func (c *Completions) applySlashFilter(query string) {
	q := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(query), "/"))
	if q == "" {
		c.showAllSlashItems()
		return
	}
	qRunes := []rune(strings.ToLower(q))

	type slashCandidate struct {
		item  *CompletionItem
		match fuzzy.Match
		tier  int
		span  int
		order int
	}
	candidates := make([]slashCandidate, 0, len(c.allItems))
	for order, it := range c.allItems {
		ci, ok := it.(*CompletionItem)
		if !ok || ci.slash == nil {
			continue
		}
		name := strings.TrimPrefix(ci.slash.name, "/")
		slashOffset := 0
		if strings.HasPrefix(ci.slash.name, "/") {
			slashOffset = 1
		}
		if positions, span, ok := prefixFuzzyMatch(name, qRunes); ok {
			tier := 4 // fuzzy canonical name
			switch {
			case strings.EqualFold(name, q):
				tier = 0 // exact command/skill name
			case span == len(qRunes):
				tier = 2 // contiguous name prefix
			}
			indexes := make([]int, len(positions))
			for i, pos := range positions {
				indexes[i] = pos + slashOffset
			}
			candidates = append(candidates, slashCandidate{
				item: ci,
				match: fuzzy.Match{
					Str:            ci.text,
					Index:          order,
					Score:          -span,
					MatchedIndexes: indexes,
				},
				tier:  tier,
				span:  span,
				order: order,
			})
			continue
		}
		for _, alias := range ci.slash.aliases {
			if alias == "" {
				continue
			}
			_, span, ok := prefixFuzzyMatch(alias, qRunes)
			if !ok {
				continue
			}
			tier := 5 // fuzzy alias
			switch {
			case strings.EqualFold(alias, q):
				tier = 1 // exact alias
			case span == len(qRunes):
				tier = 3 // contiguous alias prefix
			}
			candidates = append(candidates, slashCandidate{
				item: ci,
				match: fuzzy.Match{
					Str:   ci.text,
					Index: order,
					Score: -span,
				},
				tier:  tier,
				span:  span,
				order: order,
			})
			break
		}
	}

	// Typo fallback: an anchored prefix match finds nothing when the query
	// has a small typo (transposed letters, one dropped character). Fall
	// back to a small edit distance against command and skill names and
	// aliases, ranked below any normal match.
	if len(candidates) == 0 && !c.slashArgs && len(qRunes) >= 3 {
		for order, it := range c.allItems {
			ci, ok := it.(*CompletionItem)
			if !ok || ci.slash == nil {
				continue
			}
			best := 0
			check := func(s string) {
				if s == "" {
					return
				}
				dist := damerauLevenshtein(strings.ToLower(s), strings.ToLower(q))
				if dist <= 0 || dist > maxSlashTypoDistance {
					return
				}
				// Three-letter queries within two substitutions of an
				// unrelated short name are noise ("son" vs "foo").
				if len(qRunes) < 4 && dist > 1 {
					return
				}
				if best == 0 || dist < best {
					best = dist
				}
			}
			check(strings.TrimPrefix(ci.slash.name, "/"))
			for _, alias := range ci.slash.aliases {
				check(alias)
			}
			if best == 0 {
				continue
			}
			candidates = append(candidates, slashCandidate{
				item: ci,
				match: fuzzy.Match{
					Str:   ci.text,
					Index: order,
					Score: -best,
				},
				tier:  10,
				span:  best,
				order: order,
			})
		}
	}

	slices.SortStableFunc(candidates, func(a, b slashCandidate) int {
		if n := cmp.Compare(a.tier, b.tier); n != 0 {
			return n
		}
		if n := cmp.Compare(a.span, b.span); n != 0 {
			return n
		}
		return cmp.Compare(a.order, b.order)
	})

	filtered := make([]list.FilterableItem, len(candidates))
	for i, cand := range candidates {
		cand.item.SetMatch(cand.match)
		filtered[i] = cand.item
	}
	c.buildFiltered(filtered)
	c.updateSlashState()
}

// maxSlashTypoDistance is the largest edit distance a slash query may be
// from a name for the typo fallback to suggest it.
const maxSlashTypoDistance = 2

// damerauLevenshtein returns the optimal string alignment distance between
// a and b (insertions, deletions, substitutions and adjacent
// transpositions each cost one). Inputs are compared in runes.
func damerauLevenshtein(a, b string) int {
	ar, br := []rune(a), []rune(b)
	la, lb := len(ar), len(br)
	if la == 0 {
		return lb
	}
	if lb == 0 {
		return la
	}
	prev2 := make([]int, lb+1)
	prev := make([]int, lb+1)
	cur := make([]int, lb+1)
	for j := 0; j <= lb; j++ {
		prev[j] = j
	}
	for i := 1; i <= la; i++ {
		cur[0] = i
		for j := 1; j <= lb; j++ {
			cost := 1
			if ar[i-1] == br[j-1] {
				cost = 0
			}
			v := min(
				prev[j]+1,      // deletion
				cur[j-1]+1,     // insertion
				prev[j-1]+cost, // substitution
			)
			if i > 1 && j > 1 && ar[i-1] == br[j-2] && ar[i-2] == br[j-1] {
				v = min(v, prev2[j-2]+1) // adjacent transposition
			}
			cur[j] = v
		}
		prev2, prev, cur = prev, cur, prev2
	}
	return prev[lb]
}

// prefixFuzzyMatch matches query as a case-insensitive anchored fuzzy
// subsequence of s: the first query rune must match s[0], and the remaining
// runes must appear in order after it. It returns the matched byte positions
// in s and the matched rune span (for ranking tighter matches first).
func prefixFuzzyMatch(s string, query []rune) (positions []int, span int, ok bool) {
	if s == "" || len(query) == 0 {
		return nil, 0, false
	}
	runes := []rune(s)
	byteOffsets := make([]int, 0, len(runes))
	for i := range s {
		byteOffsets = append(byteOffsets, i)
	}
	if unicode.ToLower(runes[0]) != query[0] {
		return nil, 0, false
	}
	matched := make([]int, 1, len(query))
	matched[0] = 0
	si := 1
	for qi := 1; qi < len(query); qi++ {
		found := false
		for si < len(runes) {
			if unicode.ToLower(runes[si]) == query[qi] {
				matched = append(matched, si)
				si++
				found = true
				break
			}
			si++
		}
		if !found {
			return nil, 0, false
		}
	}
	positions = make([]int, len(matched))
	for i, ri := range matched {
		positions[i] = byteOffsets[ri]
	}
	return positions, matched[len(matched)-1] - matched[0] + 1, true
}

// buildFiltered installs the display list, inserting section headings for
// grouped items (in order of first appearance in allItems) while leaving
// ungrouped lists unchanged.
func (c *Completions) buildFiltered(matched []list.FilterableItem) {
	var sections []string
	if c.slashCard {
		if c.slashArgs {
			sections = []string{slashSectionArgs}
		} else {
			sections = []string{slashSectionRecent, slashSectionCommands, slashSectionSkills}
		}
	} else {
		seen := make(map[string]struct{})
		for _, it := range c.allItems {
			ci, ok := it.(*CompletionItem)
			if !ok || ci.section == "" {
				continue
			}
			if _, dup := seen[ci.section]; dup {
				continue
			}
			seen[ci.section] = struct{}{}
			sections = append(sections, ci.section)
		}
	}
	if len(sections) == 0 {
		c.filtered = matched
		c.list.SetItems(c.filtered...)
		return
	}

	groups := make(map[string][]list.FilterableItem, len(sections))
	var ungrouped []list.FilterableItem
	for _, it := range matched {
		ci, ok := it.(*CompletionItem)
		if !ok {
			continue
		}
		if ci.section == "" {
			ungrouped = append(ungrouped, it)
			continue
		}
		groups[ci.section] = append(groups[ci.section], it)
	}
	display := make([]list.FilterableItem, 0, len(matched)+len(sections))
	for _, title := range sections {
		items := groups[title]
		if len(items) == 0 {
			continue
		}
		var header list.FilterableItem
		if c.slashCard {
			header = newSlashSectionHeaderItem(title, c.slashStyles)
		} else {
			header = newSectionHeaderItem(title, c.normalStyle)
		}
		display = append(display, header)
		display = append(display, items...)
	}
	display = append(display, ungrouped...)
	c.filtered = display
	c.list.SetItems(display...)
}

func namePriorityTier(path, queryLower string) int {
	if queryLower == "" {
		return tierFallback
	}

	pathLower := strings.ToLower(path)
	baseLower := strings.ToLower(filepath.Base(strings.ReplaceAll(path, `\`, `/`)))
	stemLower := strings.TrimSuffix(baseLower, filepath.Ext(baseLower))
	for _, rule := range namePriorityRules {
		if rule.match(pathLower, baseLower, stemLower, queryLower) {
			return rule.tier
		}
	}
	return tierFallback
}

// hasPathSegment reports whether queryLower is one of the '/' or '\'
// separated segments of pathLower. Empty segments never match.
func hasPathSegment(pathLower, queryLower string) bool {
	if queryLower == "" {
		return false
	}
	for rest := pathLower; ; {
		i := strings.IndexAny(rest, `/\`)
		seg := rest
		if i >= 0 {
			seg = rest[:i]
		}
		if seg == queryLower {
			return true
		}
		if i < 0 {
			return false
		}
		rest = rest[i+1:]
	}
}

func (c *Completions) updateSize() {
	if c.slashCard {
		width := slashCardWidth
		if c.maxWidth > 0 {
			width = min(width, c.maxWidth)
		}
		c.width = max(4, width)

		maxRows := maxSlashRows
		if c.maxHeight > 0 {
			maxRows = max(1, c.maxHeight-slashCardChrome)
		}
		if len(c.filtered) == 0 {
			c.height = 1
		} else {
			c.height = ordered.Clamp(len(c.filtered), int(minHeight), maxRows)
		}
		c.updateSlashState()
		c.list.SetSize(max(0, c.width-2), max(0, c.height))
		c.selectFirstSelectable()
		c.list.ScrollToSelected()
		return
	}

	items := c.filtered
	start, end := c.list.VisibleItemIndices()
	width := 0
	for i := start; i <= end; i++ {
		item := c.list.ItemAt(i)
		if item == nil {
			continue
		}
		s := item.(interface{ Text() string }).Text()
		width = max(width, ansi.StringWidth(s))
	}
	c.width = ordered.Clamp(width+2, int(minWidth), int(maxWidth))
	c.height = ordered.Clamp(len(items), int(minHeight), c.heightLimit)
	c.list.SetSize(c.width, c.height)
	c.selectFirstSelectable()
	c.list.ScrollToSelected()
}

// selectFirstSelectable selects the first entry that carries a value,
// skipping section headings.
func (c *Completions) selectFirstSelectable() {
	for i, item := range c.filtered {
		if _, ok := item.(*CompletionItem); ok {
			c.list.SetSelected(i)
			return
		}
	}
	c.list.SetSelected(-1)
}

// updateSlashState widens the shared name column for the visible entries
// and refreshes each row's inline action badge for the current query.
func (c *Completions) updateSlashState() {
	if !c.slashCard {
		return
	}
	nameCol := slashNameColumn
	for _, item := range c.filtered {
		ci, ok := item.(*CompletionItem)
		if !ok || ci.slash == nil {
			continue
		}
		nameCol = max(nameCol, ansi.StringWidth(ci.slash.name))
	}
	apply := func(item *CompletionItem) {
		if item.slash == nil {
			return
		}
		item.slash.nameCol = nameCol
		item.slash.action = c.slashActionFor(item)
	}
	for _, item := range c.allItems {
		if ci, ok := item.(*CompletionItem); ok {
			apply(ci)
		}
	}
	for _, ci := range c.recentItems {
		apply(ci)
	}
}

// slashActionFor returns the inline action badge for an item given the
// current query: an exact argument/name executes; otherwise the label names
// the insertion action.
func (c *Completions) slashActionFor(ci *CompletionItem) string {
	query := strings.TrimSpace(c.query)
	switch v := ci.Value().(type) {
	case SlashArgumentCompletionValue:
		if query != "" && strings.EqualFold(v.Value, query) {
			return "执行"
		}
		return "补全"
	case SlashCommandCompletionValue:
		if query != "" && slashNameExact(v, query) {
			return "执行"
		}
		return "插入"
	case SkillCompletionValue:
		if query != "" && strings.EqualFold(v.Name, query) {
			return "执行"
		}
		return "插入"
	}
	return ""
}

func slashNameExact(v SlashCommandCompletionValue, query string) bool {
	if strings.EqualFold(v.Name, query) {
		return true
	}
	for _, alias := range v.Aliases {
		if alias != "" && strings.EqualFold(alias, query) {
			return true
		}
	}
	return false
}

// selectedSelectable reports whether the current selection is a completion
// entry rather than a heading.
func (c *Completions) selectedSelectable() bool {
	idx := c.list.Selected()
	if idx < 0 || idx >= len(c.filtered) {
		return false
	}
	_, ok := c.filtered[idx].(*CompletionItem)
	return ok
}

// HasItems returns whether there are visible items.
func (c *Completions) HasItems() bool {
	return len(c.filtered) > 0
}

// Update handles key events for the completions.
func (c *Completions) Update(msg tea.KeyPressMsg) (tea.Msg, bool) {
	if !c.open {
		return nil, false
	}

	switch {
	case key.Matches(msg, c.keyMap.Up):
		c.selectPrev()
		return nil, true

	case key.Matches(msg, c.keyMap.Down):
		c.selectNext()
		return nil, true

	case key.Matches(msg, c.keyMap.PageUp):
		c.moveSelectionPage(-1)
		return nil, true

	case key.Matches(msg, c.keyMap.PageDown):
		c.moveSelectionPage(1)
		return nil, true

	case key.Matches(msg, c.keyMap.Home):
		c.selectFirstSelectable()
		c.list.ScrollToSelected()
		return nil, true

	case key.Matches(msg, c.keyMap.End):
		c.selectLastSelectable()
		c.list.ScrollToSelected()
		return nil, true

	case key.Matches(msg, c.keyMap.NextSection):
		c.selectAdjacentSection(1)
		return nil, true

	case key.Matches(msg, c.keyMap.PrevSection):
		c.selectAdjacentSection(-1)
		return nil, true

	case key.Matches(msg, c.keyMap.UpInsert):
		c.selectPrev()
		return c.selectCurrent(true, false), true

	case key.Matches(msg, c.keyMap.DownInsert):
		c.selectNext()
		return c.selectCurrent(true, false), true

	case key.Matches(msg, c.keyMap.Select):
		if !c.HasItems() {
			// Nothing to select: close and let the key fall through to the
			// editor instead of swallowing it.
			c.Close()
			return nil, false
		}
		return c.selectCurrent(false, c.selectedExactMatch()), true

	case key.Matches(msg, c.keyMap.Insert):
		if !c.HasItems() {
			c.Close()
			return nil, false
		}
		return c.selectCurrent(false, false), true

	case key.Matches(msg, c.keyMap.Cancel):
		c.Close()
		return ClosedMsg{}, true
	}

	return nil, false
}

// selectPrev selects the previous item with circular navigation.
func (c *Completions) selectPrev() {
	if len(c.filtered) == 0 {
		return
	}
	for range len(c.filtered) {
		if !c.list.SelectPrev() {
			c.list.WrapToEnd()
		}
		if c.selectedSelectable() {
			break
		}
	}
	if !c.selectedSelectable() {
		c.selectFirstSelectable()
	}
	c.list.ScrollToSelected()
}

// selectNext selects the next item with circular navigation.
func (c *Completions) selectNext() {
	if len(c.filtered) == 0 {
		return
	}
	for range len(c.filtered) {
		if !c.list.SelectNext() {
			c.list.WrapToStart()
		}
		if c.selectedSelectable() {
			break
		}
	}
	if !c.selectedSelectable() {
		c.selectFirstSelectable()
	}
	c.list.ScrollToSelected()
}

// selectLastSelectable selects the last completion entry, skipping headings.
func (c *Completions) selectLastSelectable() {
	for i := len(c.filtered) - 1; i >= 0; i-- {
		if _, ok := c.filtered[i].(*CompletionItem); ok {
			c.list.SetSelected(i)
			return
		}
	}
	c.list.SetSelected(-1)
}

// moveSelectionPage moves the selection by one page in direction dir (-1 up,
// 1 down), skipping non-selectable headings.
func (c *Completions) moveSelectionPage(dir int) {
	steps := max(1, c.height-1)
	for range steps {
		if dir < 0 {
			c.selectPrev()
		} else {
			c.selectNext()
		}
	}
}

// MoveSelection moves the selection by delta selectable entries. Positive
// values move down; negative values move up. It is used for mouse wheel
// scrolling over the slash card.
func (c *Completions) MoveSelection(delta int) {
	if !c.open || delta == 0 {
		return
	}
	steps := delta
	if steps < 0 {
		steps = -steps
	}
	steps = max(1, steps)
	for range steps {
		if delta > 0 {
			c.selectNext()
		} else {
			c.selectPrev()
		}
	}
}

// ClickRow selects the visible content row at the given offset from the top
// of the slash card's content area and returns the resulting selection
// message, if any.
func (c *Completions) ClickRow(row int) tea.Msg {
	if !c.open || !c.slashCard || row < 0 {
		return nil
	}
	start, end := c.list.VisibleItemIndices()
	if row > end-start {
		return nil
	}
	idx := start + row
	if idx < 0 || idx >= len(c.filtered) {
		return nil
	}
	if _, ok := c.filtered[idx].(*CompletionItem); !ok {
		return nil
	}
	c.list.SetSelected(idx)
	return c.selectCurrent(false, c.selectedExactMatch())
}

// selectAdjacentSection jumps to the first selectable item of the next or
// previous section, wrapping around. It is a no-op when there is only one
// section or no selection.
func (c *Completions) selectAdjacentSection(dir int) {
	if !c.selectedSelectable() {
		return
	}
	current, ok := c.filtered[c.list.Selected()].(*CompletionItem)
	if !ok {
		return
	}
	var sections []string
	seen := make(map[string]struct{})
	for _, item := range c.filtered {
		ci, ok := item.(*CompletionItem)
		if !ok {
			continue
		}
		if _, dup := seen[ci.section]; dup {
			continue
		}
		seen[ci.section] = struct{}{}
		sections = append(sections, ci.section)
	}
	if len(sections) < 2 {
		return
	}
	idx := slices.Index(sections, current.section)
	if idx < 0 {
		return
	}
	next := (idx + dir + len(sections)) % len(sections)
	if next == idx {
		return
	}
	target := sections[next]
	for i, item := range c.filtered {
		ci, ok := item.(*CompletionItem)
		if ok && ci.section == target {
			c.list.SetSelected(i)
			c.list.ScrollToSelected()
			return
		}
	}
}

// selectedExactMatch reports whether the current query exactly names the
// selected slash command (or one of its aliases) or skill.
func (c *Completions) selectedExactMatch() bool {
	if !c.selectedSelectable() {
		return false
	}
	item, ok := c.filtered[c.list.Selected()].(*CompletionItem)
	if !ok {
		return false
	}
	query := strings.TrimSpace(c.query)
	if query == "" {
		return false
	}
	switch v := item.Value().(type) {
	case SlashCommandCompletionValue:
		if strings.EqualFold(v.Name, query) {
			return true
		}
		for _, alias := range v.Aliases {
			if strings.EqualFold(alias, query) {
				return true
			}
		}
	case SkillCompletionValue:
		return strings.EqualFold(v.Name, query)
	case SlashArgumentCompletionValue:
		return strings.EqualFold(v.Value, query)
	}
	return false
}

// selectCurrent returns a command with the currently selected item.
func (c *Completions) selectCurrent(keepOpen, execute bool) tea.Msg {
	items := c.filtered
	if len(items) == 0 {
		return nil
	}

	selected := c.list.Selected()
	if selected < 0 || selected >= len(items) {
		return nil
	}

	item, ok := items[selected].(*CompletionItem)
	if !ok {
		return nil
	}

	if !keepOpen {
		c.open = false
	}

	switch item := item.Value().(type) {
	case ResourceCompletionValue:
		return SelectionMsg[ResourceCompletionValue]{
			Value:    item,
			KeepOpen: keepOpen,
			Execute:  execute,
		}
	case FileCompletionValue:
		return SelectionMsg[FileCompletionValue]{
			Value:    item,
			KeepOpen: keepOpen,
			Execute:  execute,
		}
	case SkillCompletionValue:
		return SelectionMsg[SkillCompletionValue]{
			Value:    item,
			KeepOpen: keepOpen,
			Execute:  execute,
		}
	case SlashCommandCompletionValue:
		return SelectionMsg[SlashCommandCompletionValue]{
			Value:    item,
			KeepOpen: keepOpen,
			Execute:  execute,
		}
	case SlashArgumentCompletionValue:
		return SelectionMsg[SlashArgumentCompletionValue]{
			Value:    item,
			KeepOpen: keepOpen,
			Execute:  execute,
		}
	default:
		return nil
	}
}

// Render renders the completions popup.
func (c *Completions) Render() string {
	if !c.open {
		return ""
	}
	if c.slashCard {
		return c.renderSlashCard()
	}

	items := c.filtered
	if len(items) == 0 {
		return ""
	}
	return c.list.List.Render()
}

// loadFiles lists the files under the working directory, with the open ones
// that are listed first, in the order given.
func loadFiles(depth, limit int, open []string) []FileCompletionValue {
	files, _, _ := fsext.ListDirectory(".", nil, depth, limit)
	slices.Sort(files)
	for i, file := range files {
		files[i] = filepath.ToSlash(filepath.Clean(file))
	}
	listed := make(map[string]bool, len(files))
	for _, file := range files {
		listed[file] = true
	}
	result := make([]FileCompletionValue, 0, len(files))
	added := make(map[string]bool, len(open))
	for _, path := range open {
		rel := relativePath(path)
		if listed[rel] && !added[rel] {
			added[rel] = true
			result = append(result, FileCompletionValue{Path: rel})
		}
	}
	for _, file := range files {
		if !added[file] {
			result = append(result, FileCompletionValue{Path: file})
		}
	}
	return result
}

// relativePath returns path relative to the working directory, with slashes,
// or "" when it is outside of it.
func relativePath(path string) string {
	if !filepath.IsAbs(path) {
		return filepath.ToSlash(filepath.Clean(path))
	}
	wd, err := os.Getwd()
	if err != nil {
		return ""
	}
	rel, err := filepath.Rel(wd, path)
	if err != nil || strings.HasPrefix(rel, "..") {
		return ""
	}
	return filepath.ToSlash(rel)
}

func loadMCPResources() []ResourceCompletionValue {
	var resources []ResourceCompletionValue
	for mcpName, mcpResources := range mcp.Resources() {
		for _, r := range mcpResources {
			resources = append(resources, ResourceCompletionValue{
				MCPName:  mcpName,
				URI:      r.URI,
				Title:    r.Name,
				MIMEType: r.MIMEType,
			})
		}
	}
	return resources
}
