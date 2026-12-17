package model

import (
	"image"
	"strings"
	"testing"

	"github.com/charmbracelet/crush/internal/config"
	"github.com/charmbracelet/crush/internal/csync"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/require"
)

// TestLandingViewRendersAgentCommandDeck verifies that the redesigned landing
// page renders the unified LANY AGENT command deck with capabilities and
// degrades cleanly without dropping the working directory on short terminals.
func TestLandingViewRendersAgentCommandDeck(t *testing.T) {
	t.Parallel()

	u := newTestUI()
	u.state = uiLanding
	u.com.Workspace = &testWorkspace{cfg: &config.Config{
		Options:   &config.Options{},
		Providers: csync.NewMap[string, config.ProviderConfig](),
	}}
	render := func(w, h int) []string {
		u.layout.main = image.Rect(0, 0, w, h)
		lines := strings.Split(ansi.Strip(u.landingView()), "\n")
		return lines[:min(len(lines), h)]
	}

	fullLines := render(116, 22)
	full := strings.Join(fullLines, "\n")
	require.Contains(t, full, "LANY AGENT")
	require.Contains(t, full, "Skills")
	require.Contains(t, full, "MCP")
	require.Contains(t, full, "LSP")
	require.Contains(t, full, "crush-test")

	// Verify every framed row of the deck shares the exact same visual width.
	var deckWidth int
	for _, ln := range fullLines {
		trimmed := strings.TrimSpace(ln)
		if trimmed == "" {
			continue
		}
		if strings.HasPrefix(trimmed, "╭") || strings.HasPrefix(trimmed, "│") || strings.HasPrefix(trimmed, "├") || strings.HasPrefix(trimmed, "╰") {
			w := ansi.StringWidth(trimmed)
			if deckWidth == 0 {
				deckWidth = w
			} else {
				require.Equal(t, deckWidth, w, "misaligned deck row:\n%s", full)
			}
		}
	}
	require.GreaterOrEqual(t, deckWidth, 90, "expected full-width deck:\n%s", full)
	t.Logf("\n%s", full)

	for h := 1; h < 22; h++ {
		lines := render(90, h)
		out := strings.Join(lines, "\n")
		require.Containsf(t, out, "crush-test", "h=%d: working directory dropped:\n%s", h, out)
		require.LessOrEqual(t, len(lines), h)
	}
}

// TestLandingLayoutGivesFullUpperCanvasToDeck verifies that uiLanding does not
// reserve a redundant floating header bar above the integrated Agent Command Deck.
func TestLandingLayoutGivesFullUpperCanvasToDeck(t *testing.T) {
	t.Parallel()

	u := newTestUI()
	u.state = uiLanding
	u.com.Workspace = &testWorkspace{cfg: &config.Config{
		Options:   &config.Options{},
		Providers: csync.NewMap[string, config.ProviderConfig](),
	}}

	l := u.generateLayout(120, 30)
	require.Equal(t, 0, l.header.Dy(), "landing should integrate header into the command deck")
	require.GreaterOrEqual(t, l.main.Dy(), landingFullHeight(1))
	require.Greater(t, l.editor.Dy(), 0)
}
