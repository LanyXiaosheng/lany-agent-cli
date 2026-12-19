package model

import (
	"context"
	"fmt"
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/crush/internal/message"
	"github.com/charmbracelet/crush/internal/ui/util"
)

// findMatch is one message matched by /find.
type findMatch struct {
	MessageID string
	Role      message.MessageRole
	Snippet   string
}

// findResultsMsg carries the matches for a /find query back to the UI
// goroutine.
type findResultsMsg struct {
	sessionID string
	query     string
	matches   []findMatch
	cycle     bool
	err       error
}

// findState remembers the active /find search so repeating the command or
// calling /find with no argument cycles through the matches.
type findState struct {
	sessionID string
	query     string
	matches   []findMatch
	index     int
}

// runSlashFind searches the active session's messages for args and jumps to
// the first match. Running /find with no argument (or repeating the same
// query) cycles to the next match.
func (m *UI) runSlashFind(args string) tea.Cmd {
	if !m.hasSession() {
		return util.ReportInfo("当前没有可搜索的会话")
	}
	query := strings.TrimSpace(args)
	sessionID := m.session.ID
	if query == "" {
		if m.find.sessionID == sessionID && len(m.find.matches) > 0 {
			prev := m.find
			return func() tea.Msg {
				return findResultsMsg{
					sessionID: sessionID,
					query:     prev.query,
					matches:   prev.matches,
					cycle:     true,
				}
			}
		}
		return util.ReportInfo("用法：/find <关键词>")
	}
	ws := m.com.Workspace
	return func() tea.Msg {
		msgs, err := ws.ListMessages(context.Background(), sessionID)
		if err != nil {
			return findResultsMsg{sessionID: sessionID, query: query, err: err}
		}
		return findResultsMsg{
			sessionID: sessionID,
			query:     query,
			matches:   findMessageMatches(msgs, query),
		}
	}
}

// handleFindResults applies a /find result on the UI goroutine, moving the
// chat selection and scroll to the matching message.
func (m *UI) handleFindResults(msg findResultsMsg) tea.Cmd {
	if msg.err != nil {
		return util.ReportError(msg.err)
	}
	if !m.hasSession() || m.session.ID != msg.sessionID {
		return nil
	}
	if len(msg.matches) == 0 {
		m.find = findState{}
		return util.ReportInfo("未找到包含「" + msg.query + "」的消息")
	}
	prev := m.find
	same := prev.sessionID == msg.sessionID && prev.query == msg.query && len(prev.matches) == len(msg.matches)
	start := 0
	if (msg.cycle || same) && same && prev.index >= 0 {
		start = (prev.index + 1) % len(msg.matches)
	}
	idx := -1
	for off := 0; off < len(msg.matches); off++ {
		i := (start + off) % len(msg.matches)
		if m.chat.RevealMessage(msg.matches[i].MessageID) {
			idx = i
			break
		}
	}
	if idx == -1 {
		idx = start
	}
	m.find = findState{
		sessionID: msg.sessionID,
		query:     msg.query,
		matches:   msg.matches,
		index:     idx,
	}
	status := fmt.Sprintf("匹配 %d 处 · 第 %d/%d 处：%s",
		len(msg.matches), idx+1, len(msg.matches), msg.matches[idx].Snippet)
	if !m.chat.RevealMessage(msg.matches[idx].MessageID) {
		// The message has no visible item (for example a tool-only turn).
		// Keep the match in the cycle and say where it is.
		return util.ReportInfo(status)
	}
	return util.ReportInfo(status)
}

// findMessageMatches returns messages whose visible text or reasoning
// contains query, case-insensitively. Hidden and compaction-summary messages
// are skipped because they have no item in the transcript.
func findMessageMatches(msgs []message.Message, query string) []findMatch {
	q := strings.TrimSpace(query)
	if q == "" {
		return nil
	}
	var matches []findMatch
	for i := range msgs {
		msg := &msgs[i]
		if msg.Role != message.User && msg.Role != message.Assistant {
			continue
		}
		if msg.IsSummaryMessage || msg.Content().Hidden {
			continue
		}
		snippet, ok := findSnippet(msg.Content().Text, q)
		if !ok {
			snippet, ok = findSnippet(msg.ReasoningContent().Thinking, q)
		}
		if !ok {
			continue
		}
		matches = append(matches, findMatch{
			MessageID: msg.ID,
			Role:      msg.Role,
			Snippet:   snippet,
		})
	}
	return matches
}

// findSnippet returns a one-line excerpt around the first case-insensitive
// occurrence of query in text.
func findSnippet(text, query string) (string, bool) {
	q := strings.TrimSpace(query)
	if text == "" || q == "" {
		return "", false
	}
	textRunes := []rune(text)
	lower := make([]rune, len(textRunes))
	for i, r := range textRunes {
		lower[i] = unicode.ToLower(r)
	}
	queryRunes := make([]rune, 0, len(q))
	for _, r := range q {
		queryRunes = append(queryRunes, unicode.ToLower(r))
	}
	if len(queryRunes) == 0 || len(queryRunes) > len(lower) {
		return "", false
	}
	for i := 0; i+len(queryRunes) <= len(lower); i++ {
		found := true
		for j, qr := range queryRunes {
			if lower[i+j] != qr {
				found = false
				break
			}
		}
		if !found {
			continue
		}
		start := max(0, i-30)
		end := min(len(textRunes), i+len(queryRunes)+60)
		snippet := strings.Join(strings.Fields(string(textRunes[start:end])), " ")
		if start > 0 {
			snippet = "…" + snippet
		}
		if end < len(textRunes) {
			snippet += "…"
		}
		return snippet, true
	}
	return "", false
}
