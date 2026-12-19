package model

import (
	"testing"

	"github.com/charmbracelet/crush/internal/agent/tools"
	"github.com/charmbracelet/crush/internal/config"
	"github.com/charmbracelet/crush/internal/permission"
	"github.com/charmbracelet/crush/internal/ui/dialog"
	"github.com/stretchr/testify/require"
)

func TestAllowAlwaysTarget(t *testing.T) {
	t.Parallel()

	key, entry := allowAlwaysTarget(permission.PermissionRequest{
		ToolName:    tools.BashToolName,
		Action:      "execute",
		GrantKey:    "go build",
		Path:        "/tmp",
		Description: "Execute command: go build",
	})
	require.Equal(t, "permissions.safe_commands", key)
	require.Equal(t, "go build", entry)

	key, entry = allowAlwaysTarget(permission.PermissionRequest{
		ToolName: tools.EditToolName,
		Action:   "write",
		Path:     "/tmp/a.go",
	})
	require.Equal(t, "permissions.allowed_tools", key)
	require.Equal(t, tools.EditToolName+":write", entry)

	key, entry = allowAlwaysTarget(permission.PermissionRequest{ToolName: "view"})
	require.Equal(t, "permissions.allowed_tools", key)
	require.Equal(t, "view", entry)
}

func TestPermissionsAllowlistEntriesBuild(t *testing.T) {
	t.Parallel()

	u, _ := newSlashTestUI(t, "sess-1")
	cfg := u.com.Workspace.Config()
	cfg.Permissions = &config.Permissions{
		AllowedTools: []string{"view", "edit:write", " "},
		SafeCommands: []string{"go build"},
	}
	entries := u.permissionsAllowlistEntries()
	require.Len(t, entries, 3)
	require.Equal(t, dialog.AllowlistEntry{Kind: dialog.AllowlistKindTool, Value: "view"}, entries[0])
	require.Equal(t, dialog.AllowlistEntry{Kind: dialog.AllowlistKindTool, Value: "edit:write"}, entries[1])
	require.Equal(t, dialog.AllowlistEntry{Kind: dialog.AllowlistKindSafeCommand, Value: "go build"}, entries[2])
}
