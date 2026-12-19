// Package slashrecent persists a small most-recently-used list of slash
// command and skill names.
package slashrecent

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// FileName is the base name of the file that stores recent names.
const FileName = "slash_recent.json"

// MaxEntries is the default cap on the number of recent names kept.
const MaxEntries = 20

// fileFormat is the on-disk JSON representation of recent names.
type fileFormat struct {
	Version int      `json:"version"`
	Entries []string `json:"entries"`
}

// FilePath returns the path to the recent-names file inside dataDir. It
// returns an empty string when dataDir is empty.
func FilePath(dataDir string) string {
	if dataDir == "" {
		return ""
	}
	return filepath.Join(dataDir, FileName)
}

// Load reads the recent names stored at path, most recent first. It returns
// nil when path is empty, the file is missing or unreadable, the contents
// are not valid JSON, or there are no usable entries.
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

// Insert prepends name to names as the most recent entry, removing any
// earlier identical entry and capping the result at limit entries. A
// non-positive limit uses MaxEntries. Names are trimmed, empty entries are
// skipped, and duplicates are removed while preserving order. The input
// slice is never mutated. An empty (or whitespace-only) name returns a
// normalized copy of names.
func Insert(names []string, name string, limit int) []string {
	if limit <= 0 {
		limit = MaxEntries
	}
	cleaned := normalize(names)
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return cleaned
	}
	out := make([]string, 0, len(cleaned)+1)
	out = append(out, trimmed)
	for _, existing := range cleaned {
		if existing == trimmed {
			continue
		}
		out = append(out, existing)
	}
	if len(out) > limit {
		out = out[:limit]
	}
	return out
}

// Save writes names to path atomically. It is a no-op when path is empty.
// The parent directory is created with 0o700 permissions, and the file is
// written to a 0o600 temp file in the same directory before being renamed
// into place. The temp file is removed on any error.
func Save(path string, names []string) error {
	if path == "" {
		return nil
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create recent dir: %w", err)
	}
	entries := names
	if entries == nil {
		entries = []string{}
	}
	data, err := json.Marshal(fileFormat{
		Version: 1,
		Entries: entries,
	})
	if err != nil {
		return fmt.Errorf("encode recent names: %w", err)
	}
	data = append(data, '\n')

	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return fmt.Errorf("create temp recent file: %w", err)
	}
	tmpPath := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
	}
	if err := tmp.Chmod(0o600); err != nil {
		cleanup()
		return fmt.Errorf("chmod temp recent file: %w", err)
	}
	if _, err := tmp.Write(data); err != nil {
		cleanup()
		return fmt.Errorf("write temp recent file: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		cleanup()
		return fmt.Errorf("sync temp recent file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("close temp recent file: %w", err)
	}
	if err := os.Rename(tmpPath, path); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("rename temp recent file: %w", err)
	}
	return nil
}

// normalize trims each name, skips empty entries, and removes duplicates
// while preserving the original order. It returns nil when no usable
// entries remain.
func normalize(names []string) []string {
	if len(names) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(names))
	out := make([]string, 0, len(names))
	for _, name := range names {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		if _, ok := seen[name]; ok {
			continue
		}
		seen[name] = struct{}{}
		out = append(out, name)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
