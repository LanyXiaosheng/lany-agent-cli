package model

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/crush/internal/message"
	"github.com/charmbracelet/crush/internal/session"
	"github.com/charmbracelet/crush/internal/ui/util"
)

// runSlashExport writes the active session transcript to a Markdown or JSON
// file. Usage: /export [md|json] [path]. A relative path resolves against the
// workspace working directory; with no path a timestamped file is created
// there.
func (m *UI) runSlashExport(args string) tea.Cmd {
	if !m.hasSession() {
		return util.ReportInfo("当前没有可导出的会话")
	}
	format, pathArg := parseExportArgs(args)
	sessionID := m.session.ID
	ws := m.com.Workspace
	if ws == nil {
		return util.ReportError(fmt.Errorf("workspace not initialized"))
	}
	return func() tea.Msg {
		ctx := context.Background()
		sess, err := ws.GetSession(ctx, sessionID)
		if err != nil {
			return util.ReportError(err)()
		}
		msgs, err := ws.ListMessages(ctx, sessionID)
		if err != nil {
			return util.ReportError(err)()
		}
		now := time.Now()
		var (
			data []byte
			ext  = ".md"
		)
		if format == "json" {
			ext = ".json"
			payload := buildSessionExportJSON(sess, msgs, now)
			data, err = json.MarshalIndent(payload, "", "  ")
			if err != nil {
				return util.ReportError(err)()
			}
			data = append(data, '\n')
		} else {
			data = []byte(formatSessionExportMarkdown(sess, msgs, now))
		}
		path := resolveExportPath(ws.WorkingDir(), pathArg, sessionID, ext, now)
		if err := os.WriteFile(path, data, 0o644); err != nil {
			return util.ReportError(err)()
		}
		return util.NewInfoMsg("已导出会话到 " + path)
	}
}

// parseExportArgs splits optional format and path arguments.
func parseExportArgs(args string) (format, path string) {
	format = "md"
	trimmed := strings.TrimSpace(args)
	if trimmed == "" {
		return format, ""
	}
	fields := strings.Fields(trimmed)
	if len(fields) == 0 {
		return format, ""
	}
	switch strings.ToLower(fields[0]) {
	case "md", "markdown":
		format = "md"
		path = strings.TrimSpace(strings.TrimPrefix(trimmed, fields[0]))
	case "json":
		format = "json"
		path = strings.TrimSpace(strings.TrimPrefix(trimmed, fields[0]))
	default:
		path = trimmed
	}
	return format, path
}

// resolveExportPath returns the destination path, filling in a default
// timestamped filename when requested or when the target is a directory.
func resolveExportPath(workingDir, pathArg, sessionID, ext string, now time.Time) string {
	defaultName := fmt.Sprintf("lany-export-%s-%s%s", shortSessionID(sessionID), now.Format("20060102-150405"), ext)
	if pathArg == "" {
		pathArg = defaultName
	}
	if !filepath.IsAbs(pathArg) {
		base := workingDir
		if base == "" {
			base = "."
		}
		pathArg = filepath.Join(base, pathArg)
	}
	if info, err := os.Stat(pathArg); err == nil && info.IsDir() {
		pathArg = filepath.Join(pathArg, defaultName)
	}
	return pathArg
}

func shortSessionID(sessionID string) string {
	cleaned := strings.TrimSpace(sessionID)
	if len(cleaned) > 8 {
		return cleaned[:8]
	}
	if cleaned == "" {
		return "session"
	}
	return cleaned
}

type exportToolCall struct {
	Name  string `json:"name"`
	Input string `json:"input,omitempty"`
}

type exportToolResult struct {
	Name    string `json:"name"`
	Content string `json:"content,omitempty"`
	IsError bool   `json:"is_error,omitempty"`
}

type exportMessage struct {
	ID          string             `json:"id"`
	Role        string             `json:"role"`
	CreatedAt   int64              `json:"created_at"`
	Model       string             `json:"model,omitempty"`
	Text        string             `json:"text,omitempty"`
	Reasoning   string             `json:"reasoning,omitempty"`
	IsSummary   bool               `json:"is_summary,omitempty"`
	ToolCalls   []exportToolCall   `json:"tool_calls,omitempty"`
	ToolResults []exportToolResult `json:"tool_results,omitempty"`
	Attachments int                `json:"attachments,omitempty"`
}

