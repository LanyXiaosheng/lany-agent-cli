package dialog

import (
	"context"
	"strings"
	"testing"

	"github.com/charmbracelet/crush/internal/config"
	"github.com/charmbracelet/crush/internal/proto"
	"github.com/charmbracelet/crush/internal/session"
	"github.com/charmbracelet/crush/internal/ui/common"
	"github.com/charmbracelet/crush/internal/ui/styles"
	"github.com/charmbracelet/crush/internal/workspace"
	"github.com/stretchr/testify/require"
)

type sessionSearchDialogWorkspace struct {
	workspace.Workspace
	sessions []session.Session
}

func (w *sessionSearchDialogWorkspace) ListSessions(context.Context) ([]session.Session, error) {
	return w.sessions, nil
}

func (w *sessionSearchDialogWorkspace) SearchSessions(context.Context, string) ([]proto.SessionSearchHit, error) {
	return nil, nil
}

func (w *sessionSearchDialogWorkspace) Config() *config.Config {
	return &config.Config{Options: &config.Options{TUI: &config.TUIOptions{}}}
}

func (w *sessionSearchDialogWorkspace) AgentIsReady() bool { return false }

func TestSessionsDialogAppliesContentSearchSnippets(t *testing.T) {
	t.Parallel()

	sty := styles.CharmtonePantera()
	d, err := NewSessions(&common.Common{
		Workspace: &sessionSearchDialogWorkspace{sessions: []session.Session{
			{ID: "s1", Title: "Alpha"},
			{ID: "s2", Title: "Beta"},
		}},
		Styles: &sty,
	}, "s1")
	require.NoError(t, err)

	for _, r := range "needle" {
		d.HandleMsg(keyMsg(r))
	}
	require.Empty(t, d.list.FilteredItems(), "title filter alone has no match")

	d.HandleMsg(sessionSearchResultMsg{
		query: "needle",
		hits:  []proto.SessionSearchHit{{SessionID: "s2", Snippet: "contains needle in the body"}},
	})
	items := d.list.FilteredItems()
	require.Len(t, items, 1)
	item, ok := items[0].(*SessionItem)
	require.True(t, ok)
	require.Equal(t, "s2", item.ID())
	require.True(t, strings.Contains(item.Render(100), "needle"))
	require.Equal(t, "s2", d.selectedSessionItem().ID())

	// A stale result for another query must not overwrite the current list.
	d.HandleMsg(sessionSearchResultMsg{
		query: "other",
		hits:  []proto.SessionSearchHit{{SessionID: "s1", Snippet: "other"}},
	})
	items = d.list.FilteredItems()
	require.Len(t, items, 1)
	require.Equal(t, "s2", items[0].(*SessionItem).ID())

	// Editing the query drops snippets from the previous query so stale
	// content cannot match the new text.
	d.HandleMsg(keyMsg('x'))
	require.Nil(t, d.snippets)
	require.Empty(t, d.list.FilteredItems())
}
