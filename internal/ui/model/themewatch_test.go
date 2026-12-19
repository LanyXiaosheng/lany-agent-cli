package model

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/charmbracelet/crush/internal/ui/styles"
)

// TestThemeFilesSignatureChangesOnEdit verifies the watcher's fingerprint
// changes when a theme file is added, edited, or removed, so a reload fires
// only on a real change.
func TestThemeFilesSignatureChangesOnEdit(t *testing.T) {
	dir := t.TempDir()
	restore := styles.SetThemeDirsForTest([]string{dir})
	t.Cleanup(restore)

	empty := themeFilesSignature()

	path := filepath.Join(dir, "probe.json")
	require.NoError(t, os.WriteFile(path, []byte(`{"base":"lany-aurora","primary":"#ff0000"}`), 0o644))
	added := themeFilesSignature()
	require.NotEqual(t, empty, added, "adding a file should change the signature")

	require.NoError(t, os.WriteFile(path, []byte(`{"base":"lany-aurora","primary":"#00ff00"}`), 0o644))
	edited := themeFilesSignature()
	require.NotEqual(t, added, edited, "editing a file should change the signature")

	require.NoError(t, os.Remove(path))
	require.Equal(t, empty, themeFilesSignature(), "removing the file restores the signature")
}

// TestThemeFilesSignatureIgnoresNonJSON verifies non-JSON files do not
// trigger a reload.
func TestThemeFilesSignatureIgnoresNonJSON(t *testing.T) {
	dir := t.TempDir()
	restore := styles.SetThemeDirsForTest([]string{dir})
	t.Cleanup(restore)

	before := themeFilesSignature()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("hi"), 0o644))
	require.Equal(t, before, themeFilesSignature())
}
