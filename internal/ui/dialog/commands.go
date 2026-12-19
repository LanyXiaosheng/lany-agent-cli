package dialog

import (
	"os"
	"strings"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/spinner"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/crush/internal/commands"
	"github.com/charmbracelet/crush/internal/compaction"
	"github.com/charmbracelet/crush/internal/config"
	"github.com/charmbracelet/crush/internal/ui/common"
	"github.com/charmbracelet/crush/internal/ui/list"
	"github.com/charmbracelet/crush/internal/ui/styles"
	uv "github.com/charmbracelet/ultraviolet"
)

// commandInfoMaxPercent is the most of a row shortcuts may take before they are hidden; less than timestamps get.
const commandInfoMaxPercent = 25

// CommandsID is the identifier for the commands dialog.
const CommandsID = "commands"

// CommandType represents the type of commands being displayed.
type CommandType uint

// String returns the string representation of the CommandType.
func (c CommandType) String() string { return []string{"系统", "用户", "MCP"}[c] }

const (
	sidebarCompactModeBreakpoint = 120
)

const (
	SystemCommands CommandType = iota
	UserCommands
	MCPPrompts
)

// Commands represents a dialog that shows available commands.
type dockerMCPAvailabilityCheckedMsg struct {
	available bool
}

type Commands struct {
	com    *common.Common
	keyMap struct {
		Select,
		UpDown,
		Next,
		Previous,
		Tab,
		ShiftTab,
		Close key.Binding
	}

	sessionID  string
	hasSession bool
	hasTodos   bool
	hasQueue   bool
	// transparent is whether the background color is off on screen,
	// which a host theme can make differ from the config.
	transparent bool
	// hasCheckpoint gates the undo entry: a session with no checkpoint has
	// nothing to bring back.
	hasCheckpoint bool
	// pendingPreview is a staged checkpoint awaiting the user's answer.
	pendingPreview *compaction.Preview
	selected       CommandType

	spinner spinner.Model
	loading bool

	help  help.Model
	input textinput.Model
	list  *list.FilterableList

	windowWidth int

	customCommands []commands.CustomCommand
	mcpPrompts     []commands.MCPPrompt

	dockerMCPAvailable     *bool
	dockerMCPCheckInFlight bool
}

var _ Dialog = (*Commands)(nil)

// NewCommands creates a new commands dialog. transparent is whether the
// background color is currently off on screen.
func NewCommands(com *common.Common, sessionID string, hasSession, hasTodos, hasQueue, transparent bool, customCommands []commands.CustomCommand, mcpPrompts []commands.MCPPrompt) (*Commands, error) {
	c := &Commands{
		com:            com,
		selected:       SystemCommands,
		sessionID:      sessionID,
		hasSession:     hasSession,
		hasTodos:       hasTodos,
		hasQueue:       hasQueue,
		transparent:    transparent,
		customCommands: customCommands,
		mcpPrompts:     mcpPrompts,
	}

	help := help.New()
	help.Styles = com.Styles.DialogHelpStyles()

	c.help = help

	c.list = list.NewFilterableList()
	c.list.Focus()
	c.list.SetSelected(0)

	c.input = textinput.New()
	c.input.SetVirtualCursor(false)
	c.input.Placeholder = "输入关键词筛选命令…"
	c.input.SetStyles(com.Styles.TextInput)
	c.input.Focus()

	c.keyMap.Select = key.NewBinding(
		key.WithKeys("enter", "ctrl+y"),
		key.WithHelp("enter", "确认"),
	)
	c.keyMap.UpDown = upDownKey("选择")
	c.keyMap.Next = key.NewBinding(
		key.WithKeys("down"),
		key.WithHelp("↓", "下一项"),
	)
	c.keyMap.Previous = key.NewBinding(
		key.WithKeys("up", "ctrl+p"),
		key.WithHelp("↑", "上一项"),
	)
	c.keyMap.Tab = key.NewBinding(
		key.WithKeys("tab"),
		key.WithHelp("tab", "切换分组"),
	)
	c.keyMap.ShiftTab = key.NewBinding(
		key.WithKeys("shift+tab"),
		key.WithHelp("shift+tab", "上一分组"),
	)
	c.keyMap.Close = CloseKey
	c.syncTabKeys()

	if available, known := config.DockerMCPAvailabilityCached(); known {
		c.dockerMCPAvailable = &available
	}

	// Set initial commands
	c.setCommandItems(c.selected)

	s := spinner.New()
	s.Spinner = spinner.Dot
	s.Style = com.Styles.Dialog.Spinner
	c.spinner = s

	return c, nil
}

