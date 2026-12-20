package lsp

import (
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestEnsureFileOpenConcurrent(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "main.go")
	require.NoError(t, os.WriteFile(path, []byte("package main\n"), 0o644))
	c := newFakeServerClient(t, dir)

	const callers = 8
	var (
		wg     sync.WaitGroup
		opened atomic.Int32
		errs   = make(chan error, callers)
		start  = make(chan struct{})
	)
	for range callers {
		wg.Go(func() {
			<-start
			didOpen, err := c.EnsureFileOpen(t.Context(), path)
			if err != nil {
				errs <- err
				return
			}
			if didOpen {
				opened.Add(1)
			}
		})
	}
	close(start)
	wg.Wait()
	close(errs)

	for err := range errs {
		require.NoError(t, err)
	}
	require.Equal(t, int32(1), opened.Load(), "only one concurrent caller opens the file")
	require.True(t, c.IsFileOpen(path))
}
