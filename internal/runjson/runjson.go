// Package runjson writes the structured NDJSON event stream used by
// `lany run --json`. Each event is one JSON object on its own line, so a
// caller can consume the run as it happens.
package runjson

import (
	"encoding/json"
	"io"
	"sync"
)

// Event types emitted on the stream.
const (
	// TypeSession announces the session the run uses.
	TypeSession = "session"
	// TypeText carries assistant text. Delta holds what is new; Text
	// holds the reply so far.
	TypeText = "text"
	// TypeToolCall announces a tool call the agent made.
	TypeToolCall = "tool_call"
	// TypeToolResult carries the result of a tool call.
	TypeToolResult = "tool_result"
	// TypeResult is the terminal event: the run finished, with usage.
	TypeResult = "result"
	// TypeError is the terminal event for a failed run.
	TypeError = "error"
)

// Event is one line of the stream. Fields not relevant to the event type
// are omitted.
type Event struct {
	Type      string `json:"type"`
	SessionID string `json:"session_id,omitempty"`
	RunID     string `json:"run_id,omitempty"`
	MessageID string `json:"message_id,omitempty"`
	Model     string `json:"model,omitempty"`

	// Text events.
	Text  string `json:"text,omitempty"`
	Delta string `json:"delta,omitempty"`

	// Tool events.
	ToolCallID string `json:"tool_call_id,omitempty"`
	Name       string `json:"name,omitempty"`
	Input      string `json:"input,omitempty"`
	Content    string `json:"content,omitempty"`
	IsError    bool   `json:"is_error,omitempty"`

	// Terminal events.
	Error     string `json:"error,omitempty"`
	Cancelled bool   `json:"cancelled,omitempty"`

	// Usage on the result event.
	PromptTokens     int64   `json:"prompt_tokens,omitempty"`
	CompletionTokens int64   `json:"completion_tokens,omitempty"`
	Cost             float64 `json:"cost,omitempty"`
}

// Emitter serializes events to a writer. It is safe for concurrent use.
type Emitter struct {
	mu  sync.Mutex
	enc *json.Encoder
}

// NewEmitter returns an emitter writing to w.
func NewEmitter(w io.Writer) *Emitter {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	return &Emitter{enc: enc}
}

// Emit writes one event. Write errors are dropped: the run's exit status
// reports the failure, and a broken stdout pipe means nobody is reading.
func (e *Emitter) Emit(ev Event) {
	if e == nil {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	_ = e.enc.Encode(ev)
}
