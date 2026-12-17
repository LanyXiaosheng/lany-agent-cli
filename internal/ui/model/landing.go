package model

import (
	"cmp"
	"fmt"
	"image/color"
	"maps"
	"slices"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/crush/internal/agent/tools/mcp"
	"github.com/charmbracelet/crush/internal/fsext"
	"github.com/charmbracelet/crush/internal/permission"
	"github.com/charmbracelet/crush/internal/ui/common"
	"github.com/charmbracelet/crush/internal/ui/styles"
	"github.com/charmbracelet/crush/internal/version"
	"github.com/charmbracelet/crush/internal/workspace"
	"github.com/charmbracelet/x/ansi"
)

// Bold 4-row geometric pixel wordmark for the Agent Command Deck hero.
// Every character is strictly 1 terminal cell wide (31 cells total).
var landingHeroWordmark = []string{
	"██       ▄██▄   ██▄  ██  ██  ██",
	"██      ██  ██  ███▄ ██   ████ ",
	"██      ██████  ██ ▀███    ██  ",
	"██████  ██  ██  ██   ██    ██  ",
}

// Compact 2-row wordmark used when the terminal is too narrow for the split hero.
var landingCompactWordmark = []string{
	"██   ▄▀▄  █▄ █  ▀▄▀",
	"██▄  █▀█  █ ▀█   █ ",
}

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

// landingView renders the centered Agent Command Deck: a single cohesive framed
// mission-control surface combining the gradient LANY identity, live model &
// workspace telemetry, horizontal Capabilities matrix (Skills / MCP / LSP),
// and Agent task starters + keycap shortcuts.
func (m *UI) landingView() string {
	t := m.com.Styles
	width := m.layout.main.Dx()
	height := m.layout.main.Dy()
	if width <= 0 || height <= 0 {
		return ""
	}

	// Very short or very narrow terminals degrade cleanly without clipping.
	if height < 12 || width < 48 {
		return m.shortLandingView(width, height)
	}

	deckW := min(width-2, 102)
	if deckW < 46 {
		deckW = width
	}
	innerW := max(20, deckW-6)

	// Decide how many bands fit comfortably inside height.
	// Full deck: top(1) + hero(6..8) + div(1) + caps(3) + div(1) + starters(3) + bot(1) = 16..18 rows.
	showStarters := height >= 16
	heroPad := height >= 19

	heroLines := m.landingHeroLines(innerW, heroPad)
	capLines := m.landingCapabilityRows(innerW)

	sections := [][]string{heroLines, capLines}
	if showStarters {
		sections = append(sections, m.landingStarterRows(innerW))
	}

	topLeft, topRight := m.landingTopBorderBadges()
	deck := renderDeckFrame(deckW, t.Logo.FieldColor, topLeft, topRight, sections)
	if lipgloss.Height(deck) > height {
		return m.shortLandingView(width, height)
	}

	return lipgloss.Place(
		width,
		height,
		lipgloss.Center,
		lipgloss.Center,
		deck,
	)
}

// landingTopBorderBadges returns the left brand title and right live status
// pill embedded directly into the top rounded frame border.
func (m *UI) landingTopBorderBadges() (string, string) {
	t := m.com.Styles
	ver := strings.TrimSpace(version.Version)
	if ver == "" || ver == "devel" || ver == "(devel)" || strings.HasPrefix(ver, "v0.0.0-") {
		ver = "v1.0.0"
	}

	accent := lipgloss.NewStyle().Foreground(t.Logo.TitleColorB).Bold(true)
	brand := styles.ApplyBoldForegroundGrad(t.Logo.GradCanvas, "LANY AGENT", t.Logo.TitleColorA, t.Logo.TitleColorB)
	muted := lipgloss.NewStyle().Foreground(t.Resource.AdditionalText.GetForeground())
	left := accent.Render("✦ ") + brand + muted.Render(" · "+ver)

	model := m.selectedLargeModel()
	if model == nil {
		warn := lipgloss.NewStyle().Foreground(t.Tool.IconCancelled.GetForeground()).Bold(true)
		return left, warn.Render("◌ 待选模型")
	}

	providerShort := m.landingProviderShort(model)
	onlineDot := lipgloss.NewStyle().Foreground(t.Tool.IconSuccess.GetForeground()).Bold(true).Render("●")
	readyTxt := lipgloss.NewStyle().Foreground(t.Tool.IconSuccess.GetForeground()).Bold(true).Render("READY")
	if providerShort != "" {
		return left, onlineDot + " " + readyTxt + muted.Render(" · ") + t.ModelInfo.Name.Render(providerShort)
	}
	return left, onlineDot + " " + readyTxt
}

