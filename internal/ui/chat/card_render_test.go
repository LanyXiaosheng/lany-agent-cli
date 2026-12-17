package chat

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/crush/internal/agent/tools"
	"github.com/charmbracelet/crush/internal/message"
	"github.com/charmbracelet/crush/internal/ui/common"
	"github.com/charmbracelet/crush/internal/ui/styles"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/require"
)

func TestViewToolCompactSummaryAndExpand(t *testing.T) {
	sty := styles.LanyAurora()
	input, err := json.Marshal(tools.ViewParams{
		FilePath: "/tmp/very/long/path/to/src/pages/PostalHomePage.tsx",
	})
	require.NoError(t, err)
	meta, err := json.Marshal(tools.ViewResponseMetadata{
		FilePath: "/tmp/very/long/path/to/src/pages/PostalHomePage.tsx",
		Content:  "line1\nline2\nline3\nline4\nline5",
	})
	require.NoError(t, err)

	renderer := &ViewToolRenderContext{}
	collapsed := renderer.RenderTool(&sty, 86, &ToolRenderOpts{
		Status: ToolStatusSuccess,
		ToolCall: message.ToolCall{
			Name:     tools.ViewToolName,
			Input:    string(input),
			Finished: true,
		},
		Result: &message.ToolResult{
			Content:  "ok",
			Metadata: string(meta),
		},
		ExpandedContent: false,
	})
	plainCollapsed := ansi.Strip(collapsed)
	lines := strings.Split(plainCollapsed, "\n")
	require.Len(t, lines, 1, "collapsed View should be a 1-line Aurora Timeline Rail row")
	require.True(t, strings.HasPrefix(lines[0], "├─ ✓ View"))
	require.Contains(t, lines[0], "5 行 · 空格展开 ▸")

	expanded := renderer.RenderTool(&sty, 86, &ToolRenderOpts{
		Status: ToolStatusSuccess,
		ToolCall: message.ToolCall{
			Name:     tools.ViewToolName,
			Input:    string(input),
			Finished: true,
		},
		Result: &message.ToolResult{
			Content:  "ok",
			Metadata: string(meta),
		},
		ExpandedContent: true,
	})
	plainExpanded := ansi.Strip(expanded)
	expLines := strings.Split(plainExpanded, "\n")
	require.True(t, strings.HasPrefix(expLines[0], "├─ ╭"))
	require.True(t, strings.HasPrefix(expLines[1], "│  │ ✓ View"))
	require.True(t, strings.HasPrefix(expLines[2], "│  ├"))
	require.True(t, strings.HasPrefix(expLines[len(expLines)-1], "│  ╰"))
	t.Logf("\n%s\n\n%s", plainCollapsed, plainExpanded)
}

func TestEditToolUnifiedDiffCard(t *testing.T) {
	sty := styles.LanyAurora()
	input, err := json.Marshal(tools.EditParams{
		FilePath: "/tmp/example.go",
	})
	require.NoError(t, err)
	meta, err := json.Marshal(tools.EditResponseMetadata{
		Additions:  4,
		Removals:   1,
		OldContent: "a\nb\n",
		NewContent: "a\nc\nd\ne\nf\n",
	})
	require.NoError(t, err)

	renderer := &EditToolRenderContext{}
	out := renderer.RenderTool(&sty, 86, &ToolRenderOpts{
		Status: ToolStatusSuccess,
		ToolCall: message.ToolCall{
			Name:     tools.EditToolName,
			Input:    string(input),
			Finished: true,
		},
		Result: &message.ToolResult{
			Content:  "ok",
			Metadata: string(meta),
		},
	})
	plain := ansi.Strip(out)
	lines := strings.Split(plain, "\n")
	require.True(t, strings.HasPrefix(lines[0], "├─ ╭"))
	require.Contains(t, lines[1], "│  │ ✓ Edit")
	require.Contains(t, lines[1], "+4 -1")
	require.Contains(t, lines[1], "Go · Unified")
	require.True(t, strings.HasPrefix(lines[2], "│  ├"))
	require.True(t, strings.HasPrefix(lines[len(lines)-1], "│  ╰"))
	t.Logf("\n%s", plain)
}

func TestBashToolCompactPassAndErrorRail(t *testing.T) {
	sty := styles.LanyAurora()
	input, err := json.Marshal(tools.BashParams{
		Command:     "go test ./internal/httpx/...",
		Description: "go test ./internal/httpx/...",
	})
	require.NoError(t, err)

	renderer := &BashToolRenderContext{}
	okOut := renderer.RenderTool(&sty, 86, &ToolRenderOpts{
		Status:  ToolStatusSuccess,
		Elapsed: 430 * time.Millisecond,
		ToolCall: message.ToolCall{
			Name:     tools.BashToolName,
			Input:    string(input),
			Finished: true,
		},
		Result: &message.ToolResult{
			Content: "ok\nPASS",
		},
	})
	plainOk := ansi.Strip(okOut)
	require.Len(t, strings.Split(plainOk, "\n"), 1, "collapsed successful Bash should render as 1-line rail row")
	require.True(t, strings.HasPrefix(plainOk, "├─ ✓ Bash"))
	require.Contains(t, plainOk, "PASS · 0.43s")

	errOut := renderer.RenderTool(&sty, 86, &ToolRenderOpts{
		Status: ToolStatusError,
		ToolCall: message.ToolCall{
			Name:     tools.BashToolName,
			Input:    string(input),
			Finished: true,
		},
		Result: &message.ToolResult{
			Content: "unknown flag --screenshot\nusage: orca ...",
			IsError: true,
		},
	})
	plainErr := ansi.Strip(errOut)
	require.Len(t, strings.Split(plainErr, "\n"), 1, "collapsed failed Bash should render as calm 1-line rail row")
	require.Contains(t, plainErr, "├─ ✕ Bash")
	require.Contains(t, plainErr, "unknown flag --screenshot")
	require.Contains(t, plainErr, "FAIL · 空格查看")
	t.Logf("\n%s\n%s", plainOk, plainErr)
}

