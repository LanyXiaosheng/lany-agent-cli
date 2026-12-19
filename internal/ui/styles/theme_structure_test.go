package styles

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// TestUserPaletteKeepsHeadingStructure is a regression test for the bug where
// any palette override short-circuited the whole built-in override, so a user
// theme rendered raw "##"/"###" marks and one flat heading color. Structure
// (prefixes, separators, gutters) must survive a palette override; only the
// hand-tuned colors may yield.
func TestUserPaletteKeepsHeadingStructure(t *testing.T) {
	t.Parallel()

	s, err := LoadPaletteTheme("lany-aurora", Palette{Primary: "#FF5F87"})
	require.NoError(t, err)

	for name, got := range map[string]string{
		"H1": s.Markdown.H1.Prefix,
		"H2": s.Markdown.H2.Prefix,
		"H3": s.Markdown.H3.Prefix,
		"H4": s.Markdown.H4.Prefix,
		"H5": s.Markdown.H5.Prefix,
		"H6": s.Markdown.H6.Prefix,
	} {
		require.NotContains(t, got, "#", "%s kept a raw markdown hash prefix", name)
	}
	require.Equal(t, "▸ ", s.Markdown.H2.Prefix)
	require.Equal(t, "› ", s.Markdown.H3.Prefix)
	require.Equal(t, "· ", s.Markdown.H4.Prefix)

	// The quiet and plan renderers must not keep raw hashes either.
	require.Equal(t, "▸ ", s.QuietMarkdown.H2.Prefix)
	require.Equal(t, "▸ ", s.PlanMarkdown.H2.Prefix)

	// Blockquote and tables keep their glyphs.
	require.NotNil(t, s.Markdown.BlockQuote.IndentToken)
	require.Equal(t, "▎ ", *s.Markdown.BlockQuote.IndentToken)
	require.Equal(t, "\n────────────────────────────\n", s.Markdown.HorizontalRule.Format)
}

// TestUserPaletteKeepsHeadingHierarchy checks H2–H6 stay visually distinct
// under a palette override, so the levels do not collapse into one color.
func TestUserPaletteKeepsHeadingHierarchy(t *testing.T) {
	t.Parallel()

	s, err := LoadPaletteTheme("lany-aurora", Palette{Primary: "#FF5F87"})
	require.NoError(t, err)

	levels := []*string{
		s.Markdown.H2.Color,
		s.Markdown.H3.Color,
		s.Markdown.H4.Color,
		s.Markdown.H5.Color,
		s.Markdown.H6.Color,
	}
	seen := map[string]bool{}
	for i, c := range levels {
		require.NotNil(t, c, "H%d has no color", i+2)
		seen[*c] = true
	}
	require.Len(t, seen, len(levels), "heading levels share a color: %v", seen)

	// H2 follows the user's primary, so a palette override is visible.
	require.Equal(t, "#ff5f87", *s.Markdown.H2.Color)
}

// TestUserPaletteKeepsGutterStructure checks the message focus gutters keep
// their left-border glyph and padding under a palette override.
func TestUserPaletteKeepsGutterStructure(t *testing.T) {
	t.Parallel()

	s, err := LoadPaletteTheme("lany-aurora", Palette{Primary: "#FF5F87"})
	require.NoError(t, err)

	require.Equal(t, 2, s.Messages.UserBlurred.GetPaddingLeft())
	require.True(t, s.Messages.UserFocused.GetBorderLeft())
	require.Equal(t, "▎", s.Messages.UserFocused.GetBorderStyle().Left)
}

// TestUntouchedBuiltinsKeepHandTunedColors guards the other half: an
// unmodified built-in still gets its hand-tuned colors, not the
// palette-derived ones.
func TestUntouchedBuiltinsKeepHandTunedColors(t *testing.T) {
	t.Parallel()

	s, err := LoadPaletteTheme("lany-aurora", Palette{})
	require.NoError(t, err)
	require.Equal(t, "#38bdf8", *s.Markdown.H2.Color)
	require.Equal(t, "#c084fc", *s.Markdown.H3.Color)
	require.Equal(t, "#34d399", *s.Markdown.H4.Color)
}
