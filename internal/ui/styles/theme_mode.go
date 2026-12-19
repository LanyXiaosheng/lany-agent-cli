package styles

import (
	"strings"
)

// ThemeMode describes whether a theme is meant for a dark or a light
// terminal background. The zero value means the mode is unknown, which is
// what themes that name themselves ambiguously fall back to.
type ThemeMode int

const (
	// ThemeModeUnknown means the theme's background polarity could not be
	// determined. Auto switching leaves such themes alone.
	ThemeModeUnknown ThemeMode = iota
	// ThemeModeDark means the theme assumes a dark terminal background.
	ThemeModeDark
	// ThemeModeLight means the theme assumes a light terminal background.
	ThemeModeLight
)

// String returns a stable identifier for the mode.
func (m ThemeMode) String() string {
	switch m {
	case ThemeModeDark:
		return "dark"
	case ThemeModeLight:
		return "light"
	default:
		return "unknown"
	}
}

// themeLightNames lists the built-in themes that are meant for a light
// terminal. Anything not listed here and not classified by name below is
// treated as dark, because the overwhelming majority of terminal themes
// are dark. Names are the normalized built-in keys.
var themeLightNames = map[string]bool{
	"lany-daylight":    true,
	"catppuccin-latte": true,
	"solarized-light":  true,
	"gruvbox-light":    true,
	"github-light":     true,
	"rose-pine-dawn":   true,
}

// ThemeModeFor classifies a theme by name without loading it. Built-in
// names are checked against an explicit list first, then against a suffix
// heuristic so a user theme named "foo-light" is classified correctly
// without an entry here. When the name carries no hint, the theme is
// resolved and its background luminance decides.
//
// The luminance check is a fallback, not the primary path: resolving a
// theme reads a file and builds a full Styles struct, so callers that only
// need to compare two known names should not pay for it.
func ThemeModeFor(name string) ThemeMode {
	key := normalizeThemeName(name)
	if key == "" {
		key = DefaultThemeName
	}
	if themeLightNames[key] {
		return ThemeModeLight
	}
	if m := modeFromName(key); m != ThemeModeUnknown {
		return m
	}
	// No hint in the name: ask the theme itself.
	p, err := ThemePalette(key)
	if err != nil {
		return ThemeModeUnknown
	}
	return modeFromPalette(p)
}

// modeFromName guesses a theme's polarity from its name. It returns
// ThemeModeUnknown when the name says nothing either way, so the caller
// can fall back to inspecting the palette.
//
// Only unambiguous markers are accepted. A bare substring match on "dark"
// would misfire on names like "darkroom" or "darker-than-light", so the
// dark rule looks for whole-word markers ("night", "midnight") and the
// light rule for the usual "-light"/"-latte"/"-dawn" suffixes.
func modeFromName(name string) ThemeMode {
	key := strings.ToLower(name)
	switch {
	case strings.HasSuffix(key, "-light"), strings.HasSuffix(key, "_light"),
		strings.HasSuffix(key, " light"), strings.HasSuffix(key, "-daylight"),
		strings.HasSuffix(key, "-latte"), strings.HasSuffix(key, "-dawn"),
		strings.HasSuffix(key, "-paper"), strings.HasSuffix(key, "-snow"):
		return ThemeModeLight
	case strings.HasSuffix(key, "-dark"), strings.HasSuffix(key, "_dark"),
		strings.HasSuffix(key, " dark"), strings.HasSuffix(key, "-night"),
		strings.HasSuffix(key, "-midnight"), strings.Contains(key, "night"):
		return ThemeModeDark
	}
	return ThemeModeUnknown
}

// modeFromPalette classifies a resolved palette by the luminance of its
// background. A background at or above the midpoint is treated as light,
// which matches how the WCAG contrast math in quickStyle treats the two
// halves of the range.
func modeFromPalette(p Palette) ThemeMode {
	c := resolveColor(p.BgBase, nil)
	if c == nil {
		return ThemeModeUnknown
	}
	lum := wcagLuminance(c)
	if lum >= 0.5 {
		return ThemeModeLight
	}
	return ThemeModeDark
}

// DarkLightPairs maps a theme name to the theme that should replace it when
// the terminal switches to the opposite polarity. Both directions are
// listed explicitly rather than derived, because there is no reliable way
// to synthesize a light variant of an arbitrary dark palette: the accents
// that read well on black are usually illegible on white.
//
// A theme missing from this map is simply left in place when the terminal
// polarity changes. Auto switching never invents a theme.
var DarkLightPairs = map[string]string{
	// Lany's own family. lany-ansi is absent on purpose: it is already the
	// terminal's own palette, so there is nothing better to swap to and the
	// user's terminal colors are the whole point of that theme.
	"lany-aurora":     "lany-daylight",
	"lany-daylight":   "lany-aurora",
	"lany-ink":        "lany-daylight",
	"lany-daltonized": "lany-daylight",

	// Bundled ports that ship both polarities.
	"catppuccin-mocha": "catppuccin-latte",
	"catppuccin-latte": "catppuccin-mocha",
	"solarized-dark":   "solarized-light",
	"solarized-light":  "solarized-dark",
	"gruvbox-dark":     "gruvbox-light",
	"gruvbox-light":    "gruvbox-dark",
	"rose-pine":        "rose-pine-dawn",
	"rose-pine-moon":   "rose-pine-dawn",
	"rose-pine-dawn":   "rose-pine",
	"github-light":     "lany-aurora",
}

// PairedTheme returns the theme that should stand in for name when the
// terminal is in the given mode. It returns name unchanged when no usable
// pair is known, so callers can apply the result unconditionally.
//
// A pair is only returned when the replacement actually has the requested
// polarity; a mapping that points at a theme of the wrong mode is ignored
// rather than applied, because a wrong-polarity theme is worse than
// leaving the user's own choice in place.
func PairedTheme(name string, mode ThemeMode) string {
	if name == "" {
		name = DefaultThemeName
	}
	key := normalizeThemeName(name)
	if mode == ThemeModeUnknown || ThemeModeFor(key) == mode {
		return key
	}
	paired, ok := DarkLightPairs[key]
	if !ok {
		return key
	}
	if ThemeModeFor(paired) != mode {
		return key
	}
	return normalizeThemeName(paired)
}