// ID implements Dialog.
func (c *Commands) ID() string {
	return CommandsID
}

// HandleMsg implements [Dialog].
func (c *Commands) HandleMsg(msg tea.Msg) Action {
	switch msg := msg.(type) {
	case dockerMCPAvailabilityCheckedMsg:
		c.dockerMCPAvailable = &msg.available
		c.dockerMCPCheckInFlight = false
		if c.selected == SystemCommands {
			c.rebuildCommandItems()
		}
		return nil
	case spinner.TickMsg:
		if c.loading {
			var cmd tea.Cmd
			c.spinner, cmd = c.spinner.Update(msg)
			return ActionCmd{Cmd: cmd}
		}
	case tea.KeyPressMsg:
		switch {
		case key.Matches(msg, c.keyMap.Close):
			return ActionClose{}
		case key.Matches(msg, c.keyMap.Previous):
			c.list.Focus()
			if c.list.IsSelectedFirst() {
				c.list.SelectLast()
			} else {
				c.list.SelectPrev()
			}
			c.list.ScrollToSelected()
		case key.Matches(msg, c.keyMap.Next):
			c.list.Focus()
			if c.list.IsSelectedLast() {
				c.list.SelectFirst()
			} else {
				c.list.SelectNext()
			}
			c.list.ScrollToSelected()
		case key.Matches(msg, c.keyMap.Select):
			if selectedItem := c.list.SelectedItem(); selectedItem != nil {
				if item, ok := selectedItem.(*CommandItem); ok && item != nil {
					return item.Action()
				}
			}
		case key.Matches(msg, c.keyMap.Tab):
			c.selected = c.nextCommandType()
			c.setCommandItems(c.selected)
		case key.Matches(msg, c.keyMap.ShiftTab):
			c.selected = c.previousCommandType()
			c.setCommandItems(c.selected)
		default:
			var cmd tea.Cmd
			for _, item := range c.list.FilteredItems() {
				if item, ok := item.(*CommandItem); ok && item != nil {
					if msg.String() == item.Shortcut() {
						return item.Action()
					}
				}
			}
			prevValue := c.input.Value()
			c.input, cmd = c.input.Update(msg)
			value := c.input.Value()
			if value != prevValue {
				c.list.SetFilter(value)
				c.list.ScrollToTop()
				c.list.SetSelected(0)
			}
			return ActionCmd{cmd}
		}
	}
	return nil
}

func checkDockerMCPAvailabilityCmd() tea.Cmd {
	return func() tea.Msg {
		return dockerMCPAvailabilityCheckedMsg{available: config.RefreshDockerMCPAvailability()}
	}
}

func (c *Commands) InitialCmd() tea.Cmd {
	if c.dockerMCPAvailable != nil || c.dockerMCPCheckInFlight {
		return nil
	}
	c.dockerMCPCheckInFlight = true
	return checkDockerMCPAvailabilityCmd()
}

// Cursor returns the cursor position relative to the dialog.
func (c *Commands) Cursor() *tea.Cursor {
	return InputCursor(c.com.Styles, c.input.Cursor())
}

// commandsRadioView generates the command type selector radio buttons.
func commandsRadioView(sty *styles.Styles, selected CommandType, hasUserCmds bool, hasMCPPrompts bool) string {
	if !hasUserCmds && !hasMCPPrompts {
		return ""
	}

	selectedFn := func(t CommandType) string {
		if t == selected {
			return sty.Radio.On.Padding(0, 1).Render() + sty.Radio.Label.Render(t.String())
		}
		return sty.Radio.Off.Padding(0, 1).Render() + sty.Radio.Label.Render(t.String())
	}

	parts := []string{
		selectedFn(SystemCommands),
	}

	if hasUserCmds {
		parts = append(parts, selectedFn(UserCommands))
	}
	if hasMCPPrompts {
		parts = append(parts, selectedFn(MCPPrompts))
	}

	return strings.Join(parts, " ")
}

