package chat

import (
	"encoding/json"
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/crush/internal/agent/tools"
	"github.com/charmbracelet/crush/internal/fsext"
	"github.com/charmbracelet/crush/internal/message"
	"github.com/charmbracelet/crush/internal/ui/common"
	"github.com/charmbracelet/crush/internal/ui/styles"
)

// -----------------------------------------------------------------------------
// View Tool
// -----------------------------------------------------------------------------

// ViewToolMessageItem is a message item that represents a view tool call.
type ViewToolMessageItem struct {
	*baseToolMessageItem
}

var _ ToolMessageItem = (*ViewToolMessageItem)(nil)

// NewViewToolMessageItem creates a new [ViewToolMessageItem].
func NewViewToolMessageItem(
	sty *styles.Styles,
	toolCall message.ToolCall,
	result *message.ToolResult,
	canceled bool,
) ToolMessageItem {
	return newBaseToolMessageItem(sty, toolCall, result, &ViewToolRenderContext{}, canceled)
}

// ViewToolRenderContext renders view tool messages.
type ViewToolRenderContext struct{}

// RenderTool implements the [ToolRenderer] interface.
func (v *ViewToolRenderContext) RenderTool(sty *styles.Styles, width int, opts *ToolRenderOpts) string {
	cappedWidth := min(width, maxTextWidth)
	if opts.IsStreamingInput() {
		return pendingTool(sty, "View", opts.Anim, opts.Compact)
	}

	var params tools.ViewParams
	if err := json.Unmarshal([]byte(opts.ToolCall.Input), &params); err != nil {
		return toolErrorContent(sty, &message.ToolResult{Content: "Invalid parameters"}, cappedWidth)
	}

	file := fsext.PrettyPath(params.FilePath)
	toolParams := []string{file}
	if params.Limit != 0 {
		toolParams = append(toolParams, "limit", fmt.Sprintf("%d", params.Limit))
	}
	if params.Offset != 0 {
		toolParams = append(toolParams, "offset", fmt.Sprintf("%d", params.Offset))
	}

	header := toolHeader(sty, opts.Status, "View", cappedWidth, opts, toolParams...)
	if opts.Compact {
		return header
	}

	if block, ok := toolStateBlock(sty, opts, cappedWidth, header); ok {
		return block
	}

	if !opts.HasResult() {
		return header
	}

	// Handle image content.
	if opts.Result.Data != "" && strings.HasPrefix(opts.Result.MIMEType, "image/") {
		body := toolOutputImageContent(sty, opts.Result.Data, opts.Result.MIMEType)
		return joinToolParts(header, body)
	}

	// Try to get content from metadata first (contains actual file content).
	var meta tools.ViewResponseMetadata
	content := opts.Result.Content
	if err := json.Unmarshal([]byte(opts.Result.Metadata), &meta); err == nil && meta.Content != "" {
		content = meta.Content
	}

	// Handle skill content.
	if meta.ResourceType == tools.ViewResourceSkill {
		body := toolOutputSkillContent(sty, meta.ResourceName, meta.ResourceDescription)
		return joinToolParts(header, body)
	}

	if content == "" {
		return header
	}

	// Keep View as a clean 1-line timeline entry by default so reading files
	// doesn't flood the chat stream; clicking or pressing Space expands the code
	// inside a rail-mounted rounded card.
	lineCount := strings.Count(content, "\n") + 1
	if !opts.ExpandedContent {
		badgeText := fmt.Sprintf("%d 行 · 空格展开 ▸", lineCount)
		if opts.Elapsed >= toolTimerThreshold {
			badgeText = fmt.Sprintf("%d 行 · %s ▸", lineCount, common.FormatDuration(opts.Elapsed))
		}
		badgeStyle := lipgloss.NewStyle().Foreground(sty.Resource.DefaultDescFg)
		return renderTimelineToolRow(sty, opts.Status, "View", file, badgeStyle.Render(badgeText), cappedWidth)
	}

	// Render code content with syntax highlighting inside a rail-embedded card.
	cardW := max(14, cappedWidth-3)
	body := toolOutputCodeContent(sty, params.FilePath, content, params.Offset, max(10, cardW-2), opts.ExpandedContent)
	badgeStyle := lipgloss.NewStyle().Foreground(sty.Resource.DefaultDescFg)
	if bg, hasBg := toolCardBg(sty); hasBg {
		badgeStyle = badgeStyle.Background(bg)
	}
	return renderRailEmbeddedCard(sty, opts.Status, "View", file, badgeStyle.Render(fmt.Sprintf("%d 行 · 空格收起", lineCount)), body, cappedWidth)
}

