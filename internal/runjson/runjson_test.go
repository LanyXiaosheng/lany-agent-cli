package runjson

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestEmitterWritesOneJSONObjectPerLine(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	e := NewEmitter(&buf)
	e.Emit(Event{Type: TypeSession, SessionID: "s1", Model: "anthropic/claude"})
	e.Emit(Event{Type: TypeText, SessionID: "s1", MessageID: "m1", Delta: "hello", Text: "hello"})
	e.Emit(Event{Type: TypeResult, SessionID: "s1", PromptTokens: 10, CompletionTokens: 5, Cost: 0.01})

	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	require.Len(t, lines, 3)
	for _, line := range lines {
		var ev Event
		require.NoError(t, json.Unmarshal([]byte(line), &ev), line)
	}
	var result Event
	require.NoError(t, json.Unmarshal([]byte(lines[2]), &result))
	require.Equal(t, TypeResult, result.Type)
	require.Equal(t, int64(10), result.PromptTokens)
	require.Equal(t, 0.01, result.Cost)
}

func TestEmitterNilIsSafe(t *testing.T) {
	t.Parallel()
	var e *Emitter
	e.Emit(Event{Type: TypeText})
}
