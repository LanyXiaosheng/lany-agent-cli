package styles

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// TestThemeModeForBuiltins pins the polarity of every built-in theme. A
// theme classified the wrong way would be swapped to the wrong counterpart
// (or not swapped at all) when the terminal appearance changes, so each
// name is asserted explicitly rather than sampled.
func TestThemeModeForBuiltins(t *testing.T) {
	t.Parallel()

	dark := []string{
		"lany-aurora", "lany-ink", "lany-daltonized", "lany-ansi",
		"charmtone-panther", "gruvbox-dark", "keanu", "rose-pine",
		"rose-pine-moon", "kitt", "catppuccin-mocha", "tokyo-night",
		"nord", "dracula", "one-dark", "kanagawa", "everforest",
		"solarized-dark",
	}
	light := []string{
		"lany-daylight", "catppuccin-latte", "solarized-light",
		"gruvbox-light", "github-light", "rose-pine-dawn",
	}

	for _, name := range dark {
		require.Equal(t, ThemeModeDark, ThemeModeFor(name), "theme %q", name)
	}
	for _, name := range light {
		require.Equal(t, ThemeModeLight, ThemeModeFor(name), "theme %q", name)
	}
}

// TestThemeModeForUnknownTheme verifies an unrecognized name does not panic
// or claim a polarity it cannot back up.
func TestThemeModeForUnknownTheme(t *testing.T) {
	t.Parallel()

	require.Equal(t, ThemeModeUnknown, ThemeModeFor("no-such-theme"))
}

// TestPairedThemeSwapsPolarity checks that a theme with a counterpart is
// swapped when the requested mode differs, and left alone when it matches.
func TestPairedThemeSwapsPolarity(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		mode ThemeMode
		want string
	}{
		{"lany-aurora", ThemeModeLight, "lany-daylight"},
		{"lany-aurora", ThemeModeDark, "lany-aurora"},
		{"lany-daylight", ThemeModeDark, "lany-aurora"},
		{"lany-daylight", ThemeModeLight, "lany-daylight"},
		{"catppuccin-mocha", ThemeModeLight, "catppuccin-latte"},
		{"solarized-light", ThemeModeDark, "solarized-dark"},
		{"lany-aurora", ThemeModeUnknown, "lany-aurora"},
	}
	for _, tc := range tests {
		require.Equal(t, tc.want, PairedTheme(tc.name, tc.mode), "%s/%s", tc.name, tc.mode)
	}
}

// TestPairedThemeWithoutCounterpart verifies a theme with no pair is
// returned unchanged instead of being swapped to an arbitrary theme.
func TestPairedThemeWithoutCounterpart(t *testing.T) {
	t.Parallel()

	// tokyo-night has no light port in the bundled set.
	require.Equal(t, "tokyo-night", PairedTheme("tokyo-night", ThemeModeLight))
	require.Equal(t, "tokyo-night", PairedTheme("tokyo-night", ThemeModeDark))
}

// TestPairedThemeRejectsWrongPolarityPair guards the invariant that a pair
// pointing at the wrong polarity is ignored rather than applied. The map is
// mutated for the test and restored afterwards.
func TestPairedThemeRejectsWrongPolarityPair(t *testing.T) {
	// Not parallel: it mutates the package-level pair table.
	orig, had := DarkLightPairs["tokyo-night"]
	DarkLightPairs["tokyo-night"] = "lany-aurora" // dark, but light was asked for
	t.Cleanup(func() {
		if had {
			DarkLightPairs["tokyo-night"] = orig
		} else {
			delete(DarkLightPairs, "tokyo-night")
		}
	})

	require.Equal(t, "tokyo-night", PairedTheme("tokyo-night", ThemeModeLight))
}

// TestModeFromName verifies the name heuristic only fires on unambiguous
// markers, so an arbitrary name is not misclassified.
func TestModeFromName(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		want ThemeMode
	}{
		{"solarized-light", ThemeModeLight},
		{"foo-light", ThemeModeLight},
		{"catppuccin-latte", ThemeModeLight},
		{"rose-pine-dawn", ThemeModeLight},
		{"one-dark", ThemeModeDark},
		{"tokyo-night", ThemeModeDark},
		{"my-custom", ThemeModeUnknown},
		{"darkroom", ThemeModeUnknown},
	}
	for _, tc := range tests {
		require.Equal(t, tc.want, modeFromName(tc.name), "%s", tc.name)
	}
}
