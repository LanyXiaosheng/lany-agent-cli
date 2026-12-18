package dialog

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/require"
)

func TestInfoDialogFitsAndDismisses(t *testing.T) {
	t.Parallel()

	d := NewInfo(newPickerTestCommon(), "上下文用量", []InfoRow{
		{Label: "当前模型", Value: "Claude（anthropic）"},
		{Label: "", Value: "这是第二行说明文字。"},
		{Label: "超长行", Value: strings.Repeat("很长的值", 30)},
	})
	require.Equal(t, InfoID, d.ID())

	for _, size := range [][2]int{{80, 24}, {30, 12}} {
		lines := drawFits(t, d, size[0], size[1])
		rendered := ansi.Strip(strings.Join(lines, "\n"))
		require.Contains(t, rendered, "上下文用量")
		require.Contains(t, rendered, "当前模型")
		require.Contains(t, rendered, "Claude")
	}
	wide := ansi.Strip(strings.Join(drawFits(t, d, 80, 24), "\n"))
	require.Contains(t, wide, "…", "long rows are truncated rather than overflowing")

	require.IsType(t, ActionClose{}, d.HandleMsg(tea.KeyPressMsg{Code: tea.KeyEscape}))
	require.IsType(t, ActionClose{}, d.HandleMsg(tea.KeyPressMsg{Code: tea.KeyEnter}))
	require.Nil(t, d.HandleMsg(tea.KeyPressMsg{Code: 'x', Text: "x"}))
}

func TestInfoDialogEmptyRowsStillDraws(t *testing.T) {
	t.Parallel()

	d := NewInfo(newPickerTestCommon(), "空", nil)
	lines := drawFits(t, d, 60, 15)
	rendered := ansi.Strip(strings.Join(lines, "\n"))
	require.Contains(t, rendered, "空")
}
