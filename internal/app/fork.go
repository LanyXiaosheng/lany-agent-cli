package app

import (
	"context"
	"fmt"

	"github.com/charmbracelet/crush/internal/history"
	"github.com/charmbracelet/crush/internal/message"
	"github.com/charmbracelet/crush/internal/session"
)

// ForkSession creates a new session that starts with a copy of the source
// session's transcript and file history. The source session is left
// untouched, so the fork can explore a different direction without losing
// the original conversation.
func (app *App) ForkSession(ctx context.Context, sourceSessionID, title string) (session.Session, error) {
	source, err := app.Sessions.Get(ctx, sourceSessionID)
	if err != nil {
		return session.Session{}, fmt.Errorf("read session to fork: %w", err)
	}
	if source.ParentSessionID != "" {
		return session.Session{}, fmt.Errorf("cannot fork a child session: %s", sourceSessionID)
	}
	// Reads below must observe streaming updates still in the debounce
	// buffer, otherwise the fork misses the last piece of the reply.
	if err := app.Messages.FlushAll(ctx); err != nil {
		return session.Session{}, fmt.Errorf("flush messages before fork: %w", err)
	}
	messages, err := app.Messages.List(ctx, sourceSessionID)
	if err != nil {
		return session.Session{}, fmt.Errorf("read messages to fork: %w", err)
	}

	if title == "" {
		title = source.Title + "（分支）"
	}
	fork, err := app.CreateSession(ctx, title)
	if err != nil {
		return session.Session{}, err
	}

	for _, msg := range messages {
		// Compaction summaries describe a context window, not the
		// conversation: the fork gets the full transcript instead.
		if msg.IsSummaryMessage {
			continue
		}
		_, err := app.Messages.Create(ctx, fork.ID, message.CreateMessageParams{
			Role:      msg.Role,
			Parts:     forkParts(msg.Role, msg.Parts),
			Model:     msg.Model,
			ModelName: msg.ModelName,
			Provider:  msg.Provider,
		})
		if err != nil {
			// A half-copied session is worse than no session.
			_ = app.Sessions.Delete(ctx, fork.ID)
			return session.Session{}, fmt.Errorf("copy message to fork: %w", err)
		}
	}

	if err := app.copySessionFiles(ctx, sourceSessionID, fork.ID); err != nil {
		_ = app.Sessions.Delete(ctx, fork.ID)
		return session.Session{}, err
	}
	return fork, nil
}

// forkParts returns the parts to copy for a message. User messages get a
// Finish part appended on creation, so copying one would leave the fork
// with two.
func forkParts(role message.MessageRole, parts []message.ContentPart) []message.ContentPart {
	if role == message.Assistant {
		return parts
	}
	out := make([]message.ContentPart, 0, len(parts))
	for _, part := range parts {
		if _, ok := part.(message.Finish); ok {
			continue
		}
		out = append(out, part)
	}
	return out
}

// copySessionFiles gives the fork the latest content of every file the
// source session changed, so /diff and /undo see the same state.
func (app *App) copySessionFiles(ctx context.Context, sourceID, targetID string) error {
	if app.History == nil {
		return nil
	}
	files, err := app.History.ListBySession(ctx, sourceID)
	if err != nil {
		return fmt.Errorf("read session files to fork: %w", err)
	}
	latest := make(map[string]history.File, len(files))
	for _, f := range files {
		if cur, ok := latest[f.Path]; !ok || f.Version > cur.Version {
			latest[f.Path] = f
		}
	}
	for _, f := range latest {
		if _, err := app.History.Create(ctx, targetID, f.Path, f.Content); err != nil {
			return fmt.Errorf("copy session file to fork: %w", err)
		}
	}
	return nil
}
