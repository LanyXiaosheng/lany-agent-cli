//go:build !windows

package model

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/creack/pty"
	"github.com/stretchr/testify/require"
)

// TestTUIQueriesTerminalBackground runs the real binary in a pty and
// asserts it asks the terminal for its appearance on startup: the OSC 11
// background-color query, the DEC 2031 mode that makes the terminal push
// appearance changes, and the 996 request for the current scheme. Any of
// these going missing would silently disable auto switching in a way no
// unit test would catch.
//
// The binary is built once per run; the test is skipped when the build
// fails so it never blocks the suite on a broken toolchain.
func TestTUIQueriesTerminalBackground(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the binary and runs it in a pty")
	}
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go toolchain not available")
	}

	bin := filepath.Join(t.TempDir(), "lany-bg-test")
	build := exec.CommandContext(t.Context(), "go", "build", "-o", bin, "github.com/charmbracelet/crush")
	build.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := build.CombinedOutput(); err != nil {
		t.Skipf("building the binary failed: %v\n%s", err, out)
	}

	home := t.TempDir()
	cmd := exec.CommandContext(t.Context(), bin)
	cmd.Dir = home
	// A clean environment: no COLORFGBG, so only the OSC 11 query can tell
	// the program the terminal's polarity.
	cmd.Env = []string{
		"HOME=" + home,
		"TERM=xterm-256color",
		"PATH=" + os.Getenv("PATH"),
	}

	master, err := pty.StartWithSize(cmd, &pty.Winsize{Rows: 40, Cols: 120})
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_, _ = cmd.Process.Wait()
		_ = master.Close()
	})

	// Every sequence the startup query must carry.
	queries := map[string]string{
		"osc11 background query": "\x1b]11;?",
		"dec2031 enable":         "\x1b[?2031h",
		"dec2031 request":        "\x1b[?2031$p",
		"light/dark report ask":  "\x1b[?996n",
	}
	var (
		mu  sync.Mutex
		buf bytes.Buffer
	)
	done := make(chan struct{})
	go func() {
		defer close(done)
		chunk := make([]byte, 4096)
		for {
			n, err := master.Read(chunk)
			if n > 0 {
				mu.Lock()
				buf.Write(chunk[:n])
				mu.Unlock()
			}
			if err != nil {
				return
			}
		}
	}()

	missing := func(got string) []string {
		var out []string
		for name, seq := range queries {
			if !strings.Contains(got, seq) {
				out = append(out, name)
			}
		}
		return out
	}

	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		got := buf.String()
		mu.Unlock()
		if len(missing(got)) == 0 {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}

	mu.Lock()
	got := buf.String()
	mu.Unlock()
	require.Empty(t, missing(got), "the TUI must ask the terminal for its appearance")
}