// -----------------------------------------------------------------------------
// Write Tool
// -----------------------------------------------------------------------------

// WriteToolMessageItem is a message item that represents a write tool call.
type WriteToolMessageItem struct {
	*baseToolMessageItem
}

var _ ToolMessageItem = (*WriteToolMessageItem)(nil)

// NewWriteToolMessageItem creates a new [WriteToolMessageItem].
func NewWriteToolMessageItem(
	sty *styles.Styles,
	toolCall message.ToolCall,
	result *message.ToolResult,
	canceled bool,
) ToolMessageItem {
	return newBaseToolMessageItem(sty, toolCall, result, &WriteToolRenderContext{}, canceled)
}

// WriteToolRenderContext renders write tool messages.
type WriteToolRenderContext struct{}

// RenderTool implements the [ToolRenderer] interface.
func (w *WriteToolRenderContext) RenderTool(sty *styles.Styles, width int, opts *ToolRenderOpts) string {
	cappedWidth := cappedMessageWidth(width)
	if opts.IsStreamingInput() {
		return pendingTool(sty, "Write", opts.Anim, opts.Compact)
	}

	var params tools.WriteParams
	if err := json.Unmarshal([]byte(opts.ToolCall.Input), &params); err != nil {
		return toolErrorContent(sty, &message.ToolResult{Content: "Invalid parameters"}, cappedWidth)
	}

	file := fsext.PrettyPath(params.FilePath)
	header := toolHeader(sty, opts.Status, "Write", cappedWidth, opts, file)
	if opts.Compact {
		return header
	}

	if !opts.HasResult() {
		if block, ok := toolStateBlock(sty, opts, cappedWidth, header); ok {
			return block
		}
		return header
	}

	// On error with diff metadata (e.g. denied permission), show error + diff.
	if opts.Result.IsError {
		var meta tools.WriteResponseMetadata
		if err := json.Unmarshal([]byte(opts.Result.Metadata), &meta); err == nil && meta.Diff != "" {
			errLine := toolErrorContent(sty, opts.Result, cappedWidth)
			diff := toolOutputDiffContentFromUnified(sty, meta.Diff, cappedWidth, opts.ExpandedContent)
			return strings.Join([]string{header, "", errLine, "", diff}, "\n")
		}
		return joinToolParts(header, toolErrorContent(sty, opts.Result, cappedWidth))
	}

	// Render code content with syntax highlighting.
	if params.Content != "" {
		body := toolOutputCodeContent(sty, params.FilePath, params.Content, 0, cappedWidth, opts.ExpandedContent)
		return joinToolParts(header, body)
	}

	return header
}

// -----------------------------------------------------------------------------
// Edit Tool
// -----------------------------------------------------------------------------

// EditToolMessageItem is a message item that represents an edit tool call.
type EditToolMessageItem struct {
	*baseToolMessageItem
}

var _ ToolMessageItem = (*EditToolMessageItem)(nil)

// NewEditToolMessageItem creates a new [EditToolMessageItem].
func NewEditToolMessageItem(
	sty *styles.Styles,
	toolCall message.ToolCall,
	result *message.ToolResult,
	canceled bool,
) ToolMessageItem {
	return newBaseToolMessageItem(sty, toolCall, result, &EditToolRenderContext{}, canceled)
}

// EditToolRenderContext renders edit tool messages.
type EditToolRenderContext struct{}

