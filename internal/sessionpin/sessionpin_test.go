package sessionpin

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestFilePath(t *testing.T) {
	t.Parallel()
	require.Empty(t, FilePath(""))
	require.Equal(t, filepath.Join("/data", FileName), FilePath("/data"))
}

func TestSaveAndLoad(t *testing.T) {
	t.Parallel()
	path := FilePath(t.TempDir())
	require.NoError(t, Save(path, []string{" a ", "b", "a", ""}))
	require.Equal(t, []string{"a", "b"}, Load(path))

	info, err := os.Stat(path)
	require.NoError(t, err)
	if runtime.GOOS != "windows" {
		// Windows does not map Go's permission bits onto real ACLs, so
		// the mode read back is not the one requested.
		require.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	}
}

func TestLoadMissingOrInvalid(t *testing.T) {
	t.Parallel()
	require.Nil(t, Load(""))
	require.Nil(t, Load(filepath.Join(t.TempDir(), "missing.json")))

	path := FilePath(t.TempDir())
	require.NoError(t, os.WriteFile(path, []byte("not json"), 0o600))
	require.Nil(t, Load(path))
}

func TestSaveEmptyClears(t *testing.T) {
	t.Parallel()
	path := FilePath(t.TempDir())
	require.NoError(t, Save(path, []string{"a"}))
	require.NoError(t, Save(path, nil))
	require.Nil(t, Load(path))
}

func TestToggle(t *testing.T) {
	t.Parallel()
	ids := Toggle(nil, "a")
	require.Equal(t, []string{"a"}, ids)
	ids = Toggle(ids, "b")
	require.Equal(t, []string{"a", "b"}, ids)
	ids = Toggle(ids, "a")
	require.Equal(t, []string{"b"}, ids)
	require.Equal(t, []string{"b"}, Toggle([]string{"b", "b"}, "  "))
	require.True(t, IsPinned(ids, "b"))
	require.False(t, IsPinned(ids, "a"))
}
