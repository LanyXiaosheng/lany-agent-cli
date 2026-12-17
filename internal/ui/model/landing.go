package model

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/crush/internal/ui/common"
	"github.com/charmbracelet/crush/internal/workspace"
	"github.com/charmbracelet/x/ansi"
)

// selectedLargeModel returns the currently selected large language model as
// memoized by the off-thread busy/agent probe (see workspace_cache.go), or
// nil when the agent isn't ready. It must never probe the workspace: it is
// called on every frame and AgentIsReady/AgentModel are synchronous HTTP
// round-trips in client/server mode.
func (m *UI) selectedLargeModel() *workspace.AgentModel {
	if m.agentReady {
		model := m.agentModel
		return &model
	}
	return nil
}

// landingView renders the landing cockpit showing a welcoming build card
// (workspace, active model, and quick-start hints) above balanced LSP/MCP/Skills
// resource columns.
func (m *UI) landingView() string {
	t := m.com.Styles
	width := m.layout.main.Dx()
	pageHeight := max(1, m.layout.main.Dy()-1)
	contentWidth := min(width, 108)

	cwd := common.PrettyPathInline(t, m.com.Workspace.WorkingDir(), m.gitBranchLabel(), contentWidth)
	model := m.modelInfo(contentWidth)

	// Very short terminals fall back to a compact stack without the card chrome.
	if short, ok := m.shortLandingView(cwd, model); ok {
		return short
	}

	welcomeCard := m.landingWelcomeCard(contentWidth, pageHeight >= 17)
	page := welcomeCard

	remaining := pageHeight - 1 - lipgloss.Height(welcomeCard) - 1
	if content := m.landingSections(contentWidth, remaining); content != "" {
		page = lipgloss.JoinVertical(lipgloss.Left, welcomeCard, "", content)
	}

	return lipgloss.NewStyle().
		Width(width).
		Height(pageHeight).
		MaxHeight(pageHeight).
		PaddingTop(1).
		Render(page)
}

// landingWelcomeCard renders the rounded hero build card containing the
// greeting, current workspace/git branch, active model summary, and an
// optional two-column quick-start guide when vertical space permits.
func (m *UI) landingWelcomeCard(width int, showTips bool) string {
	t := m.com.Styles
	cardStyle := lipgloss.NewStyle().
		Width(width).
		Border(lipgloss.RoundedBorder()).
		BorderForeground(t.Logo.FieldColor).
		Padding(0, 2)

	innerWidth := max(10, width-cardStyle.GetHorizontalFrameSize())

	// Top row: welcome headline on the left, workspace path + git branch on the right.
	greeting := lipgloss.NewStyle().
		Foreground(t.Logo.TitleColorB).
		Bold(true).
		Render("✦ 欢迎回来 · 准备好开始构建了吗？")
	pathBudget := max(0, innerWidth-lipgloss.Width(greeting)-2)
	var headerRow string
	if pathBudget >= 10 {
		cwdRight := common.PrettyPathInline(t, m.com.Workspace.WorkingDir(), m.gitBranchLabel(), pathBudget)
		gap := max(1, innerWidth-lipgloss.Width(greeting)-lipgloss.Width(cwdRight))
		headerRow = greeting + strings.Repeat(" ", gap) + cwdRight
	} else {
		headerRow = ansi.Truncate(greeting, innerWidth, "…")
	}

	modelBlock := m.modelInfo(innerWidth)
	rows := []string{headerRow, "", modelBlock}

	if showTips && innerWidth >= 56 {
		divider := lipgloss.NewStyle().
			Foreground(t.Logo.FieldColor).
			Render(strings.Repeat("─", innerWidth))

		keyStyle := lipgloss.NewStyle().Foreground(t.Logo.TitleColorA).Bold(true)
		descStyle := t.Resource.AdditionalText
		tip := func(k, d string, colW int) string {
			line := keyStyle.Render("▸ "+k) + "  " + descStyle.Render(d)
			return lipgloss.NewStyle().Width(colW).Render(ansi.Truncate(line, colW, "…"))
		}

		colW := (innerWidth - 3) / 2
		leftCol := lipgloss.JoinVertical(lipgloss.Left,
			tip("直接输入需求", "分析架构、编写与重构代码", colW),
			tip("Shift+Tab", "切换 规划 / YOLO / 标准模式", colW),
			tip("! 命令", "终端直跑 Shell 并共享输出", colW),
		)
		rightCol := lipgloss.JoinVertical(lipgloss.Left,
			tip("@ 引用文件", "模糊搜索并附加代码上下文", colW),
			tip("/ 或 Ctrl+P", "命令面板（主题 / Skills / MCP）", colW),
			tip("Ctrl+L / S", "切换代理模型 · 恢复历史会话", colW),
		)
		tipsGrid := lipgloss.JoinHorizontal(lipgloss.Top, leftCol, "   ", rightCol)
		rows = append(rows, divider, tipsGrid)
	}

	return cardStyle.Render(lipgloss.JoinVertical(lipgloss.Left, rows...))
}

