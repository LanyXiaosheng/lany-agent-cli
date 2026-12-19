package model

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/charmbracelet/crush/internal/history"
	"github.com/stretchr/testify/require"
)

func testSessionFile(path, first, latest string, firstV, latestV int64) SessionFile {
	return SessionFile{
		FirstVersion:  history.File{Path: path, Content: first, Version: firstV},
		LatestVersion: history.File{Path: path, Content: latest, Version: latestV},
		Additions:     2,
		Deletions:     1,
	}
}

func TestResolveSessionFiles(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	a := filepath.Join(dir, "a", "main.go")
	b := filepath.Join(dir, "b", "main.go")
	c := filepath.Join(dir, "readme.md")
	files := []SessionFile{testSessionFile(a, "1", "2", 0, 1), testSessionFile(b, "1", "2", 0, 1), testSessionFile(c, "1", "2", 0, 1)}

	got, err := resolveSessionFiles(files, "a/main.go", dir)
	require.NoError(t, err)
	require.Len(t, got, 1)
	require.Equal(t, a, got[0].LatestVersion.Path)

	got, err = resolveSessionFiles(files, a, dir)
	require.NoError(t, err)
	require.Equal(t, a, got[0].LatestVersion.Path)

	_, err = resolveSessionFiles(files, "main.go", dir)
	require.ErrorContains(t, err, "匹配到多个文件")

	_, err = resolveSessionFiles(files, "missing.go", dir)
	require.ErrorContains(t, err, "没有修改过")
}

func TestBuildDiffRows(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	files := []SessionFile{
		testSessionFile(filepath.Join(dir, "main.go"), "a", "b", 0, 1),
		{FirstVersion: history.File{Path: filepath.Join(dir, "same.txt")}, LatestVersion: history.File{Path: filepath.Join(dir, "same.txt")}},
	}
	rows := buildDiffRows(files, dir)
	require.Len(t, rows, 3)
	require.Contains(t, rows[0].Value, "共 2 个文件")
	require.Contains(t, rows[0].Value, "+2 −1")
	require.Equal(t, "main.go", rows[1].Label)
	require.Equal(t, "+2 −1", rows[1].Value)
	require.Equal(t, "same.txt", rows[2].Label)
	require.Equal(t, "无文本差异", rows[2].Value)
}

func TestPreviousVersionContent(t *testing.T) {
	t.Parallel()

	versions := []history.File{
		{Path: "/a.go", Content: "v0", Version: 0},
		{Path: "/a.go", Content: "v1", Version: 1},
		{Path: "/a.go", Content: "v2", Version: 2},
		{Path: "/b.go", Content: "b", Version: 0},
	}
	content, ok := previousVersionContent(versions, "/a.go")
	require.True(t, ok)
	require.Equal(t, "v1", content)

	_, ok = previousVersionContent(versions, "/b.go")
	require.False(t, ok)
	_, ok = previousVersionContent(versions, "/missing.go")
	require.False(t, ok)
}

func TestRestoreFileContent(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "nested", "file.go")
	require.NoError(t, restoreFileContent(path, "original"))
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, "original", string(data))
	info, err := os.Stat(path)
	require.NoError(t, err)
	// Windows does not map Go's permission bits onto real ACLs, so the
	// mode read back is not the one requested.
	if runtime.GOOS != "windows" {
		require.Equal(t, os.FileMode(0o644), info.Mode().Perm())
	}

	require.NoError(t, os.Chmod(path, 0o755))
	require.NoError(t, restoreFileContent(path, "updated"))
	info, err = os.Stat(path)
	require.NoError(t, err)
	if runtime.GOOS != "windows" {
		require.Equal(t, os.FileMode(0o755), info.Mode().Perm(), "existing permissions are preserved")
	}
	data, err = os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, "updated", string(data))
}

func TestFilterSessionFiles(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	files := []SessionFile{
		testSessionFile(filepath.Join(dir, "src", "main.go"), "", "", 0, 1),
		testSessionFile(filepath.Join(dir, "README.md"), "", "", 0, 1),
	}
	got := filterSessionFiles(files, "MAIN", dir)
	require.Len(t, got, 1)
	require.Equal(t, filepath.Join(dir, "src", "main.go"), got[0].LatestVersion.Path)
	require.Len(t, filterSessionFiles(files, "readme", dir), 1)
	require.Empty(t, filterSessionFiles(files, "nothing", dir))
}