// landingHeroLines renders the top split pane of the Agent Command Deck:
// left side = gradient LANY wordmark + identity, right side = live Agent telemetry.
func (m *UI) landingHeroLines(innerW int, padVertical bool) []string {
	t := m.com.Styles
	borderFg := lipgloss.NewStyle().Foreground(t.Logo.FieldColor)

	// Wide split layout when there is room for the 31-cell wordmark + divider + telemetry.
	if innerW >= 74 {
		leftW := 35
		rightW := innerW - leftW - 3 // 3 cells for " │ "

		wordmark := make([]string, 0, len(landingHeroWordmark)+2)
		for _, row := range landingHeroWordmark {
			grad := styles.ApplyForegroundGrad(t.Logo.GradCanvas, row, t.Logo.TitleColorA, t.Logo.TitleColorB)
			wordmark = append(wordmark, centerPad(grad, leftW))
		}
		wordmark = append(wordmark, strings.Repeat(" ", leftW))
		tagline := lipgloss.NewStyle().Foreground(t.Logo.TitleColorB).Bold(true).Render("Lany.Xs") +
			borderFg.Render(" · ") +
			t.Resource.AdditionalText.Render("Autonomous Code Agent")
		wordmark = append(wordmark, centerPad(tagline, leftW))

		telemetry := m.landingTelemetryLines(rightW)

		rows := max(len(wordmark), len(telemetry))
		out := make([]string, 0, rows+2)
		if padVertical {
			out = append(out, "")
		}
		sep := borderFg.Render(" │ ")
		for i := range rows {
			l := strings.Repeat(" ", leftW)
			if i < len(wordmark) {
				l = padOrTrunc(wordmark[i], leftW)
			}
			r := strings.Repeat(" ", rightW)
			if i < len(telemetry) {
				r = padOrTrunc(telemetry[i], rightW)
			}
			out = append(out, l+sep+r)
		}
		if padVertical {
			out = append(out, "")
		}
		return out
	}

	// Narrow stacked layout inside the same frame.
	var out []string
	for _, row := range landingCompactWordmark {
		out = append(out, centerPad(styles.ApplyForegroundGrad(t.Logo.GradCanvas, row, t.Logo.TitleColorA, t.Logo.TitleColorB), innerW))
	}
	if padVertical {
		out = append(out, "")
	}
	out = append(out, m.landingTelemetryLines(innerW)...)
	return out
}