// landingSections renders the LSP, MCP, skills and channels columns evenly
// across width in height rows, or nothing when height cannot fit a heading,
// its blank line and one item.
func (m *UI) landingSections(width, height int) string {
	// Rows left for list items once each column's heading and blank line
	// are spent. Overshooting this clips the "…还有 N 项" hint off the bottom.
	sectionHeight := height - 2
	if sectionHeight < 1 {
		return ""
	}

	// Channels are experimental and opt-in, so their column only appears
	// once a server is opted in; otherwise the other columns keep their
	// full width.
	channels := m.channelStatusItems()
	columns := 3
	if len(channels) > 0 {
		columns = 4
	}
	const colGap = 2
	colWidth := max(14, (width-(columns-1)*colGap)/columns)
	spacer := strings.Repeat(" ", colGap)

	lspSection := m.lspInfo(colWidth, sectionHeight, true)
	mcpSection := m.mcpInfo(colWidth, sectionHeight, true)
	skillsSection := m.skillsInfo(colWidth, sectionHeight, true)
	sections := []string{lspSection, spacer, mcpSection, spacer, skillsSection}
	if len(channels) > 0 {
		sections = append(sections, spacer, m.channelsInfo(channels, colWidth, sectionHeight, true))
	}
	return lipgloss.JoinHorizontal(lipgloss.Top, sections...)
}

// landingFullHeight is the main-area height the full landing cockpit needs.
func landingFullHeight(modelRows int) int {
	return 1 + 8 + modelRows + 1 + landingSectionsMinHeight + 1
}

// landingSectionsMinHeight is the height the status columns need to
// show anything useful: a title, a blank row and one item.
const landingSectionsMinHeight = 3

// shortLandingView renders a compact landing layout when the terminal is too
// short to hold the welcome card cleanly.
func (m *UI) shortLandingView(cwd, model string) (string, bool) {
	height := m.layout.main.Dy()
	if height >= 11 {
		return "", false
	}
	width := m.layout.main.Dx()
	modelRows := lipgloss.Height(model)
	budget := height
	var parts []string
	if budget >= 1 {
		parts = append(parts, cwd)
		budget--
	}
	if budget >= modelRows {
		if budget > modelRows {
			parts = append(parts, "")
			budget--
		}
		parts = append(parts, model)
		budget -= modelRows
		if budget >= landingSectionsMinHeight {
			if budget > landingSectionsMinHeight {
				parts = append(parts, "")
				budget--
			}
			parts = append(parts, m.landingSections(min(width, 108), budget))
			budget = 0
		}
	}
	style := lipgloss.NewStyle().Width(width).MaxHeight(max(0, height))
	if budget > 0 {
		style = style.PaddingTop(1)
	}
	return style.Render(lipgloss.JoinVertical(lipgloss.Left, parts...)), true
}

// formatResourceHeading builds a localized heading with an optional count.
func formatResourceHeading(label string, count int) string {
	if count > 0 {
		return fmt.Sprintf("%s (%d)", label, count)
	}
	return label
}
