package common

import (
	"strings"

	"github.com/charmbracelet/crush/internal/ui/styles"
	uv "github.com/charmbracelet/ultraviolet"
)

// TerminalModeFromEnv reads the terminal's light or dark appearance from
// COLORFGBG, which terminals such as iTerm2, Konsole, and rxvt export as
// "foreground;background" with ANSI color indices.
//
// A background index of 0-6 or 8 is dark; 7 and 9-15 are light. A missing
// variable, or an index outside that range, yields ThemeModeUnknown so the
// caller can fall back to asking the terminal directly.
func TerminalModeFromEnv(env uv.Environ) styles.ThemeMode {
	raw, ok := env.LookupEnv("COLORFGBG")
	if !ok || raw == "" {
		return styles.ThemeModeUnknown
	}
	// Some terminals append extra fields; the background is the last one.
	parts := strings.Split(raw, ";")
	bg := strings.TrimSpace(parts[len(parts)-1])
	switch bg {
	case "0", "1", "2", "3", "4", "5", "6", "8":
		return styles.ThemeModeDark
	case "7", "9", "10", "11", "12", "13", "14", "15":
		return styles.ThemeModeLight
	}
	return styles.ThemeModeUnknown
}

// TerminalModeFromDark maps a boolean dark flag, as Bubble Tea reports for a
// background color reply, onto a [styles.ThemeMode].
func TerminalModeFromDark(dark bool) styles.ThemeMode {
	if dark {
		return styles.ThemeModeDark
	}
	return styles.ThemeModeLight
}

// ThemeNameForMode resolves a configured theme name against the terminal's
// appearance. When auto switching is on and the theme has a counterpart of
// the terminal's polarity, that counterpart is returned; otherwise the name
// is returned unchanged.
//
// An unknown mode, or auto switching being off, never changes the name.
func ThemeNameForMode(name string, follow bool, mode styles.ThemeMode) string {
	if !follow || mode == styles.ThemeModeUnknown {
		return name
	}
	return styles.PairedTheme(name, mode)
}
