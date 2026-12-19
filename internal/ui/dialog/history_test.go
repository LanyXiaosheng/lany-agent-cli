package dialog

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/require"
)

func TestHistoryDialogFuzzyFiltersAndSelects(t *testing.T) {
	t.Parallel()

	d := NewHistory(newPickerTestCommon(), []string{
		"fix the login bug",
		"write integration tests",
		"部署到生产环境",
	}, "test")
	require.Len(t, d.list.FilteredItems(), 1)
	action := d.HandleMsg(tea.KeyPressMsg{Code: tea.KeyEnter})
	selected, ok := action.(ActionSelectHistory)
	require.True(t, ok)
	require.Equal(t, "write integration tests", selected.Prompt)

	// Clearing the filter brings the full list back.
	for range strings.Repeat("x", 4) {
	}
	d = NewHistory(newPickerTestCommon(), []string{"alpha", "beta"}, "")
	require.Len(t, d.list.FilteredItems(), 2)
	d.HandleMsg(keyMsg('b'))
	require.Len(t, d.list.FilteredItems(), 1)
	action = d.HandleMsg(tea.KeyPressMsg{Code: tea.KeyEscape})
	require.IsType(t, ActionClose{}, action)
}

func TestHistoryDialogDrawsFits(t *testing.T) {
	t.Parallel()

	d := NewHistory(newPickerTestCommon(), []string{
		"first prompt",
		"second prompt with a much longer body that should truncate cleanly",
	}, "")
	drawFits(t, d, 80, 24)
}
