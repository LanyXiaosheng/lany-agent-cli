package tools

import (
	"bufio"
	"cmp"
	"context"
	_ "embed"
	"fmt"
	"html/template"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"charm.land/fantasy"
	"github.com/charmbracelet/crush/internal/config"
	"github.com/charmbracelet/crush/internal/csync"
	"github.com/charmbracelet/crush/internal/filepathext"
	"github.com/charmbracelet/crush/internal/fsext"
	"github.com/charmbracelet/crush/internal/permission"
)

// regexCache provides thread-safe caching of compiled regex patterns
type regexCache struct {
	*csync.Map[string, *regexp.Regexp]
}

// newRegexCache creates a new regex cache
func newRegexCache() *regexCache {
	return &regexCache{
		Map: csync.NewMap[string, *regexp.Regexp](),
	}
}

// get retrieves a compiled regex from cache or compiles and caches it
func (rc *regexCache) get(pattern string) (*regexp.Regexp, error) {
	re, ok := rc.Get(pattern)
	if ok && re != nil {
		return re, nil
	}
	re, err := regexp.Compile(pattern)
	if err != nil {
		return nil, err
	}
	rc.Set(pattern, re)
	return re, nil
}

// ResetCache clears compiled regex caches to prevent unbounded growth across sessions.
func ResetCache() {
	searchRegexCache.Reset(map[string]*regexp.Regexp{})
	globRegexCache.Reset(map[string]*regexp.Regexp{})
}

// Global regex cache instances
var (
	searchRegexCache = newRegexCache()
	globRegexCache   = newRegexCache()
	// Pre-compiled regex for glob conversion (used frequently)
	globBraceRegex = regexp.MustCompile(`\{([^}]+)\}`)
)

type GrepParams struct {
	Pattern         string `json:"pattern" description:"The regex pattern to search for in file contents"`
	Path            string `json:"path,omitempty" description:"The directory to search in. Defaults to the current working directory."`
	Include         string `json:"include,omitempty" description:"File pattern to include in the search (e.g. \"*.js\", \"*.{ts,tsx}\")"`
	LiteralText     bool   `json:"literal_text,omitempty" description:"If true, the pattern will be treated as literal text with special regex characters escaped. Default is false."`
	Context         int    `json:"context,omitempty" description:"Number of lines of context to show before and after each match (like grep -C). Default is 0, except that a few matches automatically get context."`
	Before          int    `json:"before,omitempty" description:"Number of lines of context to show before each match (like grep -B)."`
	After           int    `json:"after,omitempty" description:"Number of lines of context to show after each match (like grep -A)."`
	NamesOnly       bool   `json:"names_only,omitempty" description:"If true, only return the paths of files with matches, without line content or line numbers."`
	TotalMaxMatches int    `json:"total_max_matches,omitempty" description:"Maximum number of matches to return in total. Defaults to 100; larger values return more matches."`
}

type grepMatch struct {
	path     string
	readPath string
	modTime  time.Time
	lineNum  int
	charNum  int
	lineText string
}

type GrepResponseMetadata struct {
	NumberOfMatches int  `json:"number_of_matches"`
	Truncated       bool `json:"truncated"`
}

const (
	GrepToolName        = "grep"
	maxGrepContentWidth = 500
	// defaultGrepLimit is the number of matches returned when the caller
	// does not pass total_max_matches.
	defaultGrepLimit = 100
	// maxGrepTotalMatches caps total_max_matches so one call cannot return
	// an unbounded response.
	maxGrepTotalMatches = 1000
	// maxGrepContextLines caps explicit context requests.
	maxGrepContextLines = 500
	// Auto-context sizes, mirroring gemini-cli: a single match gets a wide
	// window so the caller rarely needs a follow-up read, while a handful of
	// matches get a narrower one.
	autoContextSingleMatch = 50
	autoContextMultiMatch  = 15
)

//go:embed grep.md.tpl
var grepDescriptionTmpl []byte

var grepDescriptionTpl = template.Must(
	template.New("grepDescription").
		Parse(string(grepDescriptionTmpl)),
)

type grepDescriptionData struct {
	MaxResults int
}

func grepDescription() string {
	return renderTemplate(grepDescriptionTpl, grepDescriptionData{
		MaxResults: defaultGrepLimit,
	})
}