type sessionExport struct {
	SessionID  string          `json:"session_id"`
	Title      string          `json:"title"`
	ExportedAt string          `json:"exported_at"`
	Messages   []exportMessage `json:"messages"`
}

func buildSessionExportJSON(sess session.Session, msgs []message.Message, now time.Time) sessionExport {
	out := sessionExport{
		SessionID:  sess.ID,
		Title:      sess.Title,
		ExportedAt: now.Format(time.RFC3339),
		Messages:   make([]exportMessage, 0, len(msgs)),
	}
	for i := range msgs {
		msg := &msgs[i]
		item := exportMessage{
			ID:          msg.ID,
			Role:        string(msg.Role),
			CreatedAt:   msg.CreatedAt,
			Model:       cmpOrString(msg.ModelName, msg.Model),
			IsSummary:   msg.IsSummaryMessage,
			Attachments: len(msg.BinaryContent()) + len(msg.ImageURLContent()),
		}
		if content := msg.Content(); !content.Hidden {
			item.Text = content.Text
		}
		item.Reasoning = msg.ReasoningContent().Thinking
		for _, tc := range msg.ToolCalls() {
			item.ToolCalls = append(item.ToolCalls, exportToolCall{Name: tc.Name, Input: tc.Input})
		}
		for _, tr := range msg.ToolResults() {
			item.ToolResults = append(item.ToolResults, exportToolResult{
				Name:    tr.Name,
				Content: tr.Content,
				IsError: tr.IsError,
			})
		}
		out.Messages = append(out.Messages, item)
	}
	return out
}

func formatSessionExportMarkdown(sess session.Session, msgs []message.Message, now time.Time) string {
	var b strings.Builder
	title := strings.TrimSpace(sess.Title)
	if title == "" {
		title = "未命名会话"
	}
	fmt.Fprintf(&b, "# %s\n\n", title)
	fmt.Fprintf(&b, "- 会话 ID：`%s`\n", sess.ID)
	fmt.Fprintf(&b, "- 导出时间：%s\n", now.Format(time.RFC3339))
	fmt.Fprintf(&b, "- 消息数：%d\n\n", len(msgs))

	for i := range msgs {
		msg := &msgs[i]
		text := ""
		if content := msg.Content(); !content.Hidden {
			text = strings.TrimSpace(content.Text)
		}
		reasoning := ""
		if msg.Role == message.Assistant {
			reasoning = strings.TrimSpace(msg.ReasoningContent().Thinking)
		}
		toolCalls := msg.ToolCalls()
		toolResults := msg.ToolResults()
		attachments := len(msg.BinaryContent()) + len(msg.ImageURLContent())
		if text == "" && reasoning == "" && len(toolCalls) == 0 && len(toolResults) == 0 && attachments == 0 {
			continue
		}
		heading := "助手"
		switch {
		case msg.IsSummaryMessage:
			heading = "上下文摘要"
		case msg.Role == message.User:
			heading = "用户"
		case msg.Role == message.System:
			heading = "系统"
		case msg.Role == message.Tool:
			heading = "工具"
		}
		fmt.Fprintf(&b, "---\n\n## %s\n\n", heading)
		if text != "" {
			b.WriteString(text)
			b.WriteString("\n\n")
		}
		if reasoning != "" {
			b.WriteString("<details>\n<summary>思考过程</summary>\n\n")
			b.WriteString(reasoning)
			b.WriteString("\n\n</details>\n\n")
		}
		for _, tc := range toolCalls {
			fmt.Fprintf(&b, "**工具调用** `%s`\n\n", tc.Name)
			if input := strings.TrimSpace(tc.Input); input != "" {
				fmt.Fprintf(&b, "```json\n%s\n```\n\n", input)
			}
		}
		for _, tr := range toolResults {
			label := tr.Name
			if tr.IsError {
				label += "（失败）"
			}
			fmt.Fprintf(&b, "**工具结果** `%s`\n\n", label)
			if content := strings.TrimSpace(tr.Content); content != "" {
				fmt.Fprintf(&b, "```\n%s\n```\n\n", content)
			}
		}
		if attachments > 0 {
			fmt.Fprintf(&b, "_附件：%d 个_\n\n", attachments)
		}
	}
	return b.String()
}

func cmpOrString(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}
