package completions

import (
	"cmp"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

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

	// The slash card shows at most 9 content rows, plus its top border,
	// footer, and bottom border, for 12 lines total.
	maxSlashRows    = 9
	slashCardWidth  = 68
	slashCardChrome = 3

	slashSectionCommands = "命令"
	slashSectionSkills   = "技能"

	tierExactName = iota
	tierPrefixName
	tierPathSegment
	tierFallback
)

// SelectionMsg is sent when a completion is selected.
type SelectionMsg[T any] struct {
	Value    T
	KeepOpen bool // If true, insert without closing.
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
		if len(c.filtered) == 0 {
			return c.width, 0
		}
		return c.width, c.height + slashCardChrome
	}
	visible := len(c.filtered)
	return c.width, min(visible, c.height)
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
// skills, grouped under section headings. Commands are listed first.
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
			styles:      c.slashStyles,
		}
		items = append(items, item)
	}

	c.open = true
	c.query = ""
	c.allItems = items
	c.slashCard = true
	c.list.SetReverse(false)
	c.buildFiltered(append([]list.FilterableItem(nil), items...))
	c.list.SetFilter("")
	c.list.Focus()
	c.updateSize()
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
		c.buildFiltered(append([]list.FilterableItem(nil), c.allItems...))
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
}

// buildFiltered installs the display list, inserting section headings for
// grouped items (in order of first appearance in allItems) while leaving
// ungrouped lists unchanged.
func (c *Completions) buildFiltered(matched []list.FilterableItem) {
	var sections []string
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
	headerCount := 0
	for _, title := range sections {
		items := groups[title]
		if len(items) == 0 {
			continue
		}
		var header list.FilterableItem
		if c.slashCard {
			header = newSlashSectionHeaderItem(title, c.slashStyles, headerCount > 0)
		} else {
			header = newSectionHeaderItem(title, c.normalStyle)
		}
		headerCount++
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
		c.width = slashCardWidth
		c.height = ordered.Clamp(len(c.filtered), int(minHeight), maxSlashRows)
		c.list.SetSize(c.width-2, c.height)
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

	case key.Matches(msg, c.keyMap.UpInsert):
		c.selectPrev()
		return c.selectCurrent(true), true

	case key.Matches(msg, c.keyMap.DownInsert):
		c.selectNext()
		return c.selectCurrent(true), true

	case key.Matches(msg, c.keyMap.Select):
		if !c.HasItems() {
			// Nothing to select: close and let the key fall through to the
			// editor instead of swallowing it.
			c.Close()
			return nil, false
		}
		return c.selectCurrent(false), true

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

// selectCurrent returns a command with the currently selected item.
func (c *Completions) selectCurrent(keepOpen bool) tea.Msg {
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
		}
	case FileCompletionValue:
		return SelectionMsg[FileCompletionValue]{
			Value:    item,
			KeepOpen: keepOpen,
		}
	case SkillCompletionValue:
		return SelectionMsg[SkillCompletionValue]{
			Value:    item,
			KeepOpen: keepOpen,
		}
	case SlashCommandCompletionValue:
		return SelectionMsg[SlashCommandCompletionValue]{
			Value:    item,
			KeepOpen: keepOpen,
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

	items := c.filtered
	if len(items) == 0 {
		return ""
	}
	if c.slashCard {
		return c.renderSlashCard()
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
