package dialog

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/require"
)

func TestContextWarningActions(t *testing.T) {
	t.Parallel()

	w := NewContextWarning(newPickerTestCommon(), "sess-1", "上下文提醒", []InfoRow{
		{Label: "新模型", Value: "Small"},
		{Label: "提醒", Value: "请压缩"},
	})
	require.Equal(t, ContextWarningID, w.ID())

	action := w.HandleMsg(tea.KeyPressMsg{Code: tea.KeyEnter})
	compact, ok := action.(ActionCompactSession)
	require.True(t, ok)
	require.Equal(t, "sess-1", compact.SessionID)

	action = w.HandleMsg(tea.KeyPressMsg{Code: tea.KeyEscape})
	require.IsType(t, ActionClose{}, action)
}
