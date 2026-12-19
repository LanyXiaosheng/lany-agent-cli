package model

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/charmbracelet/crush/internal/ui/common"
	"github.com/charmbracelet/crush/internal/ui/styles"
)

// terminalModeMsg reports the terminal's light or dark appearance. It is
// produced from three sources, in the order the terminal ecosystem makes
// them available:
//
//  1. COLORFGBG, read synchronously at construction so the first frame is
//     already in the right polarity.
//  2. The OSC 11 background-color reply, delivered as a
//     tea.BackgroundColorMsg after [tea.RequestBackgroundColor]. This is
//     the most accurate source but needs a terminal that answers.
//  3. The DEC mode 2031 report, delivered as ultraviolet's
//     DarkColorSchemeEvent or LightColorSchemeEvent. It only arrives when
//     the terminal reports appearance changes, which makes it the only
//     source that fires again while the app runs.
//
// An unknown mode is never sent: a source that cannot tell dark from light
// is ignored, so the active theme is never swapped on a guess.
type terminalModeMsg struct {
	mode styles.ThemeMode
}

// terminalModeQueryCmd asks the terminal for its background color and,
// when it supports the protocol, turns on the light/dark appearance report.
//
// Bubble Tea enables focus and paste reporting from the View, but it has no
// switch for DEC mode 2031, the mode that makes a terminal push a
// dark/light report whenever the OS appearance changes. Without enabling it
// the ultraviolet DarkColorSchemeEvent and LightColorSchemeEvent never
// arrive, so the only source that fires again while the app runs would be
// dead code. The request is harmless on terminals that do not implement it.
func terminalModeQueryCmd() tea.Cmd {
	seq := ansi.SetModeLightDark + ansi.RequestModeLightDark + ansi.RequestLightDarkReport
	return tea.Batch(tea.RequestBackgroundColor, tea.Raw(seq))
}

// terminalModeResetCmd turns the appearance report back off. It runs on
// quit so the terminal is not left reporting to whatever runs next.
func terminalModeResetCmd() tea.Cmd {
	return tea.Raw(ansi.ResetModeLightDark)
}

// handleTerminalMode records a detected terminal appearance and swaps the
// theme when the user asked it to follow the terminal. A repeat of the
// known mode is dropped, so the per-frame sources cost nothing after the
// first report.
//
// The startup polarity is seeded from COLORFGBG at construction. When that
// variable was missing the field is still unknown here, and this first
// report is what makes the swap happen, so a terminal without COLORFGBG is
// corrected as soon as it answers rather than staying on the wrong theme.
func (m *UI) handleTerminalMode(mode styles.ThemeMode) tea.Cmd {
	if mode == styles.ThemeModeUnknown || mode == m.terminalMode {
		return nil
	}
	m.terminalMode = mode
	if !m.followsTerminalTheme() {
		return nil
	}
	return m.swapThemeForMode(mode)
}

// followsTerminalTheme reports whether the user opted into auto switching.
func (m *UI) followsTerminalTheme() bool {
	cfg := m.com.Config()
	return cfg != nil && cfg.Options != nil && cfg.Options.TUI.FollowsTerminalTheme()
}

// swapThemeForMode applies the light or dark counterpart of the active
// theme. It returns nil when the theme has no counterpart for the requested
// mode, so a theme the user picked that has no pair stays as it is.
//
// The styles are built here rather than in a command because the swap is
// rare (a terminal appearance change) and the dialog preview backup needs
// the new styles on the update loop anyway.
func (m *UI) swapThemeForMode(mode styles.ThemeMode) tea.Cmd {
	if m.hostTheme.active {
		return nil
	}
	active := common.ThemeNameFromConfig(m.com.Config())
	if active == "" {
		active = styles.DefaultThemeName
	}
	target := styles.PairedTheme(active, mode)
	if strings.EqualFold(target, active) {
		return nil
	}
	s, err := styles.LoadTheme(target)
	if err != nil {
		// A counterpart that no longer loads leaves the current theme in
		// place; the failure is not worth interrupting the user over.
		return nil
	}
	m.applyTheme(s)
	return nil
}
