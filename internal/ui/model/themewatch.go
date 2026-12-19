package model

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/charmbracelet/crush/internal/ui/common"
	"github.com/charmbracelet/crush/internal/ui/styles"
)

// themeReloadInterval is how often the theme watcher polls the theme
// directories for changes. A poll is cheap (hashes a handful of small files)
// and avoids pulling in a filesystem-notification dependency.
const themeReloadInterval = 2 * time.Second

// themeWatchMsg carries the signature of the theme files as of a poll. A
// change in the signature means a theme file was added, removed, or edited.
type themeWatchMsg struct {
	sig string
}

// themeWatchCmd schedules the next poll. The signature is computed off the
// Update loop because it touches the disk.
func themeWatchCmd() tea.Cmd {
	return tea.Tick(themeReloadInterval, func(time.Time) tea.Msg {
		return themeWatchMsg{sig: themeFilesSignature()}
	})
}

// themeFilesSignature returns a cheap fingerprint of every theme file: its
// path and a hash of its contents. Modification time and size are not enough:
// on Windows two same-size writes in quick succession can share a timestamp,
// so an edit would go unnoticed.
func themeFilesSignature() string {
	var b []byte
	for _, dir := range styles.ThemeDirs() {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() || filepath.Ext(e.Name()) != ".json" {
				continue
			}
			data, err := os.ReadFile(filepath.Join(dir, e.Name()))
			if err != nil {
				continue
			}
			sum := sha256.Sum256(data)
			b = append(b, dir...)
			b = append(b, '/')
			b = append(b, e.Name()...)
			b = append(b, '|')
			b = append(b, hex.EncodeToString(sum[:])...)
			b = append(b, '\n')
		}
	}
	return string(b)
}

// reloadActiveTheme re-applies the configured theme after a theme file
// changed. It is a no-op when the user has a host theme or no theme is
// configured, since those do not come from the theme directories.
func (m *UI) reloadActiveTheme() tea.Cmd {
	if m.hostTheme.active {
		return nil
	}
	name := common.ThemeNameFromConfig(m.com.Config())
	if name == "" {
		return nil
	}
	// Reload the theme the auto-switcher would have picked, so editing a
	// paired theme does not silently revert to the wrong polarity.
	name = common.ThemeNameForMode(name, m.followsTerminalTheme(), m.terminalMode)
	s, err := styles.LoadTheme(name)
	if err != nil {
		// A theme that no longer parses keeps the current styles rather than
		// blanking the UI; the error surfaces when the user re-selects it.
		return nil
	}
	m.applyTheme(s)
	return nil
}
