package model

import (
	"cmp"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/crush/internal/history"
	"github.com/charmbracelet/crush/internal/ui/dialog"
	"github.com/charmbracelet/crush/internal/ui/util"
)

// sessionDiffInfoID identifies the /diff summary dialog so reopening it
// replaces its rows in place.
const sessionDiffInfoID = "session-diff-info"

// undoFilesMsg carries the outcome of an /undo run back to the UI
// goroutine so it can refresh the sidebar and report status.
type undoFilesMsg struct {
	sessionID   string
	restored    []string
	failed      []string
	files       []SessionFile
	filesLoaded bool
	err         error
}

// runSlashDiff opens a summary of the files changed in the active session
// with their addition/deletion counts. An optional argument filters the
// list by path substring.
func (m *UI) runSlashDiff(args string) tea.Cmd {
	if !m.hasSession() {
		return util.ReportInfo("当前没有可查看的会话")
	}
	workingDir := ""
	if ws := m.com.Workspace; ws != nil {
		workingDir = ws.WorkingDir()
	}
	files := m.sessionFiles
	if query := strings.TrimSpace(args); query != "" {
		files = filterSessionFiles(files, query, workingDir)
		if len(files) == 0 {
			return util.ReportInfo("当前会话没有匹配「" + query + "」的文件改动")
		}
	}
	if len(files) == 0 {
		return util.ReportInfo("当前会话没有文件改动")
	}
	rows := buildDiffRows(files, workingDir)
	if existing, ok := m.dialog.Dialog(sessionDiffInfoID).(*dialog.Info); ok {
		existing.SetRows(rows)
		m.dialog.BringToFront(sessionDiffInfoID)
	} else {
		m.dialog.OpenDialog(dialog.NewInfoWithID(m.com, sessionDiffInfoID, "会话文件改动", rows))
	}
	return nil
}

// buildDiffRows renders one header row with totals followed by one row per
// changed file.
func buildDiffRows(files []SessionFile, workingDir string) []dialog.InfoRow {
	var totalAdd, totalDel int
	for _, f := range files {
		totalAdd += f.Additions
		totalDel += f.Deletions
	}
	rows := []dialog.InfoRow{{
		Label: "",
		Value: fmt.Sprintf("共 %d 个文件 · +%d −%d · 用 /undo <路径|all> 撤销", len(files), totalAdd, totalDel),
	}}
	for _, f := range files {
		label := displaySessionFilePath(workingDir, f.LatestVersion.Path)
		value := fmt.Sprintf("+%d −%d", f.Additions, f.Deletions)
		if f.Additions == 0 && f.Deletions == 0 {
			value = "无文本差异"
		}
		rows = append(rows, dialog.InfoRow{Label: label, Value: value})
	}
	return rows
}

// filterSessionFiles keeps files whose full or relative path contains query,
// case-insensitively.
func filterSessionFiles(files []SessionFile, query, workingDir string) []SessionFile {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return files
	}
	var matched []SessionFile
	for _, f := range files {
		rel := displaySessionFilePath(workingDir, f.LatestVersion.Path)
		if strings.Contains(strings.ToLower(f.LatestVersion.Path), q) ||
			strings.Contains(strings.ToLower(rel), q) {
			matched = append(matched, f)
		}
	}
	return matched
}

// displaySessionFilePath shortens path relative to workingDir when it sits
// inside it.
func displaySessionFilePath(workingDir, path string) string {
	if workingDir != "" {
		if rel, err := filepath.Rel(workingDir, path); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return rel
		}
	}
	return path
}

