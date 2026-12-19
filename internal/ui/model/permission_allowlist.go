package model

import (
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/crush/internal/agent/tools"
	"github.com/charmbracelet/crush/internal/config"
	"github.com/charmbracelet/crush/internal/permission"
	"github.com/charmbracelet/crush/internal/ui/dialog"
	"github.com/charmbracelet/crush/internal/ui/util"
)

// allowAlwaysTarget returns the global config key and the entry that make
// a request permanently pre-approved.
//
// Shell commands go to permissions.safe_commands as the exact command
// line: allowing every bash call would approve commands the user never
// saw. Every other tool goes to permissions.allowed_tools as
// "tool:action", which is the same form the permission service matches.
func allowAlwaysTarget(perm permission.PermissionRequest) (key, entry string) {
	if perm.ToolName == tools.BashToolName {
		command := strings.TrimSpace(perm.GrantKey)
		if command == "" {
			command = strings.TrimSpace(perm.Description)
		}
		if command != "" {
			return "permissions.safe_commands", command
		}
	}
	entry = perm.ToolName
	if perm.Action != "" {
		entry += ":" + perm.Action
	}
	return "permissions.allowed_tools", entry
}

// allowPermissionAlways appends the request's entry to the global config
// allowlist so later matching calls skip the prompt.
func (m *UI) allowPermissionAlways(perm permission.PermissionRequest) tea.Cmd {
	ws := m.com.Workspace
	if ws == nil {
		return util.ReportError(fmt.Errorf("workspace not initialized"))
	}
	key, entry := allowAlwaysTarget(perm)
	cfg := m.com.Config()
	var current []string
	if cfg != nil && cfg.Permissions != nil {
		switch key {
		case "permissions.safe_commands":
			current = cfg.Permissions.SafeCommands
		default:
			current = cfg.Permissions.AllowedTools
		}
	}
	if slices.Contains(current, entry) {
		return util.ReportInfo("已在白名单中：" + entry)
	}
	updated := append(slices.Clone(current), entry)
	if err := ws.SetConfigField(config.ScopeGlobal, key, updated); err != nil {
		return util.ReportError(err)
	}
	m.refreshPermissionsAllowlistDialog()
	return util.ReportInfo("已加入白名单：" + entry)
}

// permissionsAllowlistEntries collects the configured allowlist entries
// for the /permissions dialog.
func (m *UI) permissionsAllowlistEntries() []dialog.AllowlistEntry {
	cfg := m.com.Config()
	if cfg == nil || cfg.Permissions == nil {
		return nil
	}
	entries := make([]dialog.AllowlistEntry, 0, len(cfg.Permissions.AllowedTools)+len(cfg.Permissions.SafeCommands))
	for _, tool := range cfg.Permissions.AllowedTools {
		if strings.TrimSpace(tool) == "" {
			continue
		}
		entries = append(entries, dialog.AllowlistEntry{Kind: dialog.AllowlistKindTool, Value: tool})
	}
	for _, command := range cfg.Permissions.SafeCommands {
		if strings.TrimSpace(command) == "" {
			continue
		}
		entries = append(entries, dialog.AllowlistEntry{Kind: dialog.AllowlistKindSafeCommand, Value: command})
	}
	return entries
}

// runSlashPermissions opens the allowlist management dialog.
func (m *UI) runSlashPermissions(string) tea.Cmd {
	entries := m.permissionsAllowlistEntries()
	if existing, ok := m.dialog.Dialog(dialog.PermissionsAllowlistID).(*dialog.PermissionsAllowlist); ok {
		existing.SetEntries(entries)
		m.dialog.BringToFront(dialog.PermissionsAllowlistID)
		return nil
	}
	m.dialog.OpenDialog(dialog.NewPermissionsAllowlist(m.com, entries))
	return nil
}

// refreshPermissionsAllowlistDialog keeps an open allowlist dialog current
// after a config write.
func (m *UI) refreshPermissionsAllowlistDialog() {
	if d, ok := m.dialog.Dialog(dialog.PermissionsAllowlistID).(*dialog.PermissionsAllowlist); ok {
		d.SetEntries(m.permissionsAllowlistEntries())
	}
}

// removeAllowlistEntry deletes one entry from the global config list.
func (m *UI) removeAllowlistEntry(kind dialog.AllowlistKind, value string) tea.Cmd {
	ws := m.com.Workspace
	if ws == nil {
		return util.ReportError(fmt.Errorf("workspace not initialized"))
	}
	cfg := m.com.Config()
	if cfg == nil || cfg.Permissions == nil {
		return nil
	}
	key := "permissions.allowed_tools"
	current := cfg.Permissions.AllowedTools
	if kind == dialog.AllowlistKindSafeCommand {
		key = "permissions.safe_commands"
		current = cfg.Permissions.SafeCommands
	}
	var updated []string
	for _, item := range current {
		if item != value {
			updated = append(updated, item)
		}
	}
	if len(updated) == len(current) {
		return nil
	}
	var err error
	if len(updated) == 0 {
		err = ws.RemoveConfigField(config.ScopeGlobal, key)
	} else {
		err = ws.SetConfigField(config.ScopeGlobal, key, updated)
	}
	if err != nil {
		return util.ReportError(err)
	}
	m.refreshPermissionsAllowlistDialog()
	return util.ReportInfo("已从白名单移除：" + value)
}
