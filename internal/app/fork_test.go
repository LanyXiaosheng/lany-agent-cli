package app

import (
	"testing"

	"github.com/charmbracelet/crush/internal/db"
	"github.com/charmbracelet/crush/internal/history"
	"github.com/charmbracelet/crush/internal/message"
	"github.com/charmbracelet/crush/internal/session"
	"github.com/stretchr/testify/require"
)

// newForkTestApp returns an app backed by a real database, with the given
// services wired.
func newForkTestApp(t *testing.T) (*App, session.Service, message.Service, history.Service) {
	t.Helper()
	conn, err := db.Connect(t.Context(), t.TempDir())
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	q := db.New(conn)
	sessions := session.NewService(q, conn)
	messages := message.NewService(q)
	files := history.NewService(q, conn)
	return &App{Sessions: sessions, Messages: messages, History: files}, sessions, messages, files
}

func TestForkSessionCopiesTranscript(t *testing.T) {
	t.Parallel()
	app, sessions, messages, files := newForkTestApp(t)

	src, err := sessions.Create(t.Context(), "原会话")
	require.NoError(t, err)
	_, err = messages.Create(t.Context(), src.ID, message.CreateMessageParams{
		Role:  message.User,
		Parts: []message.ContentPart{message.TextContent{Text: "你好"}},
	})
	require.NoError(t, err)
	_, err = messages.Create(t.Context(), src.ID, message.CreateMessageParams{
		Role:  message.Assistant,
		Parts: []message.ContentPart{message.TextContent{Text: "你好，有什么可以帮你？"}},
	})
	require.NoError(t, err)
	_, err = messages.Create(t.Context(), src.ID, message.CreateMessageParams{
		Role:             message.Assistant,
		Parts:            []message.ContentPart{message.TextContent{Text: "摘要"}},
		IsSummaryMessage: true,
	})
	require.NoError(t, err)
	_, err = files.Create(t.Context(), src.ID, "/tmp/a.go", "package a\n")
	require.NoError(t, err)

	fork, err := app.ForkSession(t.Context(), src.ID, "")
	require.NoError(t, err)
	require.NotEqual(t, src.ID, fork.ID)
	require.Equal(t, "原会话（分支）", fork.Title)

	msgs, err := messages.List(t.Context(), fork.ID)
	require.NoError(t, err)
	require.Len(t, msgs, 2, "the compaction summary is not copied")
	require.Equal(t, message.User, msgs[0].Role)
	require.Equal(t, "你好", msgs[0].Content().Text)
	require.Equal(t, message.Assistant, msgs[1].Role)
	require.Equal(t, "你好，有什么可以帮你？", msgs[1].Content().Text)
	for _, m := range msgs {
		require.Equal(t, fork.ID, m.SessionID)
	}

	copied, err := files.ListBySession(t.Context(), fork.ID)
	require.NoError(t, err)
	require.Len(t, copied, 1)
	require.Equal(t, "/tmp/a.go", copied[0].Path)
	require.Equal(t, "package a\n", copied[0].Content)

	// The source is untouched.
	srcMsgs, err := messages.List(t.Context(), src.ID)
	require.NoError(t, err)
	require.Len(t, srcMsgs, 3)
}

func TestForkSessionCustomTitle(t *testing.T) {
	t.Parallel()
	app, sessions, _, _ := newForkTestApp(t)
	src, err := sessions.Create(t.Context(), "原会话")
	require.NoError(t, err)

	fork, err := app.ForkSession(t.Context(), src.ID, "另一条路")
	require.NoError(t, err)
	require.Equal(t, "另一条路", fork.Title)
}

func TestForkSessionRejectsChildSession(t *testing.T) {
	t.Parallel()
	app, sessions, _, _ := newForkTestApp(t)
	child, err := sessions.CreateTaskSession(t.Context(), "call-1", "parent", "子会话")
	require.NoError(t, err)

	_, err = app.ForkSession(t.Context(), child.ID, "")
	require.Error(t, err)
}

func TestForkSessionUnknownSource(t *testing.T) {
	t.Parallel()
	app, _, _, _ := newForkTestApp(t)
	_, err := app.ForkSession(t.Context(), "nope", "")
	require.Error(t, err)
}
