package model

import (
	"fmt"
	"testing"

	"github.com/charmbracelet/crush/internal/config"
	"github.com/charmbracelet/crush/internal/ui/styles"
	"github.com/stretchr/testify/require"
)

// followCfg builds a config with auto theme switching set the given way.
func followCfg(follow bool, theme string) *config.Config {
	return &config.Config{
		Options: &config.Options{
			TUI: &config.TUIOptions{
				ActiveTheme:         theme,
				FollowTerminalTheme: &follow,
			},
		},
	}
}

// TestHandleTerminalModeSwapsWhenFollowing verifies a polarity change swaps
// the configured theme for its counterpart.
func TestHandleTerminalModeSwapsWhenFollowing(t *testing.T) {
	isolateThemeFiles(t)
	m := newHostThemeTestUI(t, followCfg(true, "lany-aurora"))
	// The seed polarity is dark (lany-aurora); a switch to light must swap.
	m.terminalMode = styles.ThemeModeDark
	m.applyTheme(styles.ThemeFromConfig("lany-aurora"))

	cmd := m.handleTerminalMode(styles.ThemeModeLight)
	require.Nil(t, cmd)
	require.Equal(t, styles.ThemeModeLight, m.terminalMode)

	// lany-daylight is the light counterpart of lany-aurora; its primary
	// differs from the aurora one, which proves the styles were rebuilt.
	require.Equal(t, primaryOfStyles(styles.ThemeFromConfig("lany-daylight")), primaryOf(m))
}

// TestHandleTerminalModeNoSwapWhenOff verifies the setting is honored: with
// auto switching off, a polarity change records the mode but changes no
// styles.
func TestHandleTerminalModeNoSwapWhenOff(t *testing.T) {
	isolateThemeFiles(t)
	m := newHostThemeTestUI(t, followCfg(false, "lany-aurora"))
	m.terminalMode = styles.ThemeModeDark
	m.applyTheme(styles.ThemeFromConfig("lany-aurora"))
	before := primaryOf(m)

	require.Nil(t, m.handleTerminalMode(styles.ThemeModeLight))
	require.Equal(t, styles.ThemeModeLight, m.terminalMode)
	require.Equal(t, before, primaryOf(m), "styles must not change when auto switching is off")
}

// TestHandleTerminalModeIgnoresRepeat verifies a repeated report of the same
// mode is a no-op, so the per-frame sources do not thrash the theme.
func TestHandleTerminalModeIgnoresRepeat(t *testing.T) {
	isolateThemeFiles(t)
	m := newHostThemeTestUI(t, followCfg(true, "lany-aurora"))
	m.terminalMode = styles.ThemeModeDark

	require.Nil(t, m.handleTerminalMode(styles.ThemeModeDark))
	require.Equal(t, styles.ThemeModeDark, m.terminalMode)
}

// TestHandleTerminalModeIgnoresUnknown verifies an unknown report never
// changes the recorded mode.
func TestHandleTerminalModeIgnoresUnknown(t *testing.T) {
	isolateThemeFiles(t)
	m := newHostThemeTestUI(t, followCfg(true, "lany-aurora"))
	m.terminalMode = styles.ThemeModeDark

	require.Nil(t, m.handleTerminalMode(styles.ThemeModeUnknown))
	require.Equal(t, styles.ThemeModeDark, m.terminalMode)
}

// TestHandleTerminalModeNoCounterpartKeepsTheme verifies a theme with no
// light or dark pair stays put when the polarity changes.
func TestHandleTerminalModeNoCounterpartKeepsTheme(t *testing.T) {
	isolateThemeFiles(t)
	m := newHostThemeTestUI(t, followCfg(true, "tokyo-night"))
	m.terminalMode = styles.ThemeModeDark
	m.applyTheme(styles.ThemeFromConfig("tokyo-night"))
	before := primaryOf(m)

	require.Nil(t, m.handleTerminalMode(styles.ThemeModeLight))
	require.Equal(t, before, primaryOf(m))
}

// TestSwapThemeForModeHonorsHostTheme verifies a host theme is never
// overridden by the auto switcher.
func TestSwapThemeForModeHonorsHostTheme(t *testing.T) {
	isolateThemeFiles(t)
	m := newHostThemeTestUI(t, followCfg(true, "lany-aurora"))
	m.hostTheme.active = true
	before := primaryOf(m)

	require.Nil(t, m.swapThemeForMode(styles.ThemeModeLight))
	require.Equal(t, before, primaryOf(m))
}

// primaryOfStyles reports the primary color of a Styles value without
// needing a UI, so a test can compare against a freshly loaded theme.
func primaryOfStyles(s styles.Styles) string {
	r, g, b, _ := s.WorkingGradFromColor.RGBA()
	return fmt.Sprintf("#%02x%02x%02x", r>>8, g>>8, b>>8)
}
