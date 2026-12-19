package dialog

import (
	"slices"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/crush/internal/session"
	"github.com/charmbracelet/crush/internal/sessionpin"
	"github.com/charmbracelet/crush/internal/ui/common"
	"github.com/charmbracelet/crush/internal/ui/util"
)

// sessionPinPath returns the pinned-sessions file path for the dialog's
// workspace, or "" when no data directory is available.
func sessionPinPath(com *common.Common) string {
	if com == nil || com.Workspace == nil {
		return ""
	}
	cfg := com.Config()
	if cfg == nil || cfg.Options == nil {
		return ""
	}
	return sessionpin.FilePath(cfg.Options.DataDirectory)
}

// sortSessionsPinnedFirst moves the pinned sessions ahead of the rest while
// preserving the order within each group.
func sortSessionsPinnedFirst(sessions []session.Session, pins []string) []session.Session {
	if len(pins) == 0 || len(sessions) < 2 {
		return sessions
	}
	out := make([]session.Session, 0, len(sessions))
	for _, s := range sessions {
		if sessionpin.IsPinned(pins, s.ID) {
			out = append(out, s)
		}
	}
	for _, s := range sessions {
		if !sessionpin.IsPinned(pins, s.ID) {
			out = append(out, s)
		}
	}
	return out
}

// togglePin flips the pinned state of the selected session, keeps the
// selection on it after re-sorting, and persists the new set.
func (s *Session) togglePin() Action {
	item := s.selectedSessionItem()
	if item == nil {
		return nil
	}
	id := item.ID()
	s.pins = sessionpin.Toggle(s.pins, id)
	s.sessions = sortSessionsPinnedFirst(s.sessions, s.pins)
	s.list.SetItems(sessionItems(s.com.Styles, sessionsModeNormal, s.snippets, s.pins, s.sessions...)...)
	s.list.SetFilter(s.input.Value())
	for i, listItem := range s.list.FilteredItems() {
		if sessionItem, ok := listItem.(*SessionItem); ok && sessionItem.ID() == id {
			s.list.SetSelected(i)
			break
		}
	}
	s.list.ScrollToSelected()

	pinned := sessionpin.IsPinned(s.pins, id)
	pins := slices.Clone(s.pins)
	path := sessionPinPath(s.com)
	msg := "已取消置顶"
	if pinned {
		msg = "已置顶"
	}
	return ActionCmd{Cmd: tea.Batch(
		func() tea.Msg {
			if err := sessionpin.Save(path, pins); err != nil {
				return util.NewErrorMsg(err)
			}
			return nil
		},
		util.ReportInfo(msg),
	)}
}