// landingTelemetryLines renders aligned live Agent telemetry rows (model,
// proxy/reasoning, capability specs, workspace path, git branch & mode).
func (m *UI) landingTelemetryLines(width int) []string {
	t := m.com.Styles
	labelStyle := lipgloss.NewStyle().Foreground(t.Resource.AdditionalText.GetForeground())
	valMuted := t.Resource.AdditionalText
	sepDot := lipgloss.NewStyle().Foreground(t.Logo.FieldColor).Render(" · ")

	row := func(label, val string) string {
		// 6-cell CJK label column ("主模型" = 6 display cells) + 2-cell gutter.
		l := padOrTrunc(labelStyle.Render(label), 6)
		v := ansi.Truncate(val, max(4, width-8), "…")
		return l + "  " + v
	}

	model := m.selectedLargeModel()
	var modelVal, routeVal, specVal string
	if model != nil {
		icon := lipgloss.NewStyle().Foreground(t.Logo.TitleColorB).Bold(true).Render("◆")
		modelVal = icon + " " + t.ModelInfo.Name.Render(model.CatwalkCfg.Name)

		providerName := m.landingProviderFull(model)
		reasoning := m.landingReasoningText(model)
		switch {
		case providerName != "" && reasoning != "":
			routeVal = t.ModelInfo.Provider.Render(providerName) + sepDot + lipgloss.NewStyle().Foreground(t.Logo.TitleColorA).Render(reasoning)
		case providerName != "":
			routeVal = t.ModelInfo.Provider.Render(providerName)
		case reasoning != "":
			routeVal = lipgloss.NewStyle().Foreground(t.Logo.TitleColorA).Render(reasoning)
		default:
			routeVal = valMuted.Render("默认路由")
		}

		var specs []string
		if cw := model.CatwalkCfg.ContextWindow; cw > 0 {
			specs = append(specs, fmt.Sprintf("%s 上下文", formatCompactCount(cw)))
		}
		if model.CatwalkCfg.Capabilities.Vision {
			specs = append(specs, "视觉多模态")
		}
		if model.CatwalkCfg.CanReason() {
			specs = append(specs, "深度思考")
		}
		if len(specs) == 0 {
			specVal = valMuted.Render("标准代码对话")
		} else {
			specVal = valMuted.Render(strings.Join(specs, " · "))
		}
	} else {
		modelVal = lipgloss.NewStyle().Foreground(t.Tool.IconCancelled.GetForeground()).Render("◌ 尚未选择模型（按 Ctrl+L 配置）")
		routeVal = valMuted.Render("支持 Magpie / CC-Switch / 直连 API")
		specVal = valMuted.Render("等待接入引擎")
	}

	cwdRaw := ""
	if m.com.Workspace != nil {
		cwdRaw = fsext.DirTrim(fsext.PrettyPath(m.com.Workspace.WorkingDir()), 3)
	}
	if cwdRaw == "" {
		cwdRaw = "~"
	}
	cwdVal := lipgloss.NewStyle().Foreground(t.Logo.TitleColorB).Render(cwdRaw)

	branch := m.gitBranchLabel()
	branchVal := valMuted.Render("非 Git 目录")
	if branch != "" {
		branchVal = lipgloss.NewStyle().Foreground(t.Tool.IconSuccess.GetForeground()).Render("⎇ " + branch)
	}
	modeVal := m.landingModeBadge()

	return []string{
		row("主模型", modelVal),
		row("代理源", routeVal),
		row("能力集", specVal),
		row("工作区", cwdVal),
		row("代码库", branchVal),
		row("运行态", modeVal+sepDot+valMuted.Render("Shift+Tab 切换")),
	}
}