// Draw implements [Dialog].
func (c *Commands) Draw(scr uv.Screen, area uv.Rectangle) *tea.Cursor {
	t := c.com.Styles
	if area.Dx() != c.windowWidth && c.selected == SystemCommands {
		c.windowWidth = area.Dx()
		// Some items depend on the window width (e.g. toggle sidebar).
		c.rebuildCommandItems()
	}

	f := newPickerFrame(t, area, defaultDialogMaxWidth, defaultDialogHeight, &c.input, &c.help, c)
	f.Title = "命令面板"
	f.TitleInfo = commandsRadioView(t, c.selected, len(c.customCommands) > 0, len(c.mcpPrompts) > 0)
	if c.loading {
		f.Help = t.Dialog.HelpView.Width(f.innerWidth).Render(c.spinner.View() + " 正在生成提示词…")
	}
	f.addInput()
	f.addList(c.list, len(c.list.FilteredItems()) == 0, emptyNoMatches, func(listWidth int) {
		applyInfoColumnVisibility(c.list.FilteredItems(), listWidth, commandInfoMaxPercent)
	})
	view := f.Render()

	cur := c.Cursor()
	DrawCenterCursor(scr, area, view, cur)
	return cur
}

// ShortHelp implements [help.KeyMap].
func (c *Commands) ShortHelp() []key.Binding {
	return dialogHelp(c.keyMap.Select, c.keyMap.Close, c.keyMap.UpDown, c.keyMap.Tab)
}

// hasCommandTypes reports whether there is more than one list of commands
// to switch between.
func (c *Commands) hasCommandTypes() bool {
	return len(c.customCommands) > 0 || len(c.mcpPrompts) > 0
}

// syncTabKeys enables tab switching only when there are user commands or MCP prompts.
func (c *Commands) syncTabKeys() {
	c.keyMap.Tab.SetEnabled(c.hasCommandTypes())
	c.keyMap.ShiftTab.SetEnabled(c.hasCommandTypes())
}

// FullHelp implements [help.KeyMap].
func (c *Commands) FullHelp() [][]key.Binding {
	return [][]key.Binding{
		{c.keyMap.Select, c.keyMap.Next, c.keyMap.Previous, c.keyMap.Tab},
		{c.keyMap.Close},
	}
}

// nextCommandType returns the next command type in the cycle.
func (c *Commands) nextCommandType() CommandType {
	switch c.selected {
	case SystemCommands:
		if len(c.customCommands) > 0 {
			return UserCommands
		}
		if len(c.mcpPrompts) > 0 {
			return MCPPrompts
		}
		fallthrough
	case UserCommands:
		if len(c.mcpPrompts) > 0 {
			return MCPPrompts
		}
		fallthrough
	case MCPPrompts:
		return SystemCommands
	default:
		return SystemCommands
	}
}

// previousCommandType returns the previous command type in the cycle.
func (c *Commands) previousCommandType() CommandType {
	switch c.selected {
	case SystemCommands:
		if len(c.mcpPrompts) > 0 {
			return MCPPrompts
		}
		if len(c.customCommands) > 0 {
			return UserCommands
		}
		return SystemCommands
	case UserCommands:
		return SystemCommands
	case MCPPrompts:
		if len(c.customCommands) > 0 {
			return UserCommands
		}
		return SystemCommands
	default:
		return SystemCommands
	}
}

// setCommandItems sets the command items based on the specified command type.
func (c *Commands) setCommandItems(commandType CommandType) {
	c.selected = commandType

	commandItems := []list.FilterableItem{}
	switch c.selected {
	case SystemCommands:
		for _, cmd := range c.defaultCommands() {
			commandItems = append(commandItems, cmd)
		}
	case UserCommands:
		for _, cmd := range c.customCommands {
			var action Action
			if cmd.Skill != nil {
				action = ActionInsertSkill{Name: cmd.Skill.Name}
			} else {
				action = ActionRunCustomCommand{
					Content:   cmd.Content,
					Arguments: cmd.Arguments,
				}
			}
			item := NewCommandItem(c.com.Styles, "custom_"+cmd.ID, cmd.Name, "", action)
			description := cmd.Description
			if cmd.Skill != nil {
				description = cmd.Skill.Description
			} else if cmd.ArgumentHint != "" {
				if description != "" {
					description += " · " + cmd.ArgumentHint
				} else {
					description = cmd.ArgumentHint
				}
			}
			if description != "" {
				item = item.WithDescription(description)
			}
			commandItems = append(commandItems, item)
		}
	case MCPPrompts:
		for _, cmd := range c.mcpPrompts {
			action := ActionRunMCPPrompt{
				Title:       cmd.Title,
				Description: cmd.Description,
				PromptID:    cmd.PromptID,
				ClientID:    cmd.ClientID,
				Arguments:   cmd.Arguments,
			}
			commandItems = append(commandItems, NewCommandItem(c.com.Styles, "mcp_"+cmd.ID, cmd.PromptID, "", action))
		}
	}

	c.list.SetItems(commandItems...)
	c.list.SetFilter("")
	c.list.ScrollToTop()
	c.list.SetSelected(0)
	c.input.SetValue("")
}