// escapeRegexPattern escapes special regex characters so they're treated as literal characters
func escapeRegexPattern(pattern string) string {
	specialChars := []string{"\\", ".", "+", "*", "?", "(", ")", "[", "]", "{", "}", "^", "$", "|"}
	escaped := pattern

	for _, char := range specialChars {
		escaped = strings.ReplaceAll(escaped, char, "\\"+char)
	}

	return escaped
}

func NewGrepTool(permissions permission.Service, workingDir string, config config.ToolGrep) fantasy.AgentTool {
	root := fsext.NewRoot(workingDir)
	return fantasy.NewParallelAgentTool(
		GrepToolName,
		grepDescription(),
		func(ctx context.Context, params GrepParams, call fantasy.ToolCall) (fantasy.ToolResponse, error) {
			if params.Pattern == "" {
				return fantasy.NewTextErrorResponse("pattern is required"), nil
			}

			searchPattern := params.Pattern
			if params.LiteralText {
				searchPattern = escapeRegexPattern(params.Pattern)
			}

			searchPath := filepathext.SmartJoin(workingDir, cmp.Or(params.Path, workingDir))

			// Symlinks are resolved, so a link inside the working directory that points outside still asks.
			realPath, inside := root.Resolve(searchPath)
			if !inside {
				granted, err := askOutside(ctx, permissions, permission.CreatePermissionRequest{
					Path:        realPath,
					ToolCallID:  call.ID,
					ToolName:    GrepToolName,
					Action:      "read",
					Description: "Search directory outside working directory: " + realPath,
					Params:      params,
				})
				if err != nil {
					return fantasy.ToolResponse{}, err
				}
				if !granted {
					return NewPermissionDeniedResponse(), nil
				}
			}

			limit := params.TotalMaxMatches
			if limit <= 0 {
				limit = defaultGrepLimit
			}
			if limit > maxGrepTotalMatches {
				limit = maxGrepTotalMatches
			}

			searchCtx, cancel := context.WithTimeout(ctx, config.GetTimeout())
			defer cancel()

			matches, truncated, err := searchFiles(searchCtx, searchPattern, realPath, params.Include, limit)
			if err != nil {
				return fantasy.NewTextErrorResponse(fmt.Sprintf("error searching files: %v", err)), nil
			}
			searched := fsext.Root{Lexical: searchPath, Physical: realPath}
			for i := range matches {
				// Keep the physical path for reading context lines; the
				// displayed path is rebased back onto the lexical root.
				matches[i].readPath = matches[i].path
				matches[i].path = searched.Rebase(matches[i].path)
			}

			groups := groupGrepMatches(matches)
			before, after := grepContextLines(params, len(matches))

			var output strings.Builder
			switch {
			case len(matches) == 0:
				output.WriteString("No files found")
			case params.NamesOnly:
				fmt.Fprintf(&output, "Found %d files\n", len(groups))
				for _, group := range groups {
					fmt.Fprintf(&output, "%s\n", filepath.ToSlash(group.path))
				}
				if truncated {
					output.WriteString("\n(Results are truncated. Consider using a more specific path or pattern.)")
				}
			default:
				fmt.Fprintf(&output, "Found %d matches\n", len(matches))
				for i, group := range groups {
					if i > 0 {
						output.WriteString("\n")
					}
					fmt.Fprintf(&output, "%s:\n", filepath.ToSlash(group.path))
					for _, line := range grepDisplayLines(group, before, after) {
						if line.lineNum <= 0 {
							fmt.Fprintf(&output, "  %s\n", group.path)
							continue
						}
						lineText := truncateGrepLine(line.text)
						if !line.isMatch {
							fmt.Fprintf(&output, "  Line %d- %s\n", line.lineNum, lineText)
							continue
						}
						if line.charNum > 0 {
							fmt.Fprintf(&output, "  Line %d, Char %d: %s\n", line.lineNum, line.charNum, lineText)
						} else {
							fmt.Fprintf(&output, "  Line %d: %s\n", line.lineNum, lineText)
						}
					}
				}

				if truncated {
					output.WriteString("\n(Results are truncated. Consider using a more specific path or pattern.)")
				}
			}

			return fantasy.WithResponseMetadata(
				fantasy.NewTextResponse(output.String()),
				GrepResponseMetadata{
					NumberOfMatches: len(matches),
					Truncated:       truncated,
				},
			), nil
		},
	)
}

