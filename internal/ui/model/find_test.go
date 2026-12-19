package model

import (
	"testing"

	"github.com/charmbracelet/crush/internal/message"
	"github.com/stretchr/testify/require"
)

func TestFindMessageMatches(t *testing.T) {
	t.Parallel()

	msgs := []message.Message{
		{ID: "u1", Role: message.User, Parts: []message.ContentPart{message.TextContent{Text: "Fix the flaky test please"}}},
		{ID: "a1", Role: message.Assistant, Parts: []message.ContentPart{
			message.TextContent{Text: "Looking at the flaky test now."},
			message.ReasoningContent{Thinking: "maybe the FLAKY test is timing out"},
		}},
		{ID: "a2", Role: message.Assistant, Parts: []message.ContentPart{message.TextContent{Text: "hidden flaky", Hidden: true}}},
		{ID: "a3", Role: message.Assistant, IsSummaryMessage: true, Parts: []message.ContentPart{message.TextContent{Text: "summary flaky"}}},
		{ID: "a4", Role: message.Assistant, Parts: []message.ContentPart{message.TextContent{Text: "unrelated"}}},
	}

	matches := findMessageMatches(msgs, "flaky")
	require.Len(t, matches, 2)
	require.Equal(t, "u1", matches[0].MessageID)
	require.Contains(t, matches[0].Snippet, "flaky")
	require.Equal(t, "a1", matches[1].MessageID)
	require.Contains(t, matches[1].Snippet, "flaky")
	require.Empty(t, findMessageMatches(msgs, "  "))
	require.Empty(t, findMessageMatches(msgs, "nomatch"))
}

func TestFindSnippetIsSingleLineAndBounded(t *testing.T) {
	t.Parallel()

	text := "line one\nline two with needle inside\n" + string(make([]byte, 0))
	snippet, ok := findSnippet(text, "NEEDLE")
	require.True(t, ok)
	require.Contains(t, snippet, "needle")
	require.NotContains(t, snippet, "\n")

	long := ""
	for range 200 {
		long += "abcdefghij"
	}
	long += "needle"
	snippet, ok = findSnippet(long, "needle")
	require.True(t, ok)
	require.True(t, len([]rune(snippet)) <= 110, "snippet stays short")
}