// rebuildCommandItems refreshes the current list's items (some depend on
// the window width or on background checks) while keeping the typed filter
// and the selected command, so the rebuild is invisible to the user.
func (c *Commands) rebuildCommandItems() {
	var prevID string
	if item, ok := c.list.SelectedItem().(*CommandItem); ok && item != nil {
		prevID = item.id
	}
	filter := c.input.Value()
	c.setCommandItems(c.selected)
	if filter != "" {
		c.input.SetValue(filter)
		c.list.SetFilter(filter)
	}
	if prevID != "" {
		for i, it := range c.list.FilteredItems() {
			if ci, ok := it.(*CommandItem); ok && ci != nil && ci.id == prevID {
				c.list.SetSelected(i)
				c.list.ScrollToSelected()
				break
			}
		}
	}
}

// defaultCommands returns the list of default system commands.
func (c *Commands) defaultCommands() []*CommandItem {
	commands := []*CommandItem{
		NewCommandItem(c.com.Styles, "new_session", "新建会话", "ctrl+n", ActionNewSession{}).WithAliases("clear", "new"),
		NewCommandItem(c.com.Styles, "switch_session", "切换会话", "ctrl+s", ActionOpenDialog{SessionsID}).WithAliases("sessions"),
		NewCommandItem(c.com.Styles, "switch_model", "切换模型", "ctrl+l", ActionOpenDialog{ModelsID}).WithAliases("model", "models"),
	}

	// Only show compact command if there's an active session
	if c.hasSession {
		commands = append(commands, NewCommandItem(
			c.com.Styles, "compact", "压缩会话上下文", "",
			ActionSummarize{
				SessionID: c.sessionID,
				Arguments: compactArguments(),
			},
		).WithAliases("compact", "summarize", "compress"))
	}
	// Preview is offered next to the fast path rather than replacing it:
	// sometimes a checkpoint should just happen.
	if c.hasSession && c.pendingPreview == nil {
		commands = append(commands, NewCommandItem(
			c.com.Styles, "compact-preview", "压缩上下文（先预览）", "",
			ActionPreviewSummarize{
				SessionID: c.sessionID,
				Arguments: compactArguments(),
			},
		).WithAliases("compact-preview"))
	}
	if c.pendingPreview != nil {
		commands = append(commands, NewCommandItem(
			c.com.Styles, "keep-checkpoint", "保留检查点", "",
			ActionAcceptPreview{
				SessionID: c.sessionID,
				Preview:   *c.pendingPreview,
			},
		))
		commands = append(commands, NewCommandItem(
			c.com.Styles, "discard-checkpoint", "放弃检查点", "",
			ActionDiscardPreview{
				SessionID:    c.sessionID,
				CheckpointID: c.pendingPreview.CheckpointID,
			},
		))
	}
	// Compaction never deletes what it replaced, so the way back is offered
	// whenever a checkpoint exists rather than only just after one.
	if c.hasSession && c.hasCheckpoint {
		commands = append(commands, NewCommandItem(
			c.com.Styles, "restore", "恢复检查点", "",
			ActionRestoreSummarize{
				SessionID: c.sessionID,
			},
		).WithAliases("restore", "uncompact", "undo"))
	}

	// Add reasoning toggle for models that support it
	cfg := c.com.Config()
	if agentCfg, ok := cfg.Agents[config.AgentCoder]; ok {
		providerCfg := cfg.GetProviderForModel(agentCfg.Model)
		model := cfg.GetModelByType(agentCfg.Model)
		if providerCfg != nil && model != nil && model.CanReason() {
			selectedModel := cfg.Models[agentCfg.Model]
			effortLevels := model.ReasoningEffortLevels()

			// Anthropic models: thinking toggle
			if len(effortLevels) == 0 {
				status := "开启"
				if selectedModel.Think {
					status = "关闭"
				}
				commands = append(commands, NewCommandItem(c.com.Styles, "toggle_thinking", status+"深度思考模式", "", ActionToggleThinking{}).WithAliases("thinking"))
			}

			// OpenAI models: reasoning effort dialog
			if len(effortLevels) > 0 {
				commands = append(commands, NewCommandItem(c.com.Styles, "select_reasoning_effort", "选择推理强度", "", ActionOpenDialog{
					DialogID: ReasoningID,
				}).WithAliases("reasoning"))
			}
		}
	}
	// Only show toggle compact mode command if window width is larger than compact breakpoint (120)
	if c.windowWidth >= sidebarCompactModeBreakpoint && c.hasSession {
		commands = append(commands, NewCommandItem(c.com.Styles, "toggle_sidebar", "显示/隐藏侧边栏", "ctrl+b", ActionToggleCompactMode{}).WithAliases("sidebar"))
	}
	if c.hasSession {
		cfgPrime := c.com.Config()
		agentCfg := cfgPrime.Agents[config.AgentCoder]
		model := cfgPrime.GetModelByType(agentCfg.Model)
		if model != nil && model.Capabilities.Vision {
			commands = append(commands, NewCommandItem(c.com.Styles, "file_picker", "打开文件选择器", "ctrl+f", ActionOpenDialog{
				DialogID: FilePickerID,
			}).WithAliases("files"))
		}
	}

	// Add external editor command if $EDITOR is available.
	//
	// TODO: Use [tea.EnvMsg] to get environment variable instead of os.Getenv;
	// because os.Getenv does IO is breaks the TEA paradigm and is generally an
	// antipattern.
	if os.Getenv("EDITOR") != "" {
		commands = append(commands, NewCommandItem(c.com.Styles, "open_external_editor", "在外部编辑器中打开", "ctrl+o", ActionExternalEditor{}).WithAliases("editor"))
	}

	// Add Docker MCP command if available and not already enabled.
	if !cfg.IsDockerMCPEnabled() && c.dockerMCPAvailable != nil && *c.dockerMCPAvailable {
		commands = append(commands, NewCommandItem(c.com.Styles, "enable_docker_mcp", "启用 Docker MCP 目录", "", ActionEnableDockerMCP{}))
	}

	// Add disable Docker MCP command if it's currently enabled
	if cfg.IsDockerMCPEnabled() {
		commands = append(commands, NewCommandItem(c.com.Styles, "disable_docker_mcp", "禁用 Docker MCP 目录", "", ActionDisableDockerMCP{}))
	}

	// Toggle MCP servers for this repository when any are configured.
	if len(cfg.MCP) > 0 {
		commands = append(commands, NewCommandItem(c.com.Styles, "toggle_mcps", "管理 MCP 服务", "", ActionOpenDialog{
			DialogID: MCPTogglesID,
		}).WithAliases("mcp", "mcps"))
	}

	// Toggle skills for this repository when any are configured.
	if len(cfg.Options.SkillsPaths) > 0 {
		commands = append(commands, NewCommandItem(c.com.Styles, "toggle_skills", "管理 Skills", "", ActionOpenDialog{
			DialogID: SkillsTogglesID,
		}).WithAliases("skills"))
	}

	if c.hasTodos || c.hasQueue {
		var label string
		switch {
		case c.hasTodos && c.hasQueue:
			label = "显示/隐藏待办与队列"
		case c.hasQueue:
			label = "显示/隐藏消息队列"
		default:
			label = "显示/隐藏待办清单"
		}
		commands = append(commands, NewCommandItem(c.com.Styles, "toggle_pills", label, "ctrl+t", ActionTogglePills{}).WithAliases("todos", "queue"))
	}

	commands = append(commands, NewCommandItem(c.com.Styles, "terminals", "后台终端", "", ActionOpenDialog{DialogID: TerminalsID}).WithAliases("terminals"))

	// Add a command for selecting notification style via picker dialog.
	notificationLabel := "通知方式"
	commands = append(commands, NewCommandItem(c.com.Styles, "select_notifications", notificationLabel, "", ActionOpenDialog{DialogID: NotificationsID}).WithAliases("notifications"))

	commands = append(
		commands,
		NewCommandItem(c.com.Styles, "switch_mode", "切换工作模式", "alt+m", ActionOpenDialog{DialogID: ModeMenuID}).WithAliases("mode"),
		NewCommandItem(c.com.Styles, "toggle_yolo", "切换 YOLO 模式", "ctrl+y", ActionToggleYoloMode{}).WithAliases("yolo"),
		NewCommandItem(c.com.Styles, "toggle_sysadmin", "切换超管模式", "", ActionToggleSysadminMode{}).WithAliases("sysadmin"),
		NewCommandItem(c.com.Styles, "toggle_help", "展开/收起快捷键帮助", "ctrl+g", ActionToggleHelp{}).WithAliases("help"),
		NewCommandItem(c.com.Styles, "init", "初始化项目上下文", "", ActionInitializeProject{}).WithAliases("init"),
	)

	// Add transparent background toggle. The label follows what is on
	// screen, which the toggle flips.
	transparentLabel := "开启透明背景（继承终端）"
	if c.transparent {
		transparentLabel = "关闭透明背景（使用主题底色）"
	}
	commands = append(commands, NewCommandItem(c.com.Styles, "toggle_transparent", transparentLabel, "", ActionToggleTransparentBackground{}).WithAliases("transparent", "background"))

	commands = append(commands, NewCommandItem(c.com.Styles, "switch_theme", "切换主题配色", "", ActionOpenDialog{ThemeID}).WithAliases("theme", "themes"))

	// Auto theme toggle. The label follows the config value the toggle flips.
	followLabel := "开启主题跟随终端明暗"
	if cfg != nil && cfg.Options != nil && cfg.Options.TUI.FollowsTerminalTheme() {
		followLabel = "关闭主题跟随终端明暗"
	}
	commands = append(commands, NewCommandItem(c.com.Styles, "toggle_follow_terminal_theme", followLabel, "", ActionToggleFollowTerminalTheme{}).WithAliases("auto-theme", "follow-theme"))

	// Add mouse support toggle.
	mouseLabel := "关闭鼠标交互"
	if cfg != nil && cfg.Options != nil && cfg.Options.TUI.Mouse != nil && !*cfg.Options.TUI.Mouse {
		mouseLabel = "开启鼠标交互"
	}
	commands = append(commands, NewCommandItem(c.com.Styles, "toggle_mouse", mouseLabel, "", ActionToggleMouseSupport{}).WithAliases("mouse"))

	// Add Channels command — opens the channels management dialog.
	commands = append(commands, NewCommandItem(c.com.Styles, "channels", "频道管理", "", ActionOpenDialog{DialogID: ChannelsID}).WithAliases("channels"))

	commands = append(
		commands,
		NewCommandItem(c.com.Styles, "quit", "退出 Lany", "ctrl+c", tea.QuitMsg{}).WithAliases("quit", "exit"),
	)

	return commands
}

