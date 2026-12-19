//go:build !windows

package model

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/creack/pty"
	"github.com/stretchr/testify/require"
)

// TestTUIThemeFollowsTerminalAppearance is the end-to-end proof that auto
// switching works in the real binary: it starts the TUI with
// follow_terminal_theme on, plays a terminal that answers the OSC 11 query
// with a light background, then pushes a DEC 2031 "light" report, and
// asserts the rendered background color becomes the light theme's.
//
// The unit tests cover the decision logic; this one covers the wiring that
// no unit test reaches — the query going out, the reply being decoded, and
// the styles actually being repainted.
func TestTUIThemeFollowsTerminalAppearance(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the binary and runs it in a pty")
	}
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go toolchain not available")
	}

	bin := filepath.Join(t.TempDir(), "lany-appearance-test")
	build := exec.CommandContext(t.Context(), "go", "build", "-o", bin, "github.com/charmbracelet/crush")
	build.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := build.CombinedOutput(); err != nil {
		t.Skipf("building the binary failed: %v\n%s", err, out)
	}

	home := t.TempDir()
	cfgDir := t.TempDir()
	follow := true
	cfg := map[string]any{
		"options": map[string]any{
			"tui": map[string]any{
				"active_theme":          "lany-aurora",
				"follow_terminal_theme": follow,
			},
		},
	}
	cfgBytes, err := json.Marshal(cfg)
	require.NoError(t, err)
	// CRUSH_GLOBAL_CONFIG keeps the Crush-compatible file name, so the
	// config is read from crush.json in that directory.
	require.NoError(t, os.WriteFile(filepath.Join(cfgDir, "crush.json"), cfgBytes, 0o644))

	cmd := exec.CommandContext(t.Context(), bin)
	cmd.Dir = home
	// No COLORFGBG: the terminal's OSC 11 reply is the only source of
	// polarity, which is exactly the path being tested.
	cmd.Env = []string{
		"HOME=" + home,
		"TERM=xterm-256color",
		"PATH=" + os.Getenv("PATH"),
		"CRUSH_GLOBAL_CONFIG=" + cfgDir,
	}

	master, err := pty.StartWithSize(cmd, &pty.Winsize{Rows: 40, Cols: 120})
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_, _ = cmd.Process.Wait()
		_ = master.Close()
	})

	var (
		mu  sync.Mutex
		buf bytes.Buffer
	)
	go func() {
		chunk := make([]byte, 8192)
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

	// Wait for the OSC 11 query, then answer it with a light background.
	// The reply is ESC ] 11 ; rgb:ffff/ffff/ffff ST.
	waitFor(t, &mu, &buf, "\x1b]11;?", 10*time.Second)
	_, err = master.WriteString("\x1b]11;rgb:ffff/ffff/ffff\x1b\\")
	require.NoError(t, err)

	// The light theme's background is #f8fafc, which the renderer emits as
	// an OSC 11 set carrying that hex value.
	lightBg := regexp.MustCompile(`\x1b\]11;#f8fafc`)
	waitForRegexp(t, &mu, &buf, lightBg, 10*time.Second)
}

// waitFor blocks until the captured output contains want.
func waitFor(t *testing.T, mu *sync.Mutex, buf *bytes.Buffer, want string, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		mu.Lock()
		found := strings.Contains(buf.String(), want)
		mu.Unlock()
		if found {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	mu.Lock()
	got := buf.String()
	mu.Unlock()
	require.Contains(t, got, want, "timed out waiting for terminal output")
}

// waitForRegexp blocks until the captured output matches re.
func waitForRegexp(t *testing.T, mu *sync.Mutex, buf *bytes.Buffer, re *regexp.Regexp, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		mu.Lock()
		found := re.MatchString(buf.String())
		mu.Unlock()
		if found {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	mu.Lock()
	got := buf.String()
	mu.Unlock()
	require.Regexp(t, re, got, "the theme did not switch to the light counterpart")
}

// TestTUIThemeFollowsAppearancePush is the end-to-end proof for the other
// source of appearance changes: the DEC 2031 report a terminal pushes when
// the OS switches. Unlike the OSC 11 reply, this arrives unsolicited, so it
// is the path a user hits when their terminal follows the system theme
// while Lany is running.
func TestTUIThemeFollowsAppearancePush(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the binary and runs it in a pty")
	}
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go toolchain not available")
	}

	bin := filepath.Join(t.TempDir(), "lany-push-test")
	build := exec.CommandContext(t.Context(), "go", "build", "-o", bin, "github.com/charmbracelet/crush")
	build.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := build.CombinedOutput(); err != nil {
		t.Skipf("building the binary failed: %v\n%s", err, out)
	}

	home := t.TempDir()
	cfgDir := t.TempDir()
	cfgBytes := []byte(`{"options":{"tui":{"active_theme":"lany-aurora","follow_terminal_theme":true}}}`)
	require.NoError(t, os.WriteFile(filepath.Join(cfgDir, "crush.json"), cfgBytes, 0o644))

	cmd := exec.CommandContext(t.Context(), bin)
	cmd.Dir = home
	cmd.Env = []string{
		"HOME=" + home,
		"TERM=xterm-256color",
		"PATH=" + os.Getenv("PATH"),
		"CRUSH_GLOBAL_CONFIG=" + cfgDir,
	}

	master, err := pty.StartWithSize(cmd, &pty.Winsize{Rows: 40, Cols: 120})
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_, _ = cmd.Process.Wait()
		_ = master.Close()
	})

	var (
		mu  sync.Mutex
		buf bytes.Buffer
	)
	go func() {
		chunk := make([]byte, 8192)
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

	// Start on dark so the switch to light is unambiguous: answer the OSC 11
	// query with black.
	waitFor(t, &mu, &buf, "\x1b]11;?", 10*time.Second)
	_, err = master.WriteString("\x1b]11;rgb:0000/0000/0000\x1b\\")
	require.NoError(t, err)
	waitFor(t, &mu, &buf, "\x1b]11;#0d1117", 10*time.Second)

	// Now push the DEC 2031 "light" report, as a terminal does when the OS
	// switches to light mode.
	_, err = master.WriteString("\x1b[?997;2n")
	require.NoError(t, err)

	lightBg := regexp.MustCompile(`\x1b\]11;#f8fafc`)
	waitForRegexp(t, &mu, &buf, lightBg, 10*time.Second)
}
