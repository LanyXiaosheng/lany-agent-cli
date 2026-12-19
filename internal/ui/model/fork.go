package model

import (
	"context"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/crush/internal/session"
	"github.com/charmbracelet/crush/internal/ui/util"
)

// forkSessionMsg carries the result of copying the active session.
type forkSessionMsg struct {
	sourceID string
	session  session.Session
	err      error
}

// runSlashFork branches the active session into a new one. The optional
// argument becomes the new session's title; the source session stays as it
// was.
func (m *UI) runSlashFork(args string) tea.Cmd {
	if !m.hasSession() {
		return util.ReportInfo("当前没有可分叉的会话")
	}
	if m.isAgentBusy() {
		return util.ReportWarn("智能体正在运行，请等它完成后再分叉会话")
	}
	sourceID := m.session.ID
	title := strings.TrimSpace(args)
	return func() tea.Msg {
		sess, err := m.com.Workspace.ForkSession(context.Background(), sourceID, title)
		return forkSessionMsg{sourceID: sourceID, session: sess, err: err}
	}
}

// handleForkSession switches to the forked session once the copy lands.
func (m *UI) handleForkSession(msg forkSessionMsg) tea.Cmd {
	if msg.err != nil {
		return util.ReportError(msg.err)
	}
	if !m.hasSession() || m.session.ID != msg.sourceID {
		// The user moved on while the copy ran; keep the fork on disk
		// and say where it is rather than yanking them elsewhere.
		return util.ReportInfo("已创建分支会话：" + msg.session.Title)
	}
	return tea.Batch(
		m.loadSession(msg.session.ID),
		util.ReportInfo("已分叉到新会话："+msg.session.Title),
	)
}