// runSlashUndo restores files changed in the active session. With no
// --prev flag it writes back the content recorded before the session first
// touched the file (FirstVersion). With --prev it restores the version just
// before the latest recorded one. The target is a path (relative to the
// workspace or absolute) or "all".
func (m *UI) runSlashUndo(args string) tea.Cmd {
	if !m.hasSession() {
		return util.ReportInfo("当前没有可撤销的会话")
	}
	if m.isAgentBusy() {
		return util.ReportWarn("正在执行当前任务，请稍后再撤销文件改动")
	}
	var rest []string
	prev := false
	for _, field := range strings.Fields(args) {
		switch field {
		case "--prev", "-p":
			prev = true
		default:
			rest = append(rest, field)
		}
	}
	target := strings.TrimSpace(strings.Join(rest, " "))
	if target == "" {
		return util.ReportInfo("用法：/undo <文件路径|all> [--prev]；/diff 查看本会话修改的文件")
	}
	sessionID := m.session.ID
	ws := m.com.Workspace
	if ws == nil {
		return util.ReportError(fmt.Errorf("workspace not initialized"))
	}
	workingDir := ws.WorkingDir()
	files := append([]SessionFile(nil), m.sessionFiles...)
	return func() tea.Msg {
		result := undoFilesMsg{sessionID: sessionID}
		targets := files
		if target != "all" {
			var err error
			targets, err = resolveSessionFiles(files, target, workingDir)
			if err != nil {
				result.err = err
				return result
			}
		}
		var versions []history.File
		if prev {
			var err error
			versions, err = ws.ListSessionHistory(context.Background(), sessionID)
			if err != nil {
				result.err = err
				return result
			}
		}
		for _, f := range targets {
			path := f.LatestVersion.Path
			content := f.FirstVersion.Content
			if prev {
				prevContent, ok := previousVersionContent(versions, path)
				if !ok {
					result.failed = append(result.failed, displaySessionFilePath(workingDir, path)+"（没有更早的历史版本）")
					continue
				}
				content = prevContent
			}
			if err := restoreFileContent(path, content); err != nil {
				result.failed = append(result.failed, displaySessionFilePath(workingDir, path)+": "+err.Error())
				continue
			}
			result.restored = append(result.restored, displaySessionFilePath(workingDir, path))
		}
		if updated, err := m.loadSessionFiles(sessionID); err == nil {
			result.files = updated
			result.filesLoaded = true
		}
		return result
	}
}

// handleUndoFiles applies an undo result on the UI goroutine, refreshing
// the sidebar files and reporting what happened.
func (m *UI) handleUndoFiles(msg undoFilesMsg) tea.Cmd {
	if msg.err != nil {
		return util.ReportError(msg.err)
	}
	if !m.hasSession() || m.session.ID != msg.sessionID {
		return nil
	}
	if msg.filesLoaded {
		m.sessionFiles = msg.files
	}
	switch {
	case len(msg.restored) > 0 && len(msg.failed) == 0:
		return util.ReportInfo("已撤销 " + strings.Join(msg.restored, "、"))
	case len(msg.restored) > 0:
		return util.ReportWarn("已撤销 " + strings.Join(msg.restored, "、") + "；失败：" + strings.Join(msg.failed, "；"))
	case len(msg.failed) > 0:
		return util.ReportError(fmt.Errorf("撤销失败：%s", strings.Join(msg.failed, "；")))
	default:
		return util.ReportInfo("没有需要撤销的文件")
	}
}

// resolveSessionFiles finds the session files identified by target, which
// may be relative to workingDir, absolute, or a unique path suffix.
func resolveSessionFiles(files []SessionFile, target, workingDir string) ([]SessionFile, error) {
	target = strings.TrimSpace(target)
	if target == "" {
		return nil, fmt.Errorf("缺少文件路径")
	}
	cleaned := filepath.Clean(target)
	if !filepath.IsAbs(cleaned) && workingDir != "" {
		cleaned = filepath.Clean(filepath.Join(workingDir, cleaned))
	}
	for _, f := range files {
		if filepath.Clean(f.LatestVersion.Path) == cleaned {
			return []SessionFile{f}, nil
		}
	}
	slashedTarget := filepath.ToSlash(strings.TrimPrefix(target, "./"))
	var suffixMatches []SessionFile
	for _, f := range files {
		p := filepath.ToSlash(f.LatestVersion.Path)
		if p == slashedTarget || strings.HasSuffix(p, "/"+slashedTarget) {
			suffixMatches = append(suffixMatches, f)
		}
	}
	switch len(suffixMatches) {
	case 1:
		return suffixMatches, nil
	case 0:
		return nil, fmt.Errorf("当前会话没有修改过文件 %s；/diff 查看本会话修改的文件", target)
	default:
		names := make([]string, len(suffixMatches))
		for i, f := range suffixMatches {
			names[i] = f.LatestVersion.Path
		}
		return nil, fmt.Errorf("路径 %s 匹配到多个文件，请写完整路径：%s", target, strings.Join(names, "、"))
	}
}

// previousVersionContent returns the content of the second-highest version
// recorded for path, which is the state before the latest change.
func previousVersionContent(versions []history.File, path string) (string, bool) {
	var matching []history.File
	for _, v := range versions {
		if v.Path == path {
			matching = append(matching, v)
		}
	}
	if len(matching) < 2 {
		return "", false
	}
	slices.SortFunc(matching, func(a, b history.File) int {
		return cmp.Compare(a.Version, b.Version)
	})
	return matching[len(matching)-2].Content, true
}

// restoreFileContent writes content to path, preserving the file's existing
// permissions (0o644 for a new file) and creating parent directories.
func restoreFileContent(path, content string) error {
	perm := os.FileMode(0o644)
	if info, err := os.Stat(path); err == nil {
		perm = info.Mode().Perm()
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(path, []byte(content), perm); err != nil {
		return err
	}
	return os.Chmod(path, perm)
}