// grepContextLines resolves the context window for a result set. Explicit
// before/after/context values always win. With no explicit request, one to
// three matches get automatic context so the caller can often skip a
// follow-up read.
func grepContextLines(params GrepParams, matchCount int) (before, after int) {
	clamp := func(n int) int {
		if n < 0 {
			return 0
		}
		return min(n, maxGrepContextLines)
	}
	before = clamp(params.Before)
	after = clamp(params.After)
	if c := clamp(params.Context); c > 0 {
		if before == 0 {
			before = c
		}
		if after == 0 {
			after = c
		}
	}
	if before > 0 || after > 0 || params.NamesOnly {
		return before, after
	}
	if matchCount >= 1 && matchCount <= 3 {
		c := autoContextMultiMatch
		if matchCount == 1 {
			c = autoContextSingleMatch
		}
		return c, c
	}
	return 0, 0
}

// grepFileGroup collects the matches of one file in result order.
type grepFileGroup struct {
	path    string
	matches []grepMatch
}

func groupGrepMatches(matches []grepMatch) []grepFileGroup {
	groups := make([]grepFileGroup, 0)
	index := make(map[string]int)
	for _, match := range matches {
		i, ok := index[match.path]
		if !ok {
			i = len(groups)
			index[match.path] = i
			groups = append(groups, grepFileGroup{path: match.path})
		}
		groups[i].matches = append(groups[i].matches, match)
	}
	return groups
}

// grepDisplayLine is one rendered line: either a match or a context line.
type grepDisplayLine struct {
	lineNum int
	charNum int
	text    string
	isMatch bool
}

// grepDisplayLines expands a file group's matches into ordered display lines,
// merging overlapping context windows and deduplicating shared lines. If the
// file cannot be read, it falls back to the match lines alone.
func grepDisplayLines(group grepFileGroup, before, after int) []grepDisplayLine {
	matchOnly := func() []grepDisplayLine {
		lines := make([]grepDisplayLine, 0, len(group.matches))
		for _, m := range group.matches {
			lines = append(lines, grepDisplayLine{
				lineNum: m.lineNum,
				charNum: m.charNum,
				text:    m.lineText,
				isMatch: true,
			})
		}
		return lines
	}
	if before <= 0 && after <= 0 {
		return matchOnly()
	}

	matches := slices.Clone(group.matches)
	slices.SortFunc(matches, func(a, b grepMatch) int {
		return cmp.Compare(a.lineNum, b.lineNum)
	})

	maxLine := 0
	for _, m := range matches {
		if m.lineNum > 0 {
			maxLine = max(maxLine, m.lineNum+after)
		}
	}
	readPath := matches[0].readPath
	if readPath == "" {
		readPath = group.path
	}
	fileLines, err := readGrepFileLines(readPath, maxLine)
	if err != nil {
		return matchOnly()
	}

	matchByLine := make(map[int]grepMatch, len(matches))
	for _, m := range matches {
		if m.lineNum > 0 {
			matchByLine[m.lineNum] = m
		}
	}

	type lineRange struct{ start, end int }
	var ranges []lineRange
	for _, m := range matches {
		if m.lineNum <= 0 || len(fileLines) == 0 {
			continue
		}
		start := max(1, m.lineNum-before)
		end := min(len(fileLines), m.lineNum+after)
		if end < start {
			continue
		}
		if n := len(ranges); n > 0 && start <= ranges[n-1].end+1 {
			if end > ranges[n-1].end {
				ranges[n-1].end = end
			}
			continue
		}
		ranges = append(ranges, lineRange{start: start, end: end})
	}

	lines := make([]grepDisplayLine, 0, len(ranges)*2)
	for _, r := range ranges {
		for ln := r.start; ln <= r.end; ln++ {
			if m, ok := matchByLine[ln]; ok {
				lines = append(lines, grepDisplayLine{
					lineNum: ln,
					charNum: m.charNum,
					text:    strings.TrimRight(fileLines[ln-1], " \t"),
					isMatch: true,
				})
				continue
			}
			lines = append(lines, grepDisplayLine{
				lineNum: ln,
				text:    strings.TrimRight(fileLines[ln-1], " \t"),
				isMatch: false,
			})
		}
	}
	if len(lines) == 0 {
		return matchOnly()
	}
	return lines
}

