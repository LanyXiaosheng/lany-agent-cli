package styles

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// TestBundledThemesLoad checks every embedded theme parses and resolves to a
// complete palette whose colors are valid.
func TestBundledThemesLoad(t *testing.T) {
	t.Parallel()
	names := BundledThemeNames()
	require.NotEmpty(t, names, "no bundled themes were embedded")
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s, err := LoadTheme(name)
			require.NoError(t, err)
			require.NotNil(t, s.Markdown.H2.Color, "H2 has no color")
			// Bundled themes inherit the Lany structure, so the heading
			// prefix must be a glyph, not a raw markdown hash.
			require.Equal(t, "▸ ", s.Markdown.H2.Prefix)
			require.NotContains(t, s.Markdown.H3.Prefix, "#")
		})
	}
}

// TestBundledThemePaletteMatchesLoad checks ThemePalette and LoadTheme agree
// on a bundled theme's primary color.
func TestBundledThemePaletteMatchesLoad(t *testing.T) {
	t.Parallel()
	p, err := ThemePalette("catppuccin-mocha")
	require.NoError(t, err)
	require.Equal(t, "#89b4fa", p.Primary)

	s, err := LoadTheme("catppuccin-mocha")
	require.NoError(t, err)
	require.Equal(t, "#89b4fa", *s.Markdown.H2.Color)
}

// TestBundledThemesAreBuiltin checks bundled themes count as built-in and are
// listed with the built-in source.
func TestBundledThemesAreBuiltin(t *testing.T) {
	t.Parallel()
	for _, name := range BundledThemeNames() {
		require.True(t, IsBuiltinTheme(name), "%s should be built-in", name)
	}
	var found bool
	for _, info := range ListAllThemes() {
		if info.Name == "tokyo-night" {
			found = true
			require.Equal(t, ThemeSourceBuiltin, info.Source)
		}
	}
	require.True(t, found, "tokyo-night missing from ListAllThemes")
}

// TestThemeFileSyntaxOverridesChroma checks a theme file's syntax block
// repaints the chroma tokens and leaves the ones it omits alone. It is not
// parallel: setTestThemeDirs writes package-level state.
func TestThemeFileSyntaxOverridesChroma(t *testing.T) {
	dir := t.TempDir()
	setTestThemeDirs(t, []string{dir})

	tf := &ThemeFile{
		Base:    "lany-aurora",
		Palette: Palette{Primary: "#FF5F87"},
		Syntax: map[string]string{
			"keyword":        "#FF0000",
			"literal_string": "#00FF00",
		},
	}
	require.NoError(t, SaveThemeFile(dir+"/syntax-test.json", tf))

	s, err := LoadTheme("syntax-test")
	require.NoError(t, err)

	chroma := s.Markdown.CodeBlock.Chroma
	require.NotNil(t, chroma)
	require.Equal(t, "#ff0000", *chroma.Keyword.Color)
	require.Equal(t, "#00ff00", *chroma.LiteralString.Color)
	// A token the file omits keeps the base's color, not an empty one.
	require.NotNil(t, chroma.Comment.Color)
	require.NotEmpty(t, *chroma.Comment.Color)

	// The palette override still applies, and structure survives.
	require.Equal(t, "#ff5f87", *s.Markdown.H2.Color)
	require.Equal(t, "▸ ", s.Markdown.H2.Prefix)
}

// TestThemeFileSyntaxValidation rejects unknown tokens and invalid colors.
func TestThemeFileSyntaxValidation(t *testing.T) {
	t.Parallel()

	bad := &ThemeFile{Syntax: map[string]string{"not_a_token": "#ffffff"}}
	require.ErrorContains(t, bad.Validate(), "unknown token")

	bad = &ThemeFile{Syntax: map[string]string{"keyword": "not-a-color"}}
	require.ErrorContains(t, bad.Validate(), "invalid color")

	good := &ThemeFile{Syntax: map[string]string{"keyword": "#ff0000", "": ""}}
	require.NoError(t, good.Validate())
}

// TestThemeFileDescriptionIsKnown checks a description field does not trip
// the unknown-field warning path (it is in the known set).
func TestThemeFileDescriptionIsKnown(t *testing.T) {
	t.Parallel()
	require.True(t, knownThemeFields["description"])
	require.True(t, knownThemeFields["syntax"])
}

// TestLanyDaltonizedAvoidsRedGreen checks the colorblind theme moves the
// success and error families off the red-green axis.
func TestLanyDaltonizedAvoidsRedGreen(t *testing.T) {
	t.Parallel()
	s, err := LoadTheme("lany-daltonized")
	require.NoError(t, err)
	require.Equal(t, "▸ ", s.Markdown.H2.Prefix)

	// success and error must not be the emerald/rose pair the base uses.
	base, err := LoadTheme("lany-aurora")
	require.NoError(t, err)
	require.NotEqual(t, *base.Markdown.H4.Color, *s.Markdown.H4.Color,
		"daltonized H4 should differ from aurora's green")
}

// TestLanyANSIUsesANSIColors checks the ANSI theme resolves to ANSI indices
// and keeps the Lany structure.
func TestLanyANSIUsesANSIColors(t *testing.T) {
	t.Parallel()
	p, err := ThemePalette("lany-ansi")
	require.NoError(t, err)
	// colorToHex expands ANSI indices to their RGB value, so the stored
	// palette is a hex string. Assert it is the blue ANSI 4 maps to.
	require.Equal(t, "#000080", p.Primary)

	s, err := LoadTheme("lany-ansi")
	require.NoError(t, err)
	require.Equal(t, "▸ ", s.Markdown.H2.Prefix)
	require.Equal(t, "\n────────────────────────────\n", s.Markdown.HorizontalRule.Format)
}
