package common

import (
	"testing"

	"github.com/charmbracelet/crush/internal/config"
	"github.com/charmbracelet/crush/internal/ui/styles"
	"github.com/charmbracelet/crush/internal/workspace"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/stretchr/testify/require"
)

func TestTerminalModeFromEnv(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		env  uv.Environ
		want styles.ThemeMode
	}{
		{"unset", nil, styles.ThemeModeUnknown},
		{"empty", uv.Environ{"COLORFGBG="}, styles.ThemeModeUnknown},
		{"dark background", uv.Environ{"COLORFGBG=15;0"}, styles.ThemeModeDark},
		{"dark mid", uv.Environ{"COLORFGBG=7;4"}, styles.ThemeModeDark},
		{"light background", uv.Environ{"COLORFGBG=0;15"}, styles.ThemeModeLight},
		{"light seven", uv.Environ{"COLORFGBG=0;7"}, styles.ThemeModeLight},
		{"extra fields", uv.Environ{"COLORFGBG=0;default;15"}, styles.ThemeModeLight},
		{"unparseable", uv.Environ{"COLORFGBG=garbage"}, styles.ThemeModeUnknown},
	}
	for _, tc := range tests {
		require.Equal(t, tc.want, TerminalModeFromEnv(tc.env), tc.name)
	}
}

func TestTerminalModeFromDark(t *testing.T) {
	t.Parallel()

	require.Equal(t, styles.ThemeModeDark, TerminalModeFromDark(true))
	require.Equal(t, styles.ThemeModeLight, TerminalModeFromDark(false))
}

func TestThemeNameForMode(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		theme  string
		follow bool
		mode   styles.ThemeMode
		want   string
	}{
		{"follow off keeps theme", "lany-aurora", false, styles.ThemeModeLight, "lany-aurora"},
		{"unknown mode keeps theme", "lany-aurora", true, styles.ThemeModeUnknown, "lany-aurora"},
		{"matching mode keeps theme", "lany-aurora", true, styles.ThemeModeDark, "lany-aurora"},
		{"mismatched mode swaps", "lany-aurora", true, styles.ThemeModeLight, "lany-daylight"},
		{"light theme in dark terminal", "lany-daylight", true, styles.ThemeModeDark, "lany-aurora"},
		{"no counterpart keeps theme", "tokyo-night", true, styles.ThemeModeLight, "tokyo-night"},
	}
	for _, tc := range tests {
		require.Equal(t, tc.want, ThemeNameForMode(tc.theme, tc.follow, tc.mode), tc.name)
	}
}

// defaultCommonWorkspace is a minimal workspace stub that only reports a
// config, enough for DefaultCommon to resolve a theme.
type defaultCommonWorkspace struct {
	workspace.Workspace
	cfg *config.Config
}

func (w *defaultCommonWorkspace) Config() *config.Config { return w.cfg }

// TestDefaultCommonFollowsTerminalAtStartup verifies the startup theme is
// resolved against COLORFGBG when auto switching is on, so the first frame
// is already in the terminal's polarity.
func TestDefaultCommonFollowsTerminalAtStartup(t *testing.T) {
	// Not parallel: t.Setenv forbids it.
	t.Setenv("COLORFGBG", "0;15") // light terminal

	follow := true
	cfg := &config.Config{Options: &config.Options{TUI: &config.TUIOptions{
		ActiveTheme:         "lany-aurora",
		FollowTerminalTheme: &follow,
	}}}
	com := DefaultCommon(&defaultCommonWorkspace{cfg: cfg})

	want := styles.ThemeFromConfig("lany-daylight")
	require.Equal(t, want.WorkingGradFromColor, com.Styles.WorkingGradFromColor,
		"a light terminal should start on the light counterpart")
}

// TestDefaultCommonKeepsThemeWhenFollowOff verifies that without auto
// switching the configured theme is used verbatim, even on the opposite
// polarity.
func TestDefaultCommonKeepsThemeWhenFollowOff(t *testing.T) {
	t.Setenv("COLORFGBG", "0;15") // light terminal

	follow := false
	cfg := &config.Config{Options: &config.Options{TUI: &config.TUIOptions{
		ActiveTheme:         "lany-aurora",
		FollowTerminalTheme: &follow,
	}}}
	com := DefaultCommon(&defaultCommonWorkspace{cfg: cfg})

	want := styles.ThemeFromConfig("lany-aurora")
	require.Equal(t, want.WorkingGradFromColor, com.Styles.WorkingGradFromColor)
}