// readGrepFileLines reads at most maxLine lines from path. Only the window
// around matches is needed, so large files are not loaded whole.
func readGrepFileLines(path string, maxLine int) ([]string, error) {
	if maxLine <= 0 {
		return nil, nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	lines := make([]string, 0, min(maxLine, 256))
	reader := bufio.NewReader(f)
	for len(lines) < maxLine {
		line, readErr := reader.ReadString('\n')
		if len(line) > 0 {
			line = strings.TrimSuffix(line, "\n")
			line = strings.TrimSuffix(line, "\r")
			lines = append(lines, line)
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return nil, readErr
		}
	}
	return lines, nil
}

func searchFiles(ctx context.Context, pattern, rootPath, include string, limit int) ([]grepMatch, bool, error) {
	matches, truncated, err := searchWithRipgrep(ctx, pattern, rootPath, include, limit)
	if err == nil {
		return matches, truncated, nil
	}

	matches, err = searchFilesWithRegexLimit(pattern, rootPath, include, limit+1)
	if err != nil {
		return nil, false, err
	}

	// Use a stable sort so that the multiple matches a single file can
	// contribute (all sharing the same modTime) keep their original
	// line order and stay grouped together in the rendered output.
	sort.SliceStable(matches, func(i, j int) bool {
		return matches[i].modTime.After(matches[j].modTime)
	})

	truncated = len(matches) > limit
	if truncated {
		matches = matches[:limit]
	}

	return matches, truncated, nil
}

// searchWithRipgrep runs ripgrep and returns the newest limit matches,
// ordered by file modification time (newest first), and whether more
// matches were found than were returned.
func searchWithRipgrep(ctx context.Context, pattern, path, include string, limit int) ([]grepMatch, bool, error) {
	return searchWithRipgrepBinary(ctx, getRg(), pattern, path, include, limit)
}

// searchWithRipgrepBinary is searchWithRipgrep with the rg binary given
// explicitly, so tests can run a real ripgrep.
func searchWithRipgrepBinary(ctx context.Context, rg, pattern, path, include string, limit int) ([]grepMatch, bool, error) {
	if rg == "" {
		return nil, false, fmt.Errorf("ripgrep not found in $PATH")
	}
	cmd := rgSearchCmd(ctx, rg, pattern, path, include, limit, rgIgnoreFiles(path))

	// Stream ripgrep's output instead of buffering it: a broad pattern
	// over a large tree can produce hundreds of MB of JSON, of which we
	// only keep limit matches.
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, false, err
	}
	if err := cmd.Start(); err != nil {
		return nil, false, err
	}

	collector := newRipgrepCollector(limit, os.Stat)
	readErr := collector.readFrom(stdout)

	// Close our end so ripgrep cannot block on a full pipe if reading
	// stopped early, then reap it.
	_ = stdout.Close()
	if err := cmd.Wait(); err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok && exitErr.ExitCode() == 1 {
			return []grepMatch{}, false, nil
		}
		return nil, false, err
	}
	if readErr != nil {
		return nil, false, readErr
	}

	matches, truncated := collector.results()
	return matches, truncated, nil
}

type ripgrepMatch struct {
	Type string `json:"type"`
	Data struct {
		Path struct {
			Text string `json:"text"`
		} `json:"path"`
		Lines struct {
			Text string `json:"text"`
		} `json:"lines"`
		LineNumber int `json:"line_number"`
		Submatches []struct {
			Start int `json:"start"`
		} `json:"submatches"`
	} `json:"data"`
}

func searchFilesWithRegex(pattern, rootPath, include string) ([]grepMatch, error) {
	return searchFilesWithRegexLimit(pattern, rootPath, include, 200)
}

