// Package sessionpin persists the set of session IDs the user pinned to
// the top of the sessions dialog.
package sessionpin

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// FileName is the base name of the file that stores pinned session IDs.
const FileName = "pinned_sessions.json"

// fileFormat is the on-disk JSON representation of pinned IDs.
type fileFormat struct {
	Version int      `json:"version"`
	Entries []string `json:"entries"`
}

// FilePath returns the path to the pinned-sessions file inside dataDir. It
// returns an empty string when dataDir is empty.
func FilePath(dataDir string) string {
	if dataDir == "" {
		return ""
	}
	return filepath.Join(dataDir, FileName)
}

// Load reads the pinned session IDs stored at path. It returns nil when
// path is empty, the file is missing or unreadable, the contents are not
// valid JSON, or there are no usable entries.
func Load(path string) []string {
	if path == "" {
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var file fileFormat
	if err := json.Unmarshal(data, &file); err != nil {
		return nil
	}
	return normalize(file.Entries)
}

// IsPinned reports whether id is in ids.
func IsPinned(ids []string, id string) bool {
	return slices.Contains(ids, id)
}

// Toggle adds id to ids when absent and removes it when present. IDs are
// trimmed, empty entries are skipped, and the input slice is never
// mutated.
func Toggle(ids []string, id string) []string {
	cleaned := normalize(ids)
	id = strings.TrimSpace(id)
	if id == "" {
		return cleaned
	}
	out := make([]string, 0, len(cleaned)+1)
	found := false
	for _, existing := range cleaned {
		if existing == id {
			found = true
			continue
		}
		out = append(out, existing)
	}
	if !found {
		out = append(out, id)
	}
	return out
}

// Save writes ids to path atomically. It is a no-op when path is empty.
// The parent directory is created with 0o700 permissions, and the file is
// written to a 0o600 temp file in the same directory before being renamed
// into place. The temp file is removed on any error.
func Save(path string, ids []string) error {
	if path == "" {
		return nil
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create pin dir: %w", err)
	}
	entries := normalize(ids)
	if entries == nil {
		entries = []string{}
	}
	data, err := json.Marshal(fileFormat{
		Version: 1,
		Entries: entries,
	})
	if err != nil {
		return fmt.Errorf("encode pinned sessions: %w", err)
	}
	data = append(data, '\n')

	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return fmt.Errorf("create temp pin file: %w", err)
	}
	tmpPath := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
	}
	if err := tmp.Chmod(0o600); err != nil {
		cleanup()
		return fmt.Errorf("chmod temp pin file: %w", err)
	}
	if _, err := tmp.Write(data); err != nil {
		cleanup()
		return fmt.Errorf("write temp pin file: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		cleanup()
		return fmt.Errorf("sync temp pin file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("close temp pin file: %w", err)
	}
	if err := os.Rename(tmpPath, path); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("replace pin file: %w", err)
	}
	return nil
}

// normalize trims entries, drops empty and duplicate IDs, and preserves
// order. It returns nil for an empty result.
func normalize(ids []string) []string {
	out := make([]string, 0, len(ids))
	seen := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