func TestGenericLanyInfoCompactAndExpanded(t *testing.T) {
	sty := styles.LanyAurora()
	renderer := &GenericToolRenderContext{}
	longContent := "[config_files]\n/Users/test/.local/share/lany/lany.json\n\n[config]\ndirty = false\n"

	collapsed := renderer.RenderTool(&sty, 86, &ToolRenderOpts{
		Status: ToolStatusSuccess,
		ToolCall: message.ToolCall{
			Name:     "crush_info",
			Input:    "{}",
			Finished: true,
		},
		Result: &message.ToolResult{Content: longContent},
	})
	plainCollapsed := ansi.Strip(collapsed)
	require.Len(t, strings.Split(plainCollapsed, "\n"), 1)
	require.True(t, strings.HasPrefix(plainCollapsed, "├─ ✓ Lany Info"))
	require.Contains(t, plainCollapsed, "空格展开 ▸")

	expanded := renderer.RenderTool(&sty, 86, &ToolRenderOpts{
		Status: ToolStatusSuccess,
		ToolCall: message.ToolCall{
			Name:     "crush_info",
			Input:    "{}",
			Finished: true,
		},
		Result:          &message.ToolResult{Content: longContent},
		ExpandedContent: true,
	})
	plainExpanded := ansi.Strip(expanded)
	require.True(t, strings.HasPrefix(plainExpanded, "├─ ╭"))
	require.Contains(t, plainExpanded, "│  ├")
	require.Contains(t, plainExpanded, "[config_files]")
	t.Logf("\n%s\n\n%s", plainCollapsed, plainExpanded)
}

func TestUserMessageAuroraAnchor(t *testing.T) {
	sty := styles.LanyAurora()
	common.InvalidateMarkdownRendererCache()
	msg := &message.Message{
		ID:        "u1",
		Role:      message.User,
		CreatedAt: time.Date(2026, 12, 18, 0, 18, 0, 0, time.Local).Unix(),
		Parts:     []message.ContentPart{message.TextContent{Text: "测试一下 yolo模式"}},
	}
	item := NewUserMessageItem(&sty, msg, nil)
	plain := ansi.Strip(item.Render(86))
	lines := strings.Split(plain, "\n")
	require.Len(t, lines, 1)
	require.Contains(t, lines[0], "┃ ›  测试一下 yolo模式")
	require.Contains(t, lines[0], "00:18")
	t.Logf("\n%s", plain)
}

func TestAssistantIntermediateRailAndFinalMarkdownHeadings(t *testing.T) {
	sty := styles.LanyAurora()
	common.InvalidateMarkdownRendererCache()

	// 1. Intermediate narration (with tool call) mounts on the │ rail.
	stepMsg := &message.Message{
		ID:   "a1",
		Role: message.Assistant,
		Parts: []message.ContentPart{
			message.TextContent{Text: "没装 Playwright，改读 `playwright-cli` 技能。"},
			message.ToolCall{ID: "tc1", Name: tools.BashToolName, Input: `{"command":"echo ok"}`, Finished: true},
		},
	}
	stepItem := NewAssistantMessageItem(&sty, stepMsg)
	plainStep := ansi.Strip(stepItem.Render(86))
	require.Contains(t, plainStep, "│  没装 Playwright")
	require.NotContains(t, plainStep, "◆ Lany")

	// 2. Final answer breaks out of rail with ◆ Lany header and clean Markdown headings (no raw ###).
	mdBody := "# 总览\n\n## 核心改动\n\n### 细节说明\n\n#### 补充项\n\n> 这是一段引用说明\n\n- 第一项 `orca-cli`\n- 第二项 **加粗重点**\n"
	finalMsg := &message.Message{
		ID:   "a2",
		Role: message.Assistant,
		Parts: []message.ContentPart{
			message.TextContent{Text: mdBody},
			message.Finish{Reason: message.FinishReasonEndTurn},
		},
	}
	finalItem := NewAssistantMessageItem(&sty, finalMsg)
	plainFinal := ansi.Strip(finalItem.Render(86))
	require.Contains(t, plainFinal, "◆ Lany ─")
	require.Contains(t, plainFinal, "▎ 总览")
	require.Contains(t, plainFinal, "▸ 核心改动")
	require.Contains(t, plainFinal, "› 细节说明")
	require.Contains(t, plainFinal, "· 补充项")
	require.NotContains(t, plainFinal, "## 核心改动")
	require.NotContains(t, plainFinal, "### 细节说明")
	require.NotContains(t, plainFinal, "#### 补充项")
	t.Logf("\n--- STEP ---\n%s\n\n--- FINAL ---\n%s", plainStep, plainFinal)
}