// searchFilesWithRegexLimit is searchFilesWithRegex with an explicit match cap.
func searchFilesWithRegexLimit(pattern, rootPath, include string, maxMatches int) ([]grepMatch, error) {
	if maxMatches <= 0 {
		maxMatches = 200
	}
	matches := []grepMatch{}

	// Use cached regex compilation
	regex, err := searchRegexCache.get(pattern)
	if err != nil {
		return nil, fmt.Errorf("invalid regex pattern: %w", err)
	}

	var includePattern *regexp.Regexp
	if include != "" {
		regexPattern := globToRegex(include)
		includePattern, err = globRegexCache.get(regexPattern)
		if err != nil {
			return nil, fmt.Errorf("invalid include pattern: %w", err)
		}
	}

	// Create walker with gitignore and crushignore support
	walker := fsext.NewFastGlobWalker(rootPath)

	err = filepath.Walk(rootPath, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil // Skip errors
		}

		// Like ripgrep, do not follow symlinks out of the tree; the caller
		// passes a physical root, so the root itself is never a link.
		if info.Mode()&os.ModeSymlink != 0 {
			return nil
		}

		if info.IsDir() {
			// Check if directory should be skipped
			if walker.ShouldSkip(path) {
				return filepath.SkipDir
			}
			return nil // Continue into directory
		}

		// Use walker's shouldSkip method for files
		if walker.ShouldSkip(path) {
			return nil
		}

		// Skip hidden files (starting with a dot) to match ripgrep's default behavior
		base := filepath.Base(path)
		if base != "." && strings.HasPrefix(base, ".") {
			return nil
		}

		if includePattern != nil && !includePattern.MatchString(path) {
			return nil
		}

		lineMatches, err := fileMatches(path, regex)
		if err != nil {
			return nil // Skip files we can't read
		}

		for _, lm := range lineMatches {
			matches = append(matches, grepMatch{
				path:     path,
				modTime:  info.ModTime(),
				lineNum:  lm.lineNum,
				charNum:  lm.charNum,
				lineText: lm.lineText,
			})
			if len(matches) >= maxMatches {
				return filepath.SkipAll
			}
		}

		return nil
	})
	if err != nil {
		return nil, err
	}

	return matches, nil
}

// lineMatch is a single matching line within a file: its 1-based line
// number, the 1-based column of the first match on that line, and the
// line text (with the trailing newline stripped).
type lineMatch struct {
	lineNum  int
	charNum  int
	lineText string
}

// fileMatches returns every line in filePath that matches pattern. Like
// ripgrep, it reports one entry per matching line (using the first match
// on the line for the column) instead of stopping at the first match in
// the file.
func fileMatches(filePath string, pattern *regexp.Regexp) ([]lineMatch, error) {
	if pattern == nil {
		return nil, nil
	}
	// Only search text files.
	if !isTextFile(filePath) {
		return nil, nil
	}

	file, err := os.Open(filePath)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	var matches []lineMatch
	reader := bufio.NewReader(file)
	lineNum := 0
	for {
		line, err := reader.ReadString('\n')
		lineNum++
		line = strings.TrimSuffix(line, "\n")
		line = strings.TrimSuffix(line, "\r")
		if loc := pattern.FindStringIndex(line); loc != nil {
			matches = append(matches, lineMatch{
				lineNum:  lineNum,
				charNum:  loc[0] + 1,
				lineText: line,
			})
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
	}

	return matches, nil
}

// isTextFile checks if a file is a text file by examining its MIME type.
func isTextFile(filePath string) bool {
	file, err := os.Open(filePath)
	if err != nil {
		return false
	}
	defer file.Close()

	// Read first 512 bytes for MIME type detection.
	buffer := make([]byte, 512)
	n, err := file.Read(buffer)
	if err != nil && err != io.EOF {
		return false
	}

	// Detect content type.
	contentType := http.DetectContentType(buffer[:n])

	// Check if it's a text MIME type.
	return strings.HasPrefix(contentType, "text/") ||
		contentType == "application/json" ||
		contentType == "application/xml" ||
		contentType == "application/javascript" ||
		contentType == "application/x-sh"
}

func globToRegex(glob string) string {
	regexPattern := strings.ReplaceAll(glob, ".", "\\.")
	regexPattern = strings.ReplaceAll(regexPattern, "*", ".*")
	regexPattern = strings.ReplaceAll(regexPattern, "?", ".")

	// Use pre-compiled regex instead of compiling each time
	regexPattern = globBraceRegex.ReplaceAllStringFunc(regexPattern, func(match string) string {
		inner := match[1 : len(match)-1]
		return "(" + strings.ReplaceAll(inner, ",", "|") + ")"
	})

	return regexPattern
}
