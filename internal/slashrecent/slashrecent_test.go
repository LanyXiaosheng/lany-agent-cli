package slashrecent

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestFilePath(t *testing.T) {
	t.Parallel()

	require.Empty(t, FilePath(""))
	require.Equal(t, FileName, FilePath("."))
	dir := t.TempDir()
	require.Equal(t, filepath.Join(dir, FileName), FilePath(dir))
}

func TestSaveLoadRoundTrip(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows does not support Unix file permissions")
	}
	t.Parallel()

	dir := t.TempDir()
	path := FilePath(dir)
	names := []string{"/review", "skill:テクニック", "/commit", "🚀-deploy"}
	require.NoError(t, Save(path, names))

	info, err := os.Stat(path)
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0o600), info.Mode().Perm())

	loaded := Load(path)
	require.Equal(t, names, loaded)
}

func TestLoadNilCases(t *testing.T) {
	t.Parallel()

	t.Run("empty path", func(t *testing.T) {
		t.Parallel()
		require.Nil(t, Load(""))
	})

	t.Run("missing file", func(t *testing.T) {
		t.Parallel()
		require.Nil(t, Load(filepath.Join(t.TempDir(), "missing.json")))
	})

	t.Run("empty file", func(t *testing.T) {
		t.Parallel()
		path := filepath.Join(t.TempDir(), "empty.json")
		require.NoError(t, os.WriteFile(path, nil, 0o600))
		require.Nil(t, Load(path))
	})

	t.Run("corrupt json", func(t *testing.T) {
		t.Parallel()
		path := filepath.Join(t.TempDir(), "corrupt.json")
		require.NoError(t, os.WriteFile(path, []byte("not json"), 0o600))
		require.Nil(t, Load(path))
	})

	t.Run("wrong json shape", func(t *testing.T) {
		t.Parallel()
		path := filepath.Join(t.TempDir(), "array.json")
		require.NoError(t, os.WriteFile(path, []byte(`["a","b"]`), 0o600))
		require.Nil(t, Load(path))
	})

	t.Run("empty entries", func(t *testing.T) {
		t.Parallel()
		path := filepath.Join(t.TempDir(), "empty_entries.json")
		require.NoError(t, os.WriteFile(path, []byte(`{"version":1,"entries":[]}`), 0o600))
		require.Nil(t, Load(path))
	})

	t.Run("only whitespace entries", func(t *testing.T) {
		t.Parallel()
		path := filepath.Join(t.TempDir(), "blank_entries.json")
		require.NoError(t, os.WriteFile(path, []byte(`{"version":1,"entries":["  ","\t"]}`), 0o600))
		require.Nil(t, Load(path))
	})
}

func TestLoadNormalizes(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), FileName)
	raw := `{"version":1,"entries":[" /a ","/b","","/a","  ","/c /d"]}`
	require.NoError(t, os.WriteFile(path, []byte(raw), 0o600))
	require.Equal(t, []string{"/a", "/b", "/c /d"}, Load(path))
}

func TestInsert(t *testing.T) {
	t.Parallel()

	t.Run("prepends and records recency", func(t *testing.T) {
		t.Parallel()
		got := Insert([]string{"/a", "/b"}, "/c", 10)
		require.Equal(t, []string{"/c", "/a", "/b"}, got)
	})

	t.Run("moves existing entry to front", func(t *testing.T) {
		t.Parallel()
		got := Insert([]string{"/a", "/b", "/c"}, "/b", 10)
		require.Equal(t, []string{"/b", "/a", "/c"}, got)
	})

	t.Run("trims name and names", func(t *testing.T) {
		t.Parallel()
		got := Insert([]string{" /a ", "", "/b"}, "  /c  ", 10)
		require.Equal(t, []string{"/c", "/a", "/b"}, got)
	})

	t.Run("caps to limit", func(t *testing.T) {
		t.Parallel()
		got := Insert([]string{"/a", "/b", "/c"}, "/d", 2)
		require.Equal(t, []string{"/d", "/a"}, got)
	})

	t.Run("non-positive limit uses MaxEntries", func(t *testing.T) {
		t.Parallel()
		names := make([]string, 0, MaxEntries)
		for i := range MaxEntries + 5 {
			names = append(names, "/cmd-"+string(rune('a'+i)))
		}
		got := Insert(names, "/new", 0)
		require.Len(t, got, MaxEntries)
		require.Equal(t, "/new", got[0])
		got = Insert(names, "/new", -3)
		require.Len(t, got, MaxEntries)
		require.Equal(t, "/new", got[0])
	})

	t.Run("empty name returns normalized copy", func(t *testing.T) {
		t.Parallel()
		original := []string{"/a", "/b"}
		got := Insert(original, "   ", 10)
		require.Equal(t, []string{"/a", "/b"}, got)
		got[0] = "/mutated"
		require.Equal(t, []string{"/a", "/b"}, original)
	})

	t.Run("does not mutate input slice", func(t *testing.T) {
		t.Parallel()
		original := []string{"/a", "/b"}
		backup := []string{"/a", "/b"}
		_ = Insert(original, "/c", 10)
		require.Equal(t, backup, original)
	})

	t.Run("exact match is case-sensitive", func(t *testing.T) {
		t.Parallel()
		got := Insert([]string{"/A"}, "/a", 10)
		require.Equal(t, []string{"/a", "/A"}, got)
	})

	t.Run("unicode names", func(t *testing.T) {
		t.Parallel()
		got := Insert([]string{"スキル"}, "スキル", 10)
		require.Equal(t, []string{"スキル"}, got)
	})

	t.Run("empty base", func(t *testing.T) {
		t.Parallel()
		require.Equal(t, []string{"/a"}, Insert(nil, "/a", 10))
	})
}

func TestSaveCreatesNestedDirectoryAndLeavesNoTempFiles(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	nested := filepath.Join(dir, "a", "b", "c")
	path := FilePath(nested)
	require.NoError(t, Save(path, []string{"/one", "/two"}))

	info, err := os.Stat(nested)
	require.NoError(t, err)
	require.True(t, info.IsDir())

	entries, err := os.ReadDir(nested)
	require.NoError(t, err)
	require.Len(t, entries, 1)
	require.Equal(t, FileName, entries[0].Name())
}

func TestSaveEmptyNames(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := FilePath(dir)
	require.NoError(t, Save(path, nil))
	require.Nil(t, Load(path))

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	var file map[string]any
	require.NoError(t, json.Unmarshal(data, &file))
	require.Equal(t, float64(1), file["version"])
	entries, ok := file["entries"].([]any)
	require.True(t, ok)
	require.Empty(t, entries)
}

func TestSaveEmptyPathIsNoOp(t *testing.T) {
	t.Parallel()
	require.NoError(t, Save("", []string{"/a"}))
}

func TestSaveErrors(t *testing.T) {
	t.Parallel()

	t.Run("parent is a regular file", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		parent := filepath.Join(dir, "not-a-dir")
		require.NoError(t, os.WriteFile(parent, []byte("x"), 0o600))
		err := Save(filepath.Join(parent, FileName), []string{"/a"})
		require.Error(t, err)
	})

	t.Run("path is a directory", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		path := filepath.Join(dir, "target")
		require.NoError(t, os.Mkdir(path, 0o700))
		err := Save(path, []string{"/a"})
		require.Error(t, err)

		entries, readErr := os.ReadDir(dir)
		require.NoError(t, readErr)
		require.Len(t, entries, 1)
		require.Equal(t, "target", entries[0].Name())
	})
}
