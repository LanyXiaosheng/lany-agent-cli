package dialog

import (
	"strings"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/crush/internal/ui/common"
	"github.com/charmbracelet/crush/internal/ui/list"
	"github.com/charmbracelet/crush/internal/ui/styles"
	uv "github.com/charmbracelet/ultraviolet"
)

const (
	// HistoryID identifies the fuzzy prompt history picker.
	HistoryID              = "history"
	historyDialogMaxWidth  = 72
	historyDialogMinHeight = 8
	historyDialogMaxHeight = 18
)

// HistoryItem is one remembered prompt in the history picker.
type HistoryItem struct {
	pickerRow
	prompt string
	t      *styles.Styles
}

var _ ListItem = (*HistoryItem)(nil)

// Filter returns the filter value of the item.
func (h *HistoryItem) Filter() string { return h.prompt }

// ID returns the unique identifier of the item.
func (h *HistoryItem) ID() string { return h.prompt }

// Render renders the prompt as a single flattened line.
func (h *HistoryItem) Render(width int) string {
	display := strings.Join(strings.Fields(h.prompt), " ")
	if display == "" {
		display = "(空)"
	}
	return h.render(defaultListItemStyles(h.t), display, "", width)
}

// History is a filterable dialog for searching and recalling old prompts.
type History struct {
	com   *common.Common
	help  help.Model
	list  *list.FilterableList
	input textinput.Model

	keyMap struct {
		Select,
		Next,
		Previous,
		UpDown,
		Close key.Binding
	}
}

var _ Dialog = (*History)(nil)

// NewHistory creates a prompt history picker. initialQuery prefills the
// filter, allowing commands like "/history tests" to narrow immediately.
func NewHistory(com *common.Common, prompts []string, initialQuery string) *History {
	h := &History{com: com}

	h.help = help.New()
	h.help.Styles = com.Styles.DialogHelpStyles()

	items := make([]list.FilterableItem, 0, len(prompts))
	for _, prompt := range prompts {
		if strings.TrimSpace(prompt) == "" {
			continue
		}
		items = append(items, &HistoryItem{
			pickerRow: newPickerRow(),
			prompt:    prompt,
			t:         com.Styles,
		})
	}
	h.list = list.NewFilterableList(items...)
	h.list.Focus()

	h.input = textinput.New()
	h.input.SetVirtualCursor(false)
	h.input.Placeholder = "输入关键词搜索历史提示…"
	h.input.SetStyles(com.Styles.TextInput)
	h.input.Focus()
	if q := strings.TrimSpace(initialQuery); q != "" {
		h.input.SetValue(q)
		h.list.SetFilter(q)
	}
	h.list.SetSelected(0)

	h.keyMap.Select = key.NewBinding(
		key.WithKeys("enter", "ctrl+y"),
		key.WithHelp("enter", "载入输入框"),
	)
	h.keyMap.Next = key.NewBinding(
		key.WithKeys("down", "ctrl+n"),
		key.WithHelp("↓", "下一项"),
	)
	h.keyMap.Previous = key.NewBinding(
		key.WithKeys("up", "ctrl+p"),
		key.WithHelp("↑", "上一项"),
	)
	h.keyMap.UpDown = upDownKey("选择")
	h.keyMap.Close = CloseKey

	return h
}

// ID implements Dialog.
func (h *History) ID() string { return HistoryID }

// RefreshStyles implements [StyleRefresher].
func (h *History) RefreshStyles() {
	h.help.Styles = h.com.Styles.DialogHelpStyles()
	h.input.SetStyles(h.com.Styles.TextInput)
	refreshItems(h.list.Items())
}

// HandleMsg implements Dialog.
func (h *History) HandleMsg(msg tea.Msg) Action {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		switch {
		case key.Matches(msg, h.keyMap.Close):
			return ActionClose{}
		case key.Matches(msg, h.keyMap.Previous):
			h.list.Focus()
			if h.list.IsSelectedFirst() {
				h.list.SelectLast()
				h.list.ScrollToBottom()
				break
			}
			h.list.SelectPrev()
			h.list.ScrollToSelected()
		case key.Matches(msg, h.keyMap.Next):
			h.list.Focus()
			if h.list.IsSelectedLast() {
				h.list.SelectFirst()
				h.list.ScrollToTop()
				break
			}
			h.list.SelectNext()
			h.list.ScrollToSelected()
		case key.Matches(msg, h.keyMap.Select):
			if item := h.list.SelectedItem(); item != nil {
				if historyItem, ok := item.(*HistoryItem); ok {
					return ActionSelectHistory{Prompt: historyItem.prompt}
				}
			}
		default:
			prevValue := h.input.Value()
			var cmd tea.Cmd
			h.input, cmd = h.input.Update(msg)
			value := h.input.Value()
			if value != prevValue {
				h.list.SetFilter(value)
				h.list.ScrollToTop()
				h.list.SetSelected(0)
			}
			return ActionCmd{cmd}
		}
	case common.CoalescedWheelMsg:
		h.list.ScrollBy(int(msg.DeltaY))
	}
	return nil
}

// Cursor returns the cursor position relative to the dialog.
func (h *History) Cursor() *tea.Cursor {
	return InputCursor(h.com.Styles, h.input.Cursor())
}

// Draw implements Dialog.
func (h *History) Draw(scr uv.Screen, area uv.Rectangle) *tea.Cursor {
	t := h.com.Styles
	f := newPickerFrame(t, area, historyDialogMaxWidth, 0, &h.input, &h.help, h)
	f.Title = "历史提示搜索"
	f.addInput()
	border := t.Dialog.View.GetVerticalBorderSize()
	desired := f.ChromeHeight() + t.Dialog.List.GetVerticalFrameSize() + h.list.TotalHeight() - border
	f.height = max(0, min(max(historyDialogMinHeight, min(historyDialogMaxHeight, desired)), area.Dy()-border)) + border

	visibleCount := len(h.list.FilteredItems())
	f.addList(h.list, visibleCount == 0, "暂无匹配的历史提示。", func(int) {
		if h.list.Height() >= visibleCount {
			h.list.ScrollToTop()
		} else {
			h.list.ScrollToSelected()
		}
	})
	view := f.Render()

	cur := h.Cursor()
	DrawCenterCursor(scr, area, view, cur)
	return cur
}

// ShortHelp implements help.KeyMap.
func (h *History) ShortHelp() []key.Binding {
	return dialogHelp(h.keyMap.Select, h.keyMap.Close, h.keyMap.UpDown)
}

// FullHelp implements help.KeyMap.
func (h *History) FullHelp() [][]key.Binding {
	m := [][]key.Binding{}
	slice := []key.Binding{
		h.keyMap.Select,
		h.keyMap.Next,
		h.keyMap.Previous,
		h.keyMap.Close,
	}
	for i := 0; i < len(slice); i += 4 {
		end := min(i+4, len(slice))
		m = append(m, slice[i:end])
	}
	return m
}