// landingCapabilityRows renders the compact 3-row horizontal Capabilities matrix
// (Skills / MCP / LSP, plus Channels when opted in).
func (m *UI) landingCapabilityRows(width int) []string {
	t := m.com.Styles
	onlineDot := lipgloss.NewStyle().Foreground(t.Tool.IconSuccess.GetForeground()).Bold(true).Render("●")
	idleDot := lipgloss.NewStyle().Foreground(t.Logo.FieldColor).Render("○")
	nameCol := func(name string) string {
		return padOrTrunc(t.ModelInfo.Name.Render(name), 8)
	}
	muted := t.Resource.AdditionalText
	sep := lipgloss.NewStyle().Foreground(t.Logo.FieldColor).Render(" · ")
	accent := lipgloss.NewStyle().Foreground(t.Logo.TitleColorA)
	green := lipgloss.NewStyle().Foreground(t.Tool.IconSuccess.GetForeground())

	// 1. Skills row
	skills := m.skillStatusItems()
	var skillRow string
	if len(skills) > 0 {
		prefix := onlineDot + " " + nameCol("Skills") + padOrTrunc(green.Render(fmt.Sprintf("%d 已载入", len(skills))), 11) + "  "
		avail := max(0, width-lipgloss.Width(prefix))
		skillRow = prefix + renderInlineChips(t, skillNames(skills), avail, sep, accent)
	} else {
		prefix := idleDot + " " + nameCol("Skills") + padOrTrunc(muted.Render("0 已载入"), 11) + "  "
		skillRow = prefix + muted.Render("将技能放入 .lany/skills 或 ~/.agents/skills 自动加载")
	}

	// 2. MCP row
	var mcpList []mcp.ClientInfo
	if cfg := m.com.Config(); cfg != nil && cfg.MCP != nil {
		for _, item := range cfg.MCP.Sorted() {
			if st, ok := m.mcpStates[item.Name]; ok {
				mcpList = append(mcpList, st)
			}
		}
	}
	var mcpRow string
	if len(mcpList) > 0 {
		names := make([]string, 0, len(mcpList))
		connected := 0
		for _, st := range mcpList {
			names = append(names, st.Name)
			if st.State == mcp.StateConnected {
				connected++
			}
		}
		prefix := onlineDot + " " + nameCol("MCP") + padOrTrunc(green.Render(fmt.Sprintf("%d/%d 在线", connected, len(mcpList))), 11) + "  "
		avail := max(0, width-lipgloss.Width(prefix))
		mcpRow = prefix + renderInlineChips(t, names, avail, sep, accent)
	} else {
		prefix := idleDot + " " + nameCol("MCP") + padOrTrunc(muted.Render("按需扩展"), 11) + "  "
		mcpRow = prefix + muted.Render("按 Ctrl+P 打开 MCP 管理或编辑 ~/.config/lany/lany.json")
	}

	// 3. LSP row
	lspStates := slices.SortedFunc(maps.Values(m.lspStates), func(a, b workspace.LSPClientInfo) int {
		return strings.Compare(a.Name, b.Name)
	})
	var lspRow string
	if len(lspStates) > 0 {
		names := make([]string, 0, len(lspStates))
		for _, st := range lspStates {
			names = append(names, st.Name)
		}
		prefix := onlineDot + " " + nameCol("LSP") + padOrTrunc(green.Render(fmt.Sprintf("%d 运行中", len(lspStates))), 11) + "  "
		avail := max(0, width-lipgloss.Width(prefix))
		lspRow = prefix + renderInlineChips(t, names, avail, sep, accent)
	} else {
		prefix := idleDot + " " + nameCol("LSP") + padOrTrunc(muted.Render("自动待命"), 11) + "  "
		lspRow = prefix + muted.Render("打开代码项目时按语言自动拉起语法诊断与符号分析")
	}

	rows := []string{skillRow, mcpRow, lspRow}
	if ch := m.channelStatusItems(); len(ch) > 0 {
		names := make([]string, 0, len(ch))
		for _, item := range ch {
			names = append(names, item.name)
		}
		prefix := onlineDot + " " + nameCol("频道") + padOrTrunc(green.Render(fmt.Sprintf("%d 已启用", len(ch))), 11) + "  "
		avail := max(0, width-lipgloss.Width(prefix))
		rows = append(rows, prefix+renderInlineChips(t, names, avail, sep, accent))
	}
	return rows
}

// landingStarterRows renders Agent prompt inspirations on the left alongside
// crisp keycap shortcut pills on the right.
func (m *UI) landingStarterRows(width int) []string {
	t := m.com.Styles
	arrow := lipgloss.NewStyle().Foreground(t.Logo.TitleColorB).Bold(true).Render("› ")
	promptStyle := t.Resource.AdditionalText

	prompts := []string{
		"「梳理当前仓库的核心架构，画出模块依赖与关键调用链」",
		"「审查最近代码改动中的边界隐患，并补充测试运行验证」",
		"「围绕目标需求先制定方案，确认后再直接动手编写代码」",
	}

	bg := t.Tool.ContentLine.GetBackground()
	_, isNoColor := bg.(lipgloss.NoColor)
	keycap := func(k string) string {
		st := lipgloss.NewStyle().Foreground(t.Logo.TitleColorB).Bold(true)
		if bg != nil && !isNoColor {
			st = st.Background(bg)
		}
		return st.Render(" " + k + " ")
	}
	desc := func(s string) string {
		return t.Resource.AdditionalText.Render(" " + s)
	}

	shortcuts := [][2]string{
		{padOrTrunc(keycap("@"), 5) + desc("引用文件"), padOrTrunc(keycap("/"), 5) + desc("命令面板")},
		{padOrTrunc(keycap("!"), 5) + desc("终端直跑"), padOrTrunc(keycap("^L"), 5) + desc("切换模型")},
		{padOrTrunc(keycap("^S"), 5) + desc("历史会话"), padOrTrunc(keycap("^P"), 5) + desc("主题设置")},
	}

	if width < 76 {
		out := make([]string, 0, len(prompts))
		for _, p := range prompts {
			out = append(out, ansi.Truncate(arrow+promptStyle.Render(p), width, "…"))
		}
		return out
	}

	rightColW := 31
	leftColW := width - rightColW - 2
	out := make([]string, 0, len(prompts))
	for i, p := range prompts {
		left := padOrTrunc(arrow+promptStyle.Render(p), leftColW)
		pair := padOrTrunc(shortcuts[i][0], 16) + shortcuts[i][1]
		right := padOrTrunc(pair, rightColW)
		out = append(out, left+"  "+right)
	}
	return out
}

