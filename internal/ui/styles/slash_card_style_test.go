package styles

import (
	"fmt"
	"image/color"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/stretchr/testify/require"
)

// slashCardThemeColor returns a hex string for a set color, failing the test
// if the color is missing or unset.
func slashCardThemeColor(t *testing.T, c color.Color, name string) string {
	t.Helper()
	require.NotNil(t, c, "%s is nil", name)
	_, isNoColor := c.(lipgloss.NoColor)
	require.False(t, isNoColor, "%s is not set", name)
	r, g, b, _ := c.RGBA()
	return fmt.Sprintf("#%02x%02x%02x", r>>8, g>>8, b>>8)
}

// TestSlashCardStyles verifies the slash completion card has distinct tinted
// panel bands, accent foregrounds, and padded footer keycaps on both built-in
// Lany themes.
func TestSlashCardStyles(t *testing.T) {
	t.Parallel()

	// LanyDaylight has no exported constructor; build it the same way
	// LoadTheme does for the built-in "lany-daylight" theme.
	daylight := lanyDaylightOverrides(quickStyle(lanyDaylightOpts()))
	themes := map[string]Styles{
		"LanyAurora":   LanyAurora(),
		"LanyDaylight": daylight,
	}
	for name, s := range themes {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			cardBg := slashCardThemeColor(t, s.Completions.Card.GetBackground(), "Card background")
			headerBg := slashCardThemeColor(t, s.Completions.CardHeader.GetBackground(), "CardHeader background")
			footerBg := slashCardThemeColor(t, s.Completions.CardFooter.GetBackground(), "CardFooter background")
			require.NotEqual(t, cardBg, headerBg, "CardHeader background should differ from Card")
			require.NotEqual(t, cardBg, footerBg, "CardFooter background should differ from Card")

			slashCardThemeColor(t, s.Completions.Skill.GetForeground(), "Skill foreground")
			slashCardThemeColor(t, s.Completions.Action.GetForeground(), "Action foreground")

			slashCardThemeColor(t, s.Completions.FooterKey.GetBackground(), "FooterKey background")
			require.Greater(t, s.Completions.FooterKey.GetHorizontalFrameSize(), 0,
				"FooterKey should have horizontal padding")
		})
	}
}
