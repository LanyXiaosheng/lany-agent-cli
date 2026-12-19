package styles

import (
	"embed"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"
)

// bundledThemesFS holds the theme JSON files compiled into the binary. Each
// file only lists the palette fields that differ from its base, so a new
// theme costs a dozen lines instead of the full 56-token palette.
//
//go:embed themes/*.json
var bundledThemesFS embed.FS

var (
	bundledThemesOnce sync.Once
	bundledThemes     map[string]*ThemeFile
	bundledThemesErr  error
)

// loadBundledThemes parses the embedded theme files once. A file that fails
// to parse is skipped so one bad theme cannot take down the rest.
func loadBundledThemes() {
	bundledThemesOnce.Do(func() {
		bundledThemes = map[string]*ThemeFile{}
		entries, err := bundledThemesFS.ReadDir("themes")
		if err != nil {
			bundledThemesErr = err
			return
		}
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
				continue
			}
			data, err := bundledThemesFS.ReadFile("themes/" + e.Name())
			if err != nil {
				continue
			}
			var tf ThemeFile
			if err := json.Unmarshal(data, &tf); err != nil {
				continue
			}
			if err := tf.Validate(); err != nil {
				continue
			}
			name := strings.TrimSuffix(e.Name(), ".json")
			bundledThemes[name] = &tf
		}
	})
}

// BundledThemeNames returns the names of the embedded themes, sorted.
func BundledThemeNames() []string {
	loadBundledThemes()
	names := make([]string, 0, len(bundledThemes))
	for name := range bundledThemes {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// bundledTheme returns the embedded theme with the given name, or nil.
func bundledTheme(name string) *ThemeFile {
	loadBundledThemes()
	return bundledThemes[name]
}

// loadBundledThemeStyles resolves an embedded theme into Styles. It is used
// when no built-in function and no user file matches the name.
func loadBundledThemeStyles(name string) (Styles, error) {
	tf := bundledTheme(name)
	if tf == nil {
		return Styles{}, fmt.Errorf("unknown bundled theme %q", name)
	}
	return LoadThemeSpec(tf.Base, tf.Palette, tf.Syntax)
}
