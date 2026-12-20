package tools

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/charmbracelet/crush/internal/config"
	"github.com/charmbracelet/crush/internal/permission/testutil"
	"github.com/stretchr/testify/require"
)

// grepTestFile builds a file of n numbered lines, appending needle to the
// given 1-based line numbers.
func grepTestFile(t *testing.T, lines int, needleLines ...int) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "sample.txt")
	var b strings.Builder
	want := map[int]bool{}
	for _, ln := range needleLines {
		want[ln] = true
	}
	for i := 1; i <= lines; i++ {
		if want[i] {
			fmt.Fprintf(&b, "line %d needle\n", i)
		} else {
			fmt.Fprintf(&b, "line %d\n", i)
		}
	}
	require.NoError(t, os.WriteFile(path, []byte(b.String()), 0o644))
	return dir
}

func runGrep(t *testing.T, dir string, params GrepParams) (string, GrepResponseMetadata) {
	t.Helper()
	tool := NewGrepTool(testutil.NewRecordingPermissionService(true), dir, config.ToolGrep{})
	resp := runToolForTest(t, tool, GrepToolName, params)
	var meta GrepResponseMetadata
	require.NoError(t, json.Unmarshal([]byte(resp.Metadata), &meta))
	return resp.Content, meta
}

func TestGrepAutoContextSingleMatch(t *testing.T) {
	t.Parallel()

	dir := grepTestFile(t, 100, 50)
	out, meta := runGrep(t, dir, GrepParams{Pattern: "needle"})

	require.Contains(t, out, "Line 50, Char 9: line 50 needle")
	require.Contains(t, out, "Line 1- line 1")
	require.Contains(t, out, "Line 100- line 100")
	require.NotContains(t, out, "Line 101")
	require.Equal(t, 1, meta.NumberOfMatches)
	require.False(t, meta.Truncated)
}

func TestGrepAutoContextFewMatches(t *testing.T) {
	t.Parallel()

	dir := grepTestFile(t, 100, 20, 60)
	out, meta := runGrep(t, dir, GrepParams{Pattern: "needle"})

	// 15 lines around each match: 5..35 and 45..75.
	require.Contains(t, out, "Line 5- line 5")
	require.Contains(t, out, "Line 35- line 35")
	require.Contains(t, out, "Line 45- line 45")
	require.Contains(t, out, "Line 75- line 75")
	require.NotContains(t, out, "Line 4- ")
	require.NotContains(t, out, "Line 36- ")
	require.NotContains(t, out, "Line 44- ")
	require.NotContains(t, out, "Line 76- ")
	require.Contains(t, out, "Line 20, Char 9: line 20 needle")
	require.Contains(t, out, "Line 60, Char 9: line 60 needle")
	require.Equal(t, 2, meta.NumberOfMatches)
}

func TestGrepNoAutoContextForManyMatches(t *testing.T) {
	t.Parallel()

	dir := grepTestFile(t, 100, 10, 20, 30, 40)
	out, _ := runGrep(t, dir, GrepParams{Pattern: "needle"})

	require.Contains(t, out, "Line 10, Char 9: line 10 needle")
	require.NotContains(t, out, "- line 11")
	require.NotContains(t, out, "Line 9- ")
}

func TestGrepExplicitContextSkipsAutoContext(t *testing.T) {
	t.Parallel()

	dir := grepTestFile(t, 100, 20, 60)
	out, _ := runGrep(t, dir, GrepParams{Pattern: "needle", Context: 2})

	require.Contains(t, out, "Line 18- line 18")
	require.Contains(t, out, "Line 22- line 22")
	require.Contains(t, out, "Line 58- line 58")
	require.Contains(t, out, "Line 62- line 62")
	require.NotContains(t, out, "Line 17- ")
	require.NotContains(t, out, "Line 5- ")
}

func TestGrepBeforeAfterContext(t *testing.T) {
	t.Parallel()

	dir := grepTestFile(t, 100, 50)
	out, _ := runGrep(t, dir, GrepParams{Pattern: "needle", Before: 1, After: 2})

	require.Contains(t, out, "Line 49- line 49")
	require.Contains(t, out, "Line 50, Char 9: line 50 needle")
	require.Contains(t, out, "Line 51- line 51")
	require.Contains(t, out, "Line 52- line 52")
	require.NotContains(t, out, "Line 48- ")
	require.NotContains(t, out, "Line 53- ")
}

func TestGrepContextMergesOverlappingWindows(t *testing.T) {
	t.Parallel()

	dir := grepTestFile(t, 100, 10, 12)
	out, _ := runGrep(t, dir, GrepParams{Pattern: "needle", Context: 3})

	require.Contains(t, out, "Line 7- line 7")
	require.Contains(t, out, "Line 15- line 15")
	require.NotContains(t, out, "Line 6- ")
	require.NotContains(t, out, "Line 16- ")
	require.Equal(t, 1, strings.Count(out, "Line 11- line 11"))
}

func TestGrepNamesOnly(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "a.txt"), []byte("needle\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "b.txt"), []byte("needle\n"), 0o644))
	out, meta := runGrep(t, dir, GrepParams{Pattern: "needle", NamesOnly: true})

	require.Contains(t, out, "a.txt")
	require.Contains(t, out, "b.txt")
	require.NotContains(t, out, "Line ")
	require.Equal(t, 2, meta.NumberOfMatches)
}

func TestGrepTotalMaxMatches(t *testing.T) {
	t.Parallel()

	dir := grepTestFile(t, 5, 1, 2, 3, 4, 5)
	out, meta := runGrep(t, dir, GrepParams{Pattern: "needle", TotalMaxMatches: 2})

	require.Equal(t, 2, meta.NumberOfMatches)
	require.True(t, meta.Truncated)
	require.Contains(t, out, "Results are truncated")
}

func TestGrepRegexFallbackHonorsRaisedLimit(t *testing.T) {
	t.Parallel()

	// getRg returns "" under `go test`, so searchFiles uses the regex
	// fallback. It must still honor a total_max_matches above 200.
	needles := make([]int, 300)
	for i := range needles {
		needles[i] = i + 1
	}
	dir := grepTestFile(t, 300, needles...)

	matches, truncated, err := searchFiles(t.Context(), "needle", dir, "", 500)
	require.NoError(t, err)
	require.Len(t, matches, 300)
	require.False(t, truncated)

	matches, truncated, err = searchFiles(t.Context(), "needle", dir, "", 250)
	require.NoError(t, err)
	require.Len(t, matches, 250)
	require.True(t, truncated)
}
