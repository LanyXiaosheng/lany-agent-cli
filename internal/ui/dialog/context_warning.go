package dialog

import (
	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/crush/internal/ui/common"
)

// ContextWarningID identifies the model switch context warning dialog.
const ContextWarningID = "context-warning"

// ContextWarning is an info dialog that offers one-click compaction after a
// model switch would leave the current session close to or beyond the new
// model's context limit.
type ContextWarning struct {
	*Info
	sessionID string
}

var _ Dialog = (*ContextWarning)(nil)

// NewContextWarning creates a context warning dialog for sessionID.
func NewContextWarning(com *common.Common, sessionID, title string, rows []InfoRow) *ContextWarning {
	info := NewInfoWithID(com, ContextWarningID, title, rows)
	info.keyMap.Select = key.NewBinding(
		key.WithKeys("enter"),
		key.WithHelp("enter", "压缩并继续"),
	)
	info.keyMap.Close = escKey("稍后处理")
	return &ContextWarning{Info: info, sessionID: sessionID}
}

// HandleMsg implements Dialog. Enter requests compaction; esc dismisses the
// warning while keeping the model switch.
func (w *ContextWarning) HandleMsg(msg tea.Msg) Action {
	km, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return nil
	}
	switch {
	case key.Matches(km, w.keyMap.Select):
		return ActionCompactSession{SessionID: w.sessionID}
	case key.Matches(km, w.keyMap.Close):
		return ActionClose{}
	}
	return nil
}
