package dialog

import (
	"fmt"
	"image"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/charmbracelet/crush/internal/ui/common"
	"github.com/charmbracelet/crush/internal/ui/keyhint"
	uv "github.com/charmbracelet/ultraviolet"
)

// QuitID is the identifier for the quit dialog.
const QuitID = "quit"

// Dialog content lines.
const (
	quitQuestion    = "确定要退出 Lany 吗？"
	quitHintLineOne = "如需直接退出"
	quitHintLineTwo = "请连续按两次 ctrl+c。"
)

// Quit represents a confirmation dialog for quitting the application.
type Quit struct {
	com        *common.Common
	selectedNo bool // true if "No" button is selected
	compositor *lipgloss.Compositor
	hoverX     int
	hoverY     int
	// runningSubAgents is how many detached subagents are still working.
	// They die with the process, so quitting throws their work away.
	runningSubAgents int
	keyMap           struct {
		LeftRight,
		EnterSpace,
		Yes,
		No,
		Tab,
		Close,
		Quit key.Binding
	}
}

var _ Dialog = (*Quit)(nil)

// NewQuit creates a new quit confirmation dialog.
func NewQuit(com *common.Common, runningSubAgents int) *Quit {
	q := &Quit{
		com:              com,
		selectedNo:       true,
		runningSubAgents: runningSubAgents,
	}
	q.keyMap.LeftRight = key.NewBinding(
		key.WithKeys("left", "right"),
		key.WithHelp("←/→", "切换选项"),
	)
	q.keyMap.EnterSpace = key.NewBinding(
		key.WithKeys("enter", " ", "space"),
		key.WithHelp("enter/space", "确认"),
	)
	q.keyMap.Yes = key.NewBinding(
		key.WithKeys("y", "Y", "ctrl+c"),
		key.WithHelp("y/ctrl+c", "确认"),
	)
	q.keyMap.No = key.NewBinding(
		key.WithKeys("n", "N"),
		key.WithHelp("n", "取消"),
	)
	q.keyMap.Tab = key.NewBinding(
		key.WithKeys("tab"),
		key.WithHelp("tab", "切换选项"),
	)
	q.keyMap.Close = CloseKey
	q.keyMap.Quit = key.NewBinding(
		key.WithKeys("ctrl+c"),
		key.WithHelp("ctrl+c", "退出"),
	)
	return q
}

// ID implements [Model].
func (*Quit) ID() string {
	return QuitID
}

// HandleMsg implements [Model].
func (q *Quit) HandleMsg(msg tea.Msg) Action {
	switch msg := msg.(type) {
	case tea.MouseMotionMsg:
		q.hoverX, q.hoverY = msg.X, msg.Y
	case tea.MouseClickMsg:
		return q.handleMouseClick(msg)
	case tea.KeyPressMsg:
		switch {
		case key.Matches(msg, q.keyMap.Quit):
			return ActionQuit{}
		case key.Matches(msg, q.keyMap.Close):
			return ActionClose{}
		case key.Matches(msg, q.keyMap.LeftRight, q.keyMap.Tab):
			q.selectedNo = !q.selectedNo
		case key.Matches(msg, q.keyMap.EnterSpace):
			if !q.selectedNo {
				return ActionQuit{}
			}
			return ActionClose{}
		case key.Matches(msg, q.keyMap.Yes):
			return ActionQuit{}
		case key.Matches(msg, q.keyMap.No, q.keyMap.Close):
			return ActionClose{}
		}
	}

	return nil
}

// handleMouseClick selects the clicked button. Clicking the already
// selected button activates it.
func (q *Quit) handleMouseClick(msg tea.MouseClickMsg) Action {
	if msg.Button != tea.MouseLeft {
		return nil
	}
	switch common.HitButtonIndex(q.compositor, msg.X, msg.Y) {
	case 0: // "Yep!"
		if q.selectedNo {
			q.selectedNo = false
			return nil
		}
		return ActionQuit{}
	case 1: // "Nope"
		if !q.selectedNo {
			q.selectedNo = true
			return nil
		}
		return ActionClose{}
	}
	return nil
}

