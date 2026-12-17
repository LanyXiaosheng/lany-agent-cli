package chat

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/crush/internal/agent/tools"
	"github.com/charmbracelet/crush/internal/message"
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
	collapsed := renderer.RenderTool(&sty, 80, &ToolRenderOpts{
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
	require.Len(t, lines, 3, "collapsed View should be a 3-row rounded card")
	require.True(t, strings.HasPrefix(lines[0], "╭"))
	require.Contains(t, lines[1], "✓ View")
	require.Contains(t, lines[1], "5 行 · 空格展开")
	require.True(t, strings.HasPrefix(lines[2], "╰"))

	expanded := renderer.RenderTool(&sty, 80, &ToolRenderOpts{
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
	require.Greater(t, strings.Count(plainExpanded, "\n"), 4, "expanded View should render file lines")
}

func TestEditToolHeaderBadgeAndFramedDiff(t *testing.T) {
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
	out := renderer.RenderTool(&sty, 80, &ToolRenderOpts{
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
	require.Contains(t, plain, "✓ Edit")
	require.Contains(t, plain, "+4 -1")
	require.Contains(t, plain, "diff ─")
	require.Contains(t, plain, "Go · Unified Diff")
	t.Logf("\n%s", plain)
}

func TestBashToolCompactPassCard(t *testing.T) {
	sty := styles.LanyAurora()
	input, err := json.Marshal(tools.BashParams{
		Command:     "go test ./internal/httpx/...",
		Description: "go test ./internal/httpx/...",
	})
	require.NoError(t, err)

	renderer := &BashToolRenderContext{}
	out := renderer.RenderTool(&sty, 80, &ToolRenderOpts{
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
	plain := ansi.Strip(out)
	lines := strings.Split(plain, "\n")
	require.Len(t, lines, 3, "collapsed successful Bash should render as a compact 3-row rounded card")
	require.Contains(t, lines[1], "✓ Bash")
	require.Contains(t, lines[1], "PASS")
	t.Logf("\n%s", plain)
}