// SetCustomCommands sets the custom commands and refreshes the view if user commands are currently displayed.
func (c *Commands) SetCustomCommands(customCommands []commands.CustomCommand) {
	c.customCommands = customCommands
	c.syncTabKeys()
	if c.selected == UserCommands {
		c.setCommandItems(c.selected)
	}
}

// SetMCPPrompts sets the MCP prompts and refreshes the view if MCP prompts are currently displayed.
func (c *Commands) SetMCPPrompts(mcpPrompts []commands.MCPPrompt) {
	c.mcpPrompts = mcpPrompts
	c.syncTabKeys()
	if c.selected == MCPPrompts {
		c.setCommandItems(c.selected)
	}
}

// StartLoading implements [LoadingDialog].
func (c *Commands) StartLoading() tea.Cmd {
	if c.loading {
		return nil
	}
	c.loading = true
	return c.spinner.Tick
}

// StopLoading implements [LoadingDialog].
func (c *Commands) StopLoading() {
	c.loading = false
}

// compactArguments describes what the compact dialog collects before it
// compacts. It is a package-level function because defaultCommands shadows the
// commands package with its own local slice of items.
// SetHasCheckpoint records whether the current session has a checkpoint to
// undo. The palette is built before any command runs, so the entry appears only
// when there is something behind it to restore.
// SetPendingPreview shows or hides the accept and discard entries. Passing nil
// means nothing is staged, which is the normal state and the safe default.
func (c *Commands) SetPendingPreview(preview *compaction.Preview) {
	c.pendingPreview = preview
}

func (c *Commands) SetHasCheckpoint(has bool) {
	c.hasCheckpoint = has
}

func compactArguments() []commands.Argument {
	return []commands.Argument{{
		ID:          CompactInstructionsArg,
		Title:       "压缩说明",
		Description: `例如：“保留失败测试与报错上下文”`,
	}}
}