// Draw implements [Dialog].
func (q *Quit) Draw(scr uv.Screen, area uv.Rectangle) *tea.Cursor {
	var (
		baseStyle    = q.com.Styles.Dialog.Quit.Content
		hintStyle    = q.com.Styles.Dialog.Quit.Hint
		warningStyle = q.com.Styles.Dialog.Quit.Warning
	)
	buttonOpts := []common.ButtonOpts{
		{Text: "确认退出", UnderlineIndex: -1, Selected: !q.selectedNo, Padding: 2},
		{Text: "继续使用", UnderlineIndex: -1, Selected: q.selectedNo, Padding: 2},
	}
	if hovered := common.HitButtonIndex(q.compositor, q.hoverX, q.hoverY); hovered >= 0 {
		buttonOpts[hovered].Hovered = true
	}
	buttonViews := make([]string, len(buttonOpts))
	for i, o := range buttonOpts {
		buttonViews[i] = common.Button(q.com.Styles, o)
	}
	buttons := strings.Join(buttonViews, " ")
	buttonsWidth := lipgloss.Width(buttons)
	horizontal := true

	// The two labels are wide in Chinese. When the usual padding would
	// push the row past a narrow terminal, tighten it first, then stack
	// the buttons, so they stay visible and clickable. Two cells stay free
	// so the row never touches the frame.
	frameStyle := q.com.Styles.Dialog.Quit.Frame
	const edgeGap = 2
	maxInner := area.Dx() - frameStyle.GetHorizontalFrameSize() - edgeGap
	// Padding 0 is not an option: common.Button reads it as "use the
	// default". One cell per side is the tightest the row can get.
	if buttonsWidth > maxInner {
		for i := range buttonOpts {
			buttonOpts[i].Padding = 1
			buttonViews[i] = common.Button(q.com.Styles, buttonOpts[i])
		}
		buttons = strings.Join(buttonViews, " ")
		buttonsWidth = lipgloss.Width(buttons)
	}
	if buttonsWidth > maxInner {
		horizontal = false
		buttonsWidth = 0
		for _, v := range buttonViews {
			buttonsWidth = max(buttonsWidth, lipgloss.Width(v))
		}
		// Pad every row to the widest button and left-align it, so the
		// block centers as one and the hit layers can share one x.
		padded := make([]string, len(buttonViews))
		for i, v := range buttonViews {
			padded[i] = lipgloss.NewStyle().Width(buttonsWidth).Render(v)
		}
		buttons = strings.Join(padded, "\n")
	}

	// Quitting cuts off any subagent mid-turn, so say how many are running.
	var warningText string
	if q.runningSubAgents > 0 {
		warningText = fmt.Sprintf("当前仍有 %d 个子智能体正在运行，退出将立即中断其任务。", q.runningSubAgents)
	}

	// render builds the dialog body with its text wrapped to textWidth
	// around the given button row, and returns the index of the content
	// line holding the buttons. Wrapping keeps the lines off the border on
	// a small terminal instead of pushing the dialog and its buttons
	// off-screen, and each wrapped line is centered like the rest of the
	// dialog rather than hanging off the left. The button row is blank
	// while measuring: the buttons are painted as layers on top of it so
	// their bounds double as mouse hit regions. shed drops parts for a
	// short terminal: 1 drops the hints, 2 also the blank rows.
	render := func(textWidth int, buttonRow string, shed int) (string, int) {
		wrap := func(s string) string {
			wrapped := balancedWrap(s, textWidth)
			return lipgloss.NewStyle().Width(lipgloss.Width(wrapped)).Align(lipgloss.Center).Render(wrapped)
		}
		var blank []string
		if shed < 2 {
			blank = []string{""}
		}
		lines := []string{wrap(quitQuestion)}
		if warningText != "" {
			lines = append(append(lines, blank...), warningStyle.Render(wrap(warningText)))
		}
		lines = append(lines, blank...)
		buttonLine := blockHeight(strings.Join(lines, "\n"))
		lines = append(lines, buttonRow)
		if shed < 1 {
			lines = append(lines,
				"",
				hintStyle.Render(wrap(quitHintLineOne)),
				hintStyle.Render(wrap(keyhint.Label(quitHintLineTwo))),
			)
		}
		return baseStyle.Render(lipgloss.JoinVertical(lipgloss.Center, lines...)), buttonLine
	}

	buttonsHeight := 1
	if !horizontal {
		buttonsHeight = len(buttonViews)
	}

	// Wrap inside the frame's padding first. That costs lines; when it
	// makes the dialog taller than the screen, wrap to the border instead.
	// The button row is blanked while measuring so the layers painted on
	// top of it are the only copy.
	blankRow := strings.Repeat(strings.Repeat(" ", buttonsWidth)+"\n", buttonsHeight-1) + strings.Repeat(" ", buttonsWidth)
	// Leave a cell of padding on each side: a line wrapped to the exact
	// inner width would touch the frame and read as clipped.
	textWidth := max(buttonsWidth, area.Dx()-frameStyle.GetHorizontalFrameSize()-baseStyle.GetHorizontalFrameSize()-edgeGap)
	content, buttonLine := render(textWidth, blankRow, 0)
	if lipgloss.Height(content)+frameStyle.GetVerticalFrameSize() > area.Dy() {
		textWidth = max(buttonsWidth, area.Dx()-frameStyle.GetHorizontalBorderSize()-baseStyle.GetHorizontalFrameSize()-edgeGap)
		content, buttonLine = render(textWidth, blankRow, 0)
	}
	// Still too tall without the padding: drop the hints, then the blank
	// rows, before the border is clipped.
	shed := 0
	for shed < 2 && lipgloss.Height(content)+frameStyle.GetVerticalBorderSize() > area.Dy() {
		shed++
		content, buttonLine = render(textWidth, blankRow, shed)
	}

	// Drop whichever padding the measured content leaves no room for.
	if area.Dx()-frameStyle.GetHorizontalBorderSize() < lipgloss.Width(content)+frameStyle.GetHorizontalPadding() {
		frameStyle = frameStyle.PaddingLeft(0).PaddingRight(0)
	}
	if area.Dy()-frameStyle.GetVerticalBorderSize() < lipgloss.Height(content)+frameStyle.GetVerticalPadding() {
		frameStyle = frameStyle.PaddingTop(0).PaddingBottom(0)
	}
	view := frameStyle.Render(content)

	width, height := lipgloss.Size(view)
	width = min(width, area.Dx())
	height = min(height, area.Dy())
	center := common.CenterRect(area, width, height)

	// Offset the content by every frame the two styles add around it.
	contentX := center.Min.X +
		baseStyle.GetMarginLeft() + baseStyle.GetBorderLeftSize() + baseStyle.GetPaddingLeft() +
		frameStyle.GetMarginLeft() + frameStyle.GetBorderLeftSize() + frameStyle.GetPaddingLeft()
	contentY := center.Min.Y +
		baseStyle.GetMarginTop() + baseStyle.GetBorderTopSize() + baseStyle.GetPaddingTop() +
		frameStyle.GetMarginTop() + frameStyle.GetBorderTopSize() + frameStyle.GetPaddingTop()
	// The buttons row is centered within the rendered content, exactly like
	// lipgloss.JoinVertical centers it: the inner width excludes the
	// content frame, and an odd gap rounds the left padding up.
	innerWidth := lipgloss.Width(content) - baseStyle.GetHorizontalFrameSize()
	buttonsX := contentX + (innerWidth-buttonsWidth+1)/2
	buttonsY := contentY + buttonLine

	q.compositor = nil
	buttonsRect := image.Rect(buttonsX, buttonsY, buttonsX+buttonsWidth, buttonsY+buttonsHeight)
	if buttonsRect.In(center) {
		DrawCenter(scr, area, view)
		q.compositor = drawButtons(scr, buttonsX, buttonsY, buttonViews, horizontal)
	} else {
		// The buttons don't fit on screen as layers, so render them inline
		// as part of the content instead: the user always sees them.
		inline, _ := render(textWidth, buttons, shed)
		DrawCenter(scr, area, frameStyle.Render(inline))
	}
	return nil
}