// landingModeBadge returns the color-coded badge for the active execution mode.
func (m *UI) landingModeBadge() string {
	t := m.com.Styles
	if m.mode == uiInputModePlan {
		return lipgloss.NewStyle().Foreground(t.Logo.TitleColorB).Bold(true).Render("▸ 规划模式")
	}
	switch m.permModeCached() {
	case permission.PermissionModeYolo:
		return lipgloss.NewStyle().Foreground(t.Tool.IconCancelled.GetForeground()).Bold(true).Render("▸ YOLO 全自动")
	case permission.PermissionModeSysadmin:
		return lipgloss.NewStyle().Foreground(t.Logo.TitleColorA).Bold(true).Render("▸ 系统管理员")
	default:
		return lipgloss.NewStyle().Foreground(t.Tool.IconSuccess.GetForeground()).Bold(true).Render("▸ 标准模式")
	}
}

func (m *UI) landingProviderFull(model *workspace.AgentModel) string {
	if model == nil {
		return ""
	}
	if cfg := m.com.Config(); cfg != nil && cfg.Providers != nil {
		if p, ok := cfg.Providers.Get(model.ModelCfg.Provider); ok && p.Name != "" {
			return p.Name
		}
	}
	return model.ModelCfg.Provider
}

func (m *UI) landingProviderShort(model *workspace.AgentModel) string {
	full := m.landingProviderFull(model)
	if idx := strings.IndexAny(full, " (（"); idx > 0 {
		return strings.TrimSpace(full[:idx])
	}
	return full
}

func (m *UI) landingReasoningText(model *workspace.AgentModel) string {
	if model == nil || !model.CatwalkCfg.CanReason() {
		return ""
	}
	if len(model.CatwalkCfg.Reasoning.EffortLevels) == 0 {
		if model.ModelCfg.Think {
			return "深度思考 · 开"
		}
		return "深度思考 · 关"
	}
	effort := cmp.Or(model.ModelCfg.ReasoningEffort, model.CatwalkCfg.Reasoning.DefaultEffortLevel)
	return fmt.Sprintf("推理 %s", common.FormatReasoningEffort(effort))
}

// renderDeckFrame wraps one or more vertical sections inside a crisp rounded
// box with an embedded titled top border and flush "├───┤" section dividers.
func renderDeckFrame(width int, borderColor color.Color, topLeft, topRight string, sections [][]string) string {
	b := lipgloss.NewStyle().Foreground(borderColor)
	innerW := max(1, width-6)

	// Top border: ╭─ <topLeft> ──── <topRight> ─╮
	leftW := lipgloss.Width(topLeft)
	rightW := lipgloss.Width(topRight)
	var topLine string
	if fill := width - 8 - leftW - rightW; fill >= 2 {
		topLine = b.Render("╭─ ") + topLeft + b.Render(" "+strings.Repeat("─", fill)+" ") + topRight + b.Render(" ─╮")
	} else if fill := width - 5 - leftW; fill >= 1 {
		topLine = b.Render("╭─ ") + topLeft + b.Render(" "+strings.Repeat("─", fill)+"╮")
	} else {
		topLine = b.Render("╭" + strings.Repeat("─", max(0, width-2)) + "╮")
	}

	divider := b.Render("├" + strings.Repeat("─", max(0, width-2)) + "┤")
	bottomLine := b.Render("╰" + strings.Repeat("─", max(0, width-2)) + "╯")

	var lines []string
	lines = append(lines, topLine)
	for sIdx, sec := range sections {
		if sIdx > 0 {
			lines = append(lines, divider)
		}
		for _, ln := range sec {
			lines = append(lines, b.Render("│  ")+padOrTrunc(ln, innerW)+b.Render("  │"))
		}
	}
	lines = append(lines, bottomLine)
	return strings.Join(lines, "\n")
}

