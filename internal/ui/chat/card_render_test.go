package chat

import (
	"encoding/json"
	"strings"
	"testing"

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
	require.Equal(t, 1, strings.Count(plainCollapsed, "\n")+1, "collapsed View should be a single-line summary card")
	require.Contains(t, plainCollapsed, "5 行 · 空格展开")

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
	require.Greater(t, strings.Count(plainExpanded, "\n"), 2, "expanded View should render file lines")
}

func TestEditToolHeaderBadge(t *testing.T) {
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
	firstLine := ansi.Strip(strings.Split(out, "\n")[0])
	require.Contains(t, firstLine, "Edit")
	require.Contains(t, firstLine, "+4 -1")
}