// RenderTool implements the [ToolRenderer] interface.
func (e *EditToolRenderContext) RenderTool(sty *styles.Styles, width int, opts *ToolRenderOpts) string {
	// Edit tool uses full width for diffs.
	if opts.IsStreamingInput() {
		return pendingTool(sty, "Edit", opts.Anim, opts.Compact)
	}

	var params tools.EditParams
	if err := json.Unmarshal([]byte(opts.ToolCall.Input), &params); err != nil {
		return toolErrorContent(sty, &message.ToolResult{Content: "Invalid parameters"}, width)
	}

	file := fsext.PrettyPath(params.FilePath)
	header := toolHeader(sty, opts.Status, "Edit", width, opts, file)
	if opts.Compact {
		return header
	}

	if !opts.HasResult() {
		if block, ok := toolStateBlock(sty, opts, width, header); ok {
			return block
		}
		return header
	}

	// Get diff content from metadata.
	var meta tools.EditResponseMetadata
	if err := json.Unmarshal([]byte(opts.Result.Metadata), &meta); err != nil {
		bodyWidth := width - toolBodyLeftPaddingTotal
		body := sty.Tool.Body.Render(toolOutputPlainContent(sty, opts.Result.Content, bodyWidth, opts.ExpandedContent))
		return joinToolParts(header, body)
	}

	// On error (e.g. denied permission), show the error above the diff. An
	// edit can also fail before there is any diff to show — refusing to touch
	// a file that was never read, for one — and then the metadata carries no
	// content. Rendering a diff of nothing still emits its padding, which
	// reads as a stray blank line hanging under the error.
	if opts.Result.IsError {
		if !opts.ExpandedContent && meta.OldContent == "" && meta.NewContent == "" {
			return renderTimelineErrorRow(sty, "Edit", file, toolErrorText(opts.Result), width)
		}
		errLine := toolErrorContent(sty, opts.Result, width)
		if meta.OldContent == "" && meta.NewContent == "" {
			return joinToolParts(header, errLine)
		}
		diff := toolOutputDiffContent(sty, file, meta.OldContent, meta.NewContent, width, opts.ExpandedContent)
		return strings.Join([]string{header, "", errLine, "", diff}, "\n")
	}

	cardW := max(14, width-3)
	diffBody, modeLabel := toolOutputDiffBody(sty, file, meta.OldContent, meta.NewContent, cardW, opts.ExpandedContent)

	bg, hasBg := toolCardBg(sty)
	addStyle := sty.Files.Additions
	delStyle := sty.Files.Deletions
	metaStyle := lipgloss.NewStyle().Foreground(sty.Resource.DefaultDescFg)
	space := " "
	if hasBg {
		addStyle = addStyle.Background(bg)
		delStyle = delStyle.Background(bg)
		metaStyle = metaStyle.Background(bg)
		space = lipgloss.NewStyle().Background(bg).Render(" ")
	}
	var statParts []string
	if meta.Additions > 0 {
		statParts = append(statParts, addStyle.Render(fmt.Sprintf("+%d", meta.Additions)))
	}
	if meta.Removals > 0 {
		statParts = append(statParts, delStyle.Render(fmt.Sprintf("-%d", meta.Removals)))
	}
	langMeta := metaStyle.Render(fmt.Sprintf("%s · %s", diffLanguageLabel(file), modeLabel))
	var badge string
	if len(statParts) > 0 {
		badge = strings.Join(statParts, space) + metaStyle.Render(" · ") + langMeta
	} else {
		badge = langMeta
	}
	return renderRailEmbeddedCard(sty, opts.Status, "Edit", file, badge, diffBody, width)
}

// -----------------------------------------------------------------------------
// MultiEdit Tool
// -----------------------------------------------------------------------------

// MultiEditToolMessageItem is a message item that represents a multi-edit tool call.
type MultiEditToolMessageItem struct {
	*baseToolMessageItem
}

var _ ToolMessageItem = (*MultiEditToolMessageItem)(nil)

// NewMultiEditToolMessageItem creates a new [MultiEditToolMessageItem].
func NewMultiEditToolMessageItem(
	sty *styles.Styles,
	toolCall message.ToolCall,
	result *message.ToolResult,
	canceled bool,
) ToolMessageItem {
	return newBaseToolMessageItem(sty, toolCall, result, &MultiEditToolRenderContext{}, canceled)
}

// MultiEditToolRenderContext renders multi-edit tool messages.
type MultiEditToolRenderContext struct{}

