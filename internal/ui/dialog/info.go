package dialog

import (
	"strings"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/crush/internal/ui/common"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

const (
	// InfoID is the identifier for the read-only info dialog.
	InfoID = "info"
	// UsageInfoID identifies the /usage quota dialog so background quota
	// refreshes can update its rows in place.
	UsageInfoID = "usage-info"
	// ContextInfoID identifies the /context dialog so session and config
	// changes can keep its token meter current while it is open.
	ContextInfoID = "context-info"
)

// infoDialogMaxWidth caps the info dialog so rows stay readable.
const infoDialogMaxWidth = 68

// InfoRow is one labeled value shown in an Info dialog. An empty Label
// renders Value as a full-width line.
type InfoRow struct {
	Label string
	Value string
}

// Info is a small read-only dialog that shows labeled rows until the user
// dismisses it.
type Info struct {
	com    *common.Common
	id     string
	title  string
	rows   []InfoRow
	help   help.Model
	keyMap struct {
		Close,
		Select key.Binding
	}
}

var (
	_ Dialog      = (*Info)(nil)
	_ help.KeyMap = (*Info)(nil)
)

// NewInfo creates a read-only info dialog with the given title and rows.
func NewInfo(com *common.Common, title string, rows []InfoRow) *Info {
	return NewInfoWithID(com, InfoID, title, rows)
}

// NewInfoWithID creates a read-only info dialog with a custom identifier so
// callers can find and update it while it stays open.
func NewInfoWithID(com *common.Common, id, title string, rows []InfoRow) *Info {
	if id == "" {
		id = InfoID
	}
	i := &Info{
		com:   com,
		id:    id,
		title: title,
		rows:  rows,
	}
	i.help = help.New()
	i.help.Styles = com.Styles.DialogHelpStyles()
	i.keyMap.Close = CloseKey
	i.keyMap.Select = key.NewBinding(
		key.WithKeys("enter"),
		key.WithHelp("enter", "关闭"),
	)
	return i
}

// ID implements [Dialog].
func (i *Info) ID() string { return i.id }

// SetRows replaces the dialog's content rows, used when background data
// arrives while the dialog is open.
func (i *Info) SetRows(rows []InfoRow) {
	i.rows = rows
}

// HandleMsg implements [Dialog].
func (i *Info) HandleMsg(msg tea.Msg) Action {
	if km, ok := msg.(tea.KeyPressMsg); ok && key.Matches(km, i.keyMap.Close, i.keyMap.Select) {
		return ActionClose{}
	}
	return nil
}

// ShortHelp implements [help.KeyMap].
func (i *Info) ShortHelp() []key.Binding {
	return dialogHelp(i.keyMap.Select, i.keyMap.Close)
}

// FullHelp implements [help.KeyMap].
func (i *Info) FullHelp() [][]key.Binding {
	return [][]key.Binding{i.ShortHelp()}
}

// Draw implements [Dialog].
func (i *Info) Draw(scr uv.Screen, area uv.Rectangle) *tea.Cursor {
	t := i.com.Styles
	frame := t.Dialog.View.GetHorizontalFrameSize()
	width := min(infoDialogMaxWidth, max(0, area.Dx()-2))
	if width <= frame {
		return nil
	}
	inner := width - frame

	lines := make([]string, 0, len(i.rows))
	for _, row := range i.rows {
		if row.Label == "" {
			line := t.Dialog.SecondaryText.Render(row.Value)
			lines = append(lines, ansi.Truncate(line, inner, "…"))
			continue
		}
		line := t.Dialog.SecondaryText.Render(row.Label) + t.Dialog.PrimaryText.Render(row.Value)
		lines = append(lines, ansi.Truncate(line, inner, "…"))
	}

	rc := NewRenderContext(t, width)
	rc.Title = i.title
	rc.Gap = 1
	rc.AddPart(strings.Join(lines, "\n"))
	rc.Help = renderDialogHelp(t, &i.help, i, inner)
	DrawCenter(scr, area, rc.Render())
	return nil
}
