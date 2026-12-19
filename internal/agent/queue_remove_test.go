package agent

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRemoveQueuedPromptSkipsHiddenAndKeepsOrder(t *testing.T) {
	t.Parallel()

	env := testEnv(t)
	a := NewSessionAgent(SessionAgentOptions{
		Cfg:      testConfigStore(),
		Models:   noModels,
		Sessions: env.sessions,
		Messages: env.messages,
	}).(*sessionAgent)

	const sessionID = "remove-queue"
	a.messageQueue.Set(sessionID, []SessionAgentCall{
		{SessionID: sessionID, Prompt: "hidden-before", HiddenUserMessage: true},
		{SessionID: sessionID, Prompt: "first"},
		{SessionID: sessionID, Prompt: "second"},
		{SessionID: sessionID, Prompt: "hidden-after", HiddenUserMessage: true},
	})

	prompt, ok := a.RemoveQueuedPrompt(sessionID, 1)
	require.True(t, ok)
	require.Equal(t, "second", prompt)
	require.Equal(t, []string{"first"}, a.QueuedPromptsList(sessionID))

	queue, ok := a.messageQueue.Get(sessionID)
	require.True(t, ok)
	require.Len(t, queue, 3, "only the clicked visible prompt is removed")
	require.Equal(t, "hidden-before", queue[0].Prompt)
	require.Equal(t, "first", queue[1].Prompt)
	require.Equal(t, "hidden-after", queue[2].Prompt)

	_, ok = a.RemoveQueuedPrompt(sessionID, 5)
	require.False(t, ok)
	_, ok = a.RemoveQueuedPrompt(sessionID, -1)
	require.False(t, ok)

	prompt, ok = a.RemoveQueuedPrompt(sessionID, 0)
	require.True(t, ok)
	require.Equal(t, "first", prompt)
	require.Empty(t, a.QueuedPromptsList(sessionID))
	queue, ok = a.messageQueue.Get(sessionID)
	require.True(t, ok)
	require.Len(t, queue, 2, "hidden calls remain queued")

	_, ok = a.RemoveQueuedPrompt("missing-session", 0)
	require.False(t, ok)
}
