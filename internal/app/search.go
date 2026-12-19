package app

import (
	"context"
	"strings"
	"unicode/utf8"

	"github.com/charmbracelet/crush/internal/message"
	"github.com/charmbracelet/crush/internal/proto"
)

const (
	maxSessionSearchHits = 50
	searchSnippetRadius  = 36
)

// SearchSessions searches visible sessions by title and message content.
// Child sessions are skipped because they are subagent transcripts rather
// than conversations the user can open from the session list.
func (a *App) SearchSessions(ctx context.Context, query string) ([]proto.SessionSearchHit, error) {
	query = strings.TrimSpace(query)
	if query == "" || a.Sessions == nil {
		return nil, nil
	}
	if a.Messages != nil {
		if err := a.Messages.FlushAll(ctx); err != nil {
			return nil, err
		}
	}
	sessions, err := a.Sessions.List(ctx)
	if err != nil {
		return nil, err
	}
	lowerQuery := strings.ToLower(query)
	hits := make([]proto.SessionSearchHit, 0, min(len(sessions), maxSessionSearchHits))
	for _, sess := range sessions {
		if sess.ParentSessionID != "" {
			continue
		}
		if len(hits) >= maxSessionSearchHits {
			break
		}
		titleMatch := strings.Contains(strings.ToLower(sess.Title), lowerQuery)
		snippet := ""
		if a.Messages != nil {
			msgs, err := a.Messages.List(ctx, sess.ID)
			if err != nil {
				return nil, err
			}
			for i := range msgs {
				text := messageSearchText(&msgs[i])
				if text == "" {
					continue
				}
				if found := sessionSearchSnippet(text, query, lowerQuery); found != "" {
					snippet = found
					break
				}
			}
		}
		if !titleMatch && snippet == "" {
			continue
		}
		hits = append(hits, proto.SessionSearchHit{
			SessionID: sess.ID,
			Snippet:   snippet,
		})
	}
	return hits, nil
}

// messageSearchText concatenates the visible text parts of a message.
func messageSearchText(msg *message.Message) string {
	var b strings.Builder
	for _, part := range msg.Parts {
		textPart, ok := part.(message.TextContent)
		if !ok || textPart.Hidden || strings.TrimSpace(textPart.Text) == "" {
			continue
		}
		if b.Len() > 0 {
			b.WriteByte(' ')
		}
		b.WriteString(textPart.Text)
	}
	return b.String()
}

// sessionSearchSnippet returns a flattened excerpt around the first match,
// or "" when the text does not contain the query.
func sessionSearchSnippet(text, query, lowerQuery string) string {
	flat := strings.Join(strings.Fields(text), " ")
	if flat == "" {
		return ""
	}
	idx := strings.Index(flat, query)
	if idx < 0 {
		idx = strings.Index(strings.ToLower(flat), lowerQuery)
		if idx < 0 {
			return ""
		}
		if idx > len(flat) {
			idx = 0
		}
	}
	runes := []rune(flat)
	startRune := utf8.RuneCountInString(flat[:idx])
	queryRunes := max(1, utf8.RuneCountInString(lowerQuery))
	from := max(0, startRune-searchSnippetRadius)
	to := min(len(runes), startRune+queryRunes+searchSnippetRadius)
	snippet := string(runes[from:to])
	if from > 0 {
		snippet = "…" + snippet
	}
	if to < len(runes) {
		snippet += "…"
	}
	return snippet
}