func renderInlineChips(t *styles.Styles, names []string, maxWidth int, sep string, moreStyle lipgloss.Style) string {
	if len(names) == 0 || maxWidth <= 4 {
		return ""
	}
	sepW := lipgloss.Width(sep)
	var rendered []string
	used := 0
	for i, name := range names {
		chip := t.Resource.RowTitleBase.Render(name)
		chipW := lipgloss.Width(chip)
		remaining := len(names) - i - 1
		moreReserve := 0
		if remaining > 0 {
			moreReserve = sepW + len(fmt.Sprintf("+%d", remaining))
		}
		addW := chipW
		if len(rendered) > 0 {
			addW += sepW
		}
		if used+addW+moreReserve > maxWidth {
			if len(rendered) == 0 {
				return ansi.Truncate(chip, maxWidth, "…")
			}
			leftover := len(names) - i
			return strings.Join(rendered, sep) + sep + moreStyle.Render(fmt.Sprintf("+%d", leftover))
		}
		rendered = append(rendered, chip)
		used += addW
	}
	return strings.Join(rendered, sep)
}

func skillNames(items []skillStatusItem) []string {
	out := make([]string, 0, len(items))
	for _, it := range items {
		out = append(out, it.name)
	}
	return out
}

func formatCompactCount(n int64) string {
	switch {
	case n >= 1_000_000:
		s := fmt.Sprintf("%.1fM", float64(n)/1_000_000)
		return strings.TrimSuffix(s, ".0M") + func() string {
			if strings.HasSuffix(s, ".0M") {
				return "M"
			}
			return ""
		}()
	case n >= 1_000:
		s := fmt.Sprintf("%.1fK", float64(n)/1_000)
		if strings.HasSuffix(s, ".0K") {
			return strings.TrimSuffix(s, ".0K") + "K"
		}
		return s
	default:
		return fmt.Sprintf("%d", n)
	}
}

func padOrTrunc(s string, width int) string {
	if width <= 0 {
		return ""
	}
	w := lipgloss.Width(s)
	if w > width {
		s = ansi.Truncate(s, width, "…")
		w = lipgloss.Width(s)
	}
	if w < width {
		s += strings.Repeat(" ", width-w)
	}
	return s
}

func centerPad(s string, width int) string {
	w := lipgloss.Width(s)
	if w >= width {
		return padOrTrunc(s, width)
	}
	left := (width - w) / 2
	right := width - w - left
	return strings.Repeat(" ", left) + s + strings.Repeat(" ", right)
}

// landingFullHeight is the main-area height the full landing Agent Command Deck needs.
func landingFullHeight(_ int) int {
	return 18
}

// shortLandingView renders a compact stack when the terminal is too small for
// the full Agent Command Deck.
func (m *UI) shortLandingView(width, height int) string {
	t := m.com.Styles
	cwd := ""
	if m.com.Workspace != nil {
		cwd = common.PrettyPathInline(t, m.com.Workspace.WorkingDir(), m.gitBranchLabel(), width)
	}
	model := m.modelInfo(width)
	modelRows := lipgloss.Height(model)

	budget := height
	var parts []string
	if budget >= 1 && cwd != "" {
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
		if budget >= 3 {
			if budget > 3 {
				parts = append(parts, "")
			}
			parts = append(parts, m.landingCapabilityRows(width)...)
		}
	}
	return lipgloss.NewStyle().
		Width(width).
		MaxHeight(max(0, height)).
		Render(lipgloss.JoinVertical(lipgloss.Left, parts...))
}

// formatResourceHeading builds a localized heading with an optional count.
func formatResourceHeading(label string, count int) string {
	if count > 0 {
		return fmt.Sprintf("%s (%d)", label, count)
	}
	return label
}
