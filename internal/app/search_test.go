package app

import (
	"context"
	"strings"
	"testing"

	"github.com/charmbracelet/crush/internal/message"
	"github.com/charmbracelet/crush/internal/session"
	"github.com/stretchr/testify/require"
)

type searchSessionsStub struct {
	session.Service
	sessions []session.Session
}

func (s searchSessionsStub) List(context.Context) ([]session.Session, error) {
	return s.sessions, nil
}

type searchMessagesStub struct {
	message.Service
	bySession map[string][]message.Message
}

func (s searchMessagesStub) FlushAll(context.Context) error { return nil }

func (s searchMessagesStub) List(_ context.Context, sessionID string) ([]message.Message, error) {
	return s.bySession[sessionID], nil
}

func TestSearchSessionsMatchesTitleAndMessageContent(t *testing.T) {
	t.Parallel()

	app := &App{
		Sessions: searchSessionsStub{sessions: []session.Session{
			{ID: "s1", Title: "Deploy notes"},
			{ID: "s2", Title: "Untitled"},
			{ID: "child", Title: "Deploy child", ParentSessionID: "s1"},
			{ID: "s3", Title: "Other"},
		}},
		Messages: searchMessagesStub{bySession: map[string][]message.Message{
			"s1": {
				{Role: message.User, Parts: []message.ContentPart{message.TextContent{Text: "unrelated"}}},
			},
			"s2": {
				{Role: message.User, Parts: []message.ContentPart{message.TextContent{Text: "Please run the migration now"}}},
				{Role: message.Assistant, Parts: []message.ContentPart{message.TextContent{Text: "hidden migration", Hidden: true}}},
			},
			"child": {
				{Role: message.User, Parts: []message.ContentPart{message.TextContent{Text: "deploy migration"}}},
			},
		}},
	}

	hits, err := app.SearchSessions(context.Background(), "migration")
	require.NoError(t, err)
	require.Len(t, hits, 1)
	require.Equal(t, "s2", hits[0].SessionID)
	require.Contains(t, hits[0].Snippet, "migration")
	require.Contains(t, hits[0].Snippet, "run the")

	// Title matches include sessions whose messages don't mention the query.
	hits, err = app.SearchSessions(context.Background(), "deploy")
	require.NoError(t, err)
	require.Len(t, hits, 1, "child sessions must be skipped")
	require.Equal(t, "s1", hits[0].SessionID)
	require.Empty(t, hits[0].Snippet)

	// Empty queries return nothing.
	hits, err = app.SearchSessions(context.Background(), "   ")
	require.NoError(t, err)
	require.Empty(t, hits)
}

func TestSessionSearchSnippetFlattensAndTruncates(t *testing.T) {
	t.Parallel()

	text := strings.Repeat("a", 80) + "\n\nneedle" + strings.Repeat("b", 80)
	snippet := sessionSearchSnippet(text, "needle", "needle")
	require.Contains(t, snippet, "needle")
	require.NotContains(t, snippet, "\n")
	require.True(t, strings.HasPrefix(snippet, "…"))
	require.True(t, strings.HasSuffix(snippet, "…"))

	require.Empty(t, sessionSearchSnippet("nothing here", "needle", "needle"))
}

func TestMessageSearchTextSkipsHiddenParts(t *testing.T) {
	t.Parallel()

	msg := message.Message{Parts: []message.ContentPart{
		message.TextContent{Text: "visible"},
		message.TextContent{Text: "hidden", Hidden: true},
		message.TextContent{Text: "more"},
	}}
	require.Equal(t, "visible more", messageSearchText(&msg))
}
