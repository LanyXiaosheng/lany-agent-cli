package dialog

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/crush/internal/session"
	"github.com/stretchr/testify/require"
)

var ctrlT = tea.KeyPressMsg{Code: 't', Mod: tea.ModCtrl}

// TestSessionTogglePin verifies ctrl+t pins the selected session, moves it
// to the top, and that pressing it again unpins it.
func TestSessionTogglePin(t *testing.T) {
	t.Parallel()
	d := newSessionMouseDialog(t, []session.Session{
		{ID: "a", Title: "alpha"},
		{ID: "b", Title: "beta"},
		{ID: "c", Title: "gamma"},
	}, "c")
	// The dialog lists sessions in the order the workspace returned; move
	// to "c" so pinning exercises the re-sort.
	d.list.SetSelected(2)
	require.Equal(t, "c", d.selectedSessionItem().ID())

	action := d.HandleMsg(ctrlT)
	require.NotNil(t, action)
	require.Equal(t, []string{"c"}, d.pins)
	require.Equal(t, "c", d.selectedSessionItem().ID(), "selection follows the pinned session")
	first := d.list.FilteredItems()[0].(*SessionItem)
	require.Equal(t, "c", first.ID())
	require.True(t, first.Pinned)
	require.Contains(t, first.Render(60), "★")

	action = d.HandleMsg(ctrlT)
	require.NotNil(t, action)
	require.Empty(t, d.pins)
	item := d.list.FilteredItems()[0].(*SessionItem)
	require.False(t, item.Pinned)
	require.NotContains(t, item.Render(60), "★")
}

// TestSessionPinnedFirstOnOpen verifies sessions already pinned sort to the
// top when the dialog opens.
func TestSessionPinnedFirstOnOpen(t *testing.T) {
	t.Parallel()
	d := newSessionMouseDialog(t, []session.Session{
		{ID: "a", Title: "alpha"},
		{ID: "b", Title: "beta"},
	}, "a")
	d.pins = []string{"b"}
	d.sessions = sortSessionsPinnedFirst(d.sessions, d.pins)
	d.list.SetItems(sessionItems(d.com.Styles, sessionsModeNormal, nil, d.pins, d.sessions...)...)

	first := d.list.FilteredItems()[0].(*SessionItem)
	require.Equal(t, "b", first.ID())
	require.True(t, first.Pinned)
}