// RenderTool implements the [ToolRenderer] interface.
func (m *MultiEditToolRenderContext) RenderTool(sty *styles.Styles, width int, opts *ToolRenderOpts) string {
	// MultiEdit tool uses full width for diffs.
	if opts.IsStreamingInput() {
		return pendingTool(sty, "Multi-Edit", opts.Anim, opts.Compact)
	}

	var params tools.MultiEditParams
	if err := json.Unmarshal([]byte(opts.ToolCall.Input), &params); err != nil {
		return toolErrorContent(sty, &message.ToolResult{Content: "Invalid parameters"}, width)
	}

	file := fsext.PrettyPath(params.FilePath)
	toolParams := []string{file}
	if len(params.Edits) > 0 {
		toolParams = append(toolParams, "edits", fmt.Sprintf("%d", len(params.Edits)))
	}

	header := toolHeader(sty, opts.Status, "Multi-Edit", width, opts, toolParams...)
	if opts.Compact {
		return header
	}

	if !opts.HasResult() {
		if block, ok := toolStateBlock(sty, opts, width, header); ok {
			return block
		}
		return header
	}

	// Get diff content from metadata.
	var meta tools.MultiEditResponseMetadata
	if err := json.Unmarshal([]byte(opts.Result.Metadata), &meta); err != nil {
		bodyWidth := width - toolBodyLeftPaddingTotal
		body := sty.Tool.Body.Render(toolOutputPlainContent(sty, opts.Result.Content, bodyWidth, opts.ExpandedContent))
		return joinToolParts(header, body)
	}

	// Render diff with optional failed edits note.
	diff := toolOutputMultiEditDiffContent(sty, file, meta, len(params.Edits), width, opts.ExpandedContent)

	// On error (e.g. denied permission), show the error above the diff. An
	// edit can also fail before there is any diff to show — refusing to touch
	// a file that was never read, for one — and then the metadata carries no
	// content. Rendering a diff of nothing still emits its padding, which
	// reads as a stray blank line hanging under the error.
	if opts.Result.IsError {
		errLine := toolErrorContent(sty, opts.Result, width)
		if meta.OldContent == "" && meta.NewContent == "" {
			return joinToolParts(header, errLine)
		}
		return strings.Join([]string{header, "", errLine, "", diff}, "\n")
	}

	return joinToolParts(header, diff)
}

// -----------------------------------------------------------------------------
// Download Tool
// -----------------------------------------------------------------------------

// DownloadToolMessageItem is a message item that represents a download tool call.
type DownloadToolMessageItem struct {
	*baseToolMessageItem
}

var _ ToolMessageItem = (*DownloadToolMessageItem)(nil)

// NewDownloadToolMessageItem creates a new [DownloadToolMessageItem].
func NewDownloadToolMessageItem(
	sty *styles.Styles,
	toolCall message.ToolCall,
	result *message.ToolResult,
	canceled bool,
) ToolMessageItem {
	return newBaseToolMessageItem(sty, toolCall, result, &DownloadToolRenderContext{}, canceled)
}

// DownloadToolRenderContext renders download tool messages.
type DownloadToolRenderContext struct{}

// RenderTool implements the [ToolRenderer] interface.
func (d *DownloadToolRenderContext) RenderTool(sty *styles.Styles, width int, opts *ToolRenderOpts) string {
	cappedWidth := cappedMessageWidth(width)
	if opts.IsStreamingInput() {
		return pendingTool(sty, "Download", opts.Anim, opts.Compact)
	}

	var params tools.DownloadParams
	if err := json.Unmarshal([]byte(opts.ToolCall.Input), &params); err != nil {
		return toolErrorContent(sty, &message.ToolResult{Content: "Invalid parameters"}, cappedWidth)
	}

	toolParams := []string{params.URL}
	if params.FilePath != "" {
		toolParams = append(toolParams, "file_path", fsext.PrettyPath(params.FilePath))
	}
	if params.Timeout != 0 {
		toolParams = append(toolParams, "timeout", formatTimeout(params.Timeout))
	}

	header := toolHeader(sty, opts.Status, "Download", cappedWidth, opts, toolParams...)
	if opts.Compact {
		return header
	}

	if block, ok := toolStateBlock(sty, opts, cappedWidth, header); ok {
		return block
	}

	if opts.HasEmptyResult() {
		return header
	}

	bodyWidth := cappedWidth - toolBodyLeftPaddingTotal
	body := sty.Tool.Body.Render(toolOutputPlainContent(sty, opts.Result.Content, bodyWidth, opts.ExpandedContent))
	return joinToolParts(header, body)
}
