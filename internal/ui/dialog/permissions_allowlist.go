package dialog

import (
	"strings"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/crush/internal/ui/common"
	uv "github.com/charmbracelet/ultraviolet"
)

// PermissionsAllowlistID is the identifier for the allowlist dialog.
const PermissionsAllowlistID = "permissions_allowlist"

// AllowlistKind says which config list an allowlist entry lives in.
type AllowlistKind int

const (
	// AllowlistKindTool is an entry of permissions.allowed_tools.
	AllowlistKindTool AllowlistKind = iota
	// AllowlistKindSafeCommand is an entry of permissions.safe_commands.
	AllowlistKindSafeCommand
)

// String returns the row's kind label.
func (k AllowlistKind) String() string {
	if k == AllowlistKindSafeCommand {
		return "安全命令"
	}
	return "免确认工具"
}

// AllowlistEntry is one persisted permission exception.
type AllowlistEntry struct {
	Kind  AllowlistKind
	Value string
}

// ActionRemoveAllowlistEntry asks the UI to drop an entry from the config
// allowlist.
type ActionRemoveAllowlistEntry struct {
	Kind  AllowlistKind
	Value string
}

// PermissionsAllowlist lists the configured permission exceptions and lets
// the user remove one. It edits the global config, which is the same list
// the permission service reads, so a removal applies to the next tool call.
type PermissionsAllowlist struct {
	toggleWindow
	com     *common.Common
	entries []AllowlistEntry
	width   int
	help    help.Model
	keyMap  struct {
		UpDown key.Binding
		Up     key.Binding
		Down   key.Binding
		Remove key.Binding
		Close  key.Binding
	}
}

var (
	_ Dialog      = (*PermissionsAllowlist)(nil)
	_ help.KeyMap = (*PermissionsAllowlist)(nil)
)

// NewPermissionsAllowlist creates the allowlist dialog from the configured
// entries.
func NewPermissionsAllowlist(com *common.Common, entries []AllowlistEntry) *PermissionsAllowlist {
	d := &PermissionsAllowlist{
		toggleWindow: toggleWindow{maxRows: maxVisibleToggleRows},
		com:          com,
		entries:      entries,
	}
	d.help = help.New()
	d.help.Styles = com.Styles.DialogHelpStyles()
	d.keyMap.UpDown = upDownKey("选择")
	d.keyMap.Up = key.NewBinding(
		key.WithKeys("up", "k"),
		key.WithHelp("↑/k", "上"),
	)
	d.keyMap.Down = key.NewBinding(
		key.WithKeys("down", "j"),
		key.WithHelp("↓/j", "下"),
	)
	d.keyMap.Remove = key.NewBinding(
		key.WithKeys("d", "delete", "backspace", "ctrl+x"),
		key.WithHelp("d", "移除"),
	)
	d.keyMap.Close = CloseKey
	d.syncKeys()
	return d
}

// ID implements [Dialog].
func (*PermissionsAllowlist) ID() string {
	return PermissionsAllowlistID
}

// Entries returns the entries currently shown.
func (d *PermissionsAllowlist) Entries() []AllowlistEntry {
	return d.entries
}

// Remove drops the entry at index i and keeps the cursor in range.
func (d *PermissionsAllowlist) Remove(i int) {
	if i < 0 || i >= len(d.entries) {
		return
	}
	d.entries = append(d.entries[:i], d.entries[i+1:]...)
	if d.cursor >= len(d.entries) {
		d.cursor = max(0, len(d.entries)-1)
	}
	d.syncKeys()
}

// SetEntries replaces the rows, e.g. after the config reloads.
func (d *PermissionsAllowlist) SetEntries(entries []AllowlistEntry) {
	d.entries = entries
	if d.cursor >= len(d.entries) {
		d.cursor = max(0, len(d.entries)-1)
	}
	d.syncKeys()
}

func (d *PermissionsAllowlist) syncKeys() {
	hasRows := len(d.entries) > 0
	d.keyMap.UpDown.SetEnabled(hasRows)
	d.keyMap.Remove.SetEnabled(hasRows)
}

// HandleMsg implements [Dialog].
func (d *PermissionsAllowlist) HandleMsg(msg tea.Msg) Action {
	msgKey, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return nil
	}
	switch {
	case key.Matches(msgKey, d.keyMap.Up):
		d.cursorUp(len(d.entries))
	case key.Matches(msgKey, d.keyMap.Down):
		d.cursorDown(len(d.entries))
	case key.Matches(msgKey, d.keyMap.Remove):
		if d.cursor < 0 || d.cursor >= len(d.entries) {
			return nil
		}
		entry := d.entries[d.cursor]
		d.Remove(d.cursor)
		return ActionRemoveAllowlistEntry{Kind: entry.Kind, Value: entry.Value}
	case key.Matches(msgKey, d.keyMap.Close):
		return ActionClose{}
	}
	return nil
}

// ShortHelp implements [help.KeyMap].
func (d *PermissionsAllowlist) ShortHelp() []key.Binding {
	return dialogHelp(d.keyMap.Remove, d.keyMap.Close, d.keyMap.UpDown)
}

// FullHelp implements [help.KeyMap].
func (d *PermissionsAllowlist) FullHelp() [][]key.Binding {
	return [][]key.Binding{d.ShortHelp()}
}

// Draw implements [Dialog].
func (d *PermissionsAllowlist) Draw(scr uv.Screen, area uv.Rectangle) *tea.Cursor {
	t := d.com.Styles
	d.width = max(0, min(minToggleDialogWidth, area.Dx()-t.Dialog.View.GetHorizontalBorderSize()))
	DrawCenter(scr, area, d.fit(len(d.entries), area.Dy(), d.render))
	return nil
}

func (d *PermissionsAllowlist) render() string {
	t := d.com.Styles
	rc := NewRenderContext(t, d.width)
	rc.Title = "权限白名单"
	rc.AddPart(d.innerContent())
	rc.Help = renderDialogHelp(t, &d.help, d, d.width-t.Dialog.View.GetHorizontalFrameSize())
	return rc.Render()
}

func (d *PermissionsAllowlist) innerContent() string {
	t := d.com.Styles
	innerWidth := d.width - t.Dialog.View.GetHorizontalFrameSize()
	if len(d.entries) == 0 {
		return toggleEmptyState(t, "白名单为空。对话中选「始终允许」即可加入。", innerWidth)
	}

	first, visible := d.span(len(d.entries))
	last := min(len(d.entries), first+visible)
	rowWidth := max(0, innerWidth-2)
	if len(d.entries) > visible {
		rowWidth = max(0, rowWidth-scrollbarColumnWidth)
	}

	lines := make([]string, 0, visible)
	for i := first; i < last; i++ {
		entry := d.entries[i]
		kind := entry.Kind.String()
		name, kindText := fitToggleRow(entry.Value, kind, rowWidth)
		gap := strings.Repeat(" ", max(1, rowWidth-2-lipgloss.Width(name)-lipgloss.Width(kindText)))
		if i == d.cursor {
			lines = append(lines, t.Dialog.SelectedItem.Render("✓ "+name+gap+kindText))
			continue
		}
		line := t.Resource.OnlineIcon.Render("✓") + " " + t.Dialog.NormalItem.UnsetPadding().Render(name) + gap + t.Dialog.SecondaryText.Render(kindText)
		lines = append(lines, lipgloss.NewStyle().Padding(0, 1).Render(line))
	}
	return joinToggleRows(t, lines, len(d.entries), visible, first)
}
