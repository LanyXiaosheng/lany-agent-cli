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
	require.Contains(t, plainExpanded, "├")
	require.Greater(t, strings.Count(plainExpanded, "\n"), 4, "expanded View should render fused unified card")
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
	lines := strings.Split(plain, "\n")
	require.True(t, strings.HasPrefix(lines[0], "╭"))
	require.Contains(t, lines[1], "✓ Edit")
	require.Contains(t, lines[1], "+4 -1")
	require.Contains(t, lines[1], "Go · Unified")
	require.True(t, strings.HasPrefix(lines[2], "├"))
	require.True(t, strings.HasPrefix(lines[len(lines)-1], "╰"))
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
	require.Contains(t, lines[1], "PASS · 0.43s")
}

func TestGenericLanyInfoCompactAndExpanded(t *testing.T) {
	sty := styles.LanyAurora()
	renderer := &GenericToolRenderContext{}
	longContent := "[config_files]\n/Users/test/.local/share/lany/lany.json\n\n[config]\ndirty = false\n"

	collapsed := renderer.RenderTool(&sty, 80, &ToolRenderOpts{
		Status: ToolStatusSuccess,
		ToolCall: message.ToolCall{
			Name:     "crush_info",
			Input:    "{}",
			Finished: true,
		},
		Result: &message.ToolResult{Content: longContent},
	})
	plainCollapsed := ansi.Strip(collapsed)
	require.Len(t, strings.Split(plainCollapsed, "\n"), 3)
	require.Contains(t, plainCollapsed, "✓ Lany Info")
	require.Contains(t, plainCollapsed, "空格展开")

	expanded := renderer.RenderTool(&sty, 80, &ToolRenderOpts{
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
	require.Contains(t, plainExpanded, "├")
	require.Contains(t, plainExpanded, "[config_files]")
	t.Logf("\n%s", plainExpanded)
}

func TestUserMessageRoundedCard(t *testing.T) {
	sty := styles.LanyAurora()
	msg := &message.Message{
		ID:    "u1",
		Role:  message.User,
		Parts: []message.ContentPart{message.TextContent{Text: "测试一下 yolo模式"}},
	}
	item := NewUserMessageItem(&sty, msg, nil)
	plain := ansi.Strip(item.Render(82))
	lines := strings.Split(plain, "\n")
	require.Len(t, lines, 3)
	require.Contains(t, lines[0], "╭")
	require.Contains(t, lines[1], "›  测试一下 yolo模式")
	require.Contains(t, lines[2], "╰")
	t.Logf("\n%s", plain)
}