// HandlesHover implements [HoverDialog].
func (*Quit) HandlesHover() bool {
	return true
}

// drawButtons paints the buttons as layers at the given position and returns
// a compositor whose layer bounds serve as mouse hit regions. Stacked
// buttons get one row each.
func drawButtons(scr uv.Screen, x, y int, views []string, horizontal bool) *lipgloss.Compositor {
	layers := make([]*lipgloss.Layer, len(views))
	bx, by := x, y
	for i, v := range views {
		layers[i] = lipgloss.NewLayer(v).X(bx).Y(by).ID(fmt.Sprintf("btn_%d", i))
		if horizontal {
			bx += lipgloss.Width(v) + 1 // one cell between buttons
		} else {
			by++
		}
	}
	compositor := lipgloss.NewCompositor(layers...)
	compositor.Draw(scr, scr.Bounds())
	return compositor
}

// ShortHelp implements [help.KeyMap].
func (q *Quit) ShortHelp() []key.Binding {
	return []key.Binding{
		q.keyMap.LeftRight,
		q.keyMap.EnterSpace,
	}
}

// FullHelp implements [help.KeyMap].
func (q *Quit) FullHelp() [][]key.Binding {
	return [][]key.Binding{
		{q.keyMap.LeftRight, q.keyMap.EnterSpace, q.keyMap.Yes, q.keyMap.No},
		{q.keyMap.Tab, q.keyMap.Close},
	}
}
