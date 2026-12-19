package agent

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/charmbracelet/crush/internal/config"
	"github.com/charmbracelet/crush/internal/permission"
	"github.com/charmbracelet/crush/internal/skills"
	"github.com/stretchr/testify/require"
)

// permissionCheck asks a real permission service with a short deadline so
// an ungranted request fails fast instead of blocking on a prompt.
func (c *coordinator) permissionCheck(ctx context.Context, toolName, action string) (bool, error) {
	svc := permission.NewPermissionService("/tmp", nil, nil)
	shortCtx, cancel := context.WithTimeout(ctx, 50*time.Millisecond)
	defer cancel()
	return svc.Request(shortCtx, permission.CreatePermissionRequest{
		SessionID: "test-session",
		ToolName:  toolName,
		Action:    action,
		Path:      "/tmp",
	})
}

func TestActiveSkillsPromptKey(t *testing.T) {
	t.Parallel()

	require.Equal(t, "", activeSkillsPromptKey(nil))

	base := []*skills.Skill{
		{Name: "alpha", Description: "first", SkillFilePath: "/skills/alpha/SKILL.md"},
		{Name: "hidden", Description: "hidden", SkillFilePath: "/skills/hidden/SKILL.md", DisableModelInvocation: true},
	}
	mgr := skills.NewManager(base, base, nil)
	key := activeSkillsPromptKey(mgr)
	require.NotEmpty(t, key)

	// Model-invocable metadata changes must change the prompt key.
	edited := []*skills.Skill{
		{Name: "alpha", Description: "second", SkillFilePath: "/skills/alpha/SKILL.md"},
	}
	mgrEdited := skills.NewManager(edited, edited, nil)
	require.NotEqual(t, key, activeSkillsPromptKey(mgrEdited))

	// Toggling a skill off changes the key via the active set.
	mgr.SetDisabled([]string{"alpha"})
	require.NotEqual(t, key, activeSkillsPromptKey(mgr))
}

func TestApplyPromptSkillAllowedTools(t *testing.T) {
	t.Parallel()

	skill := &skills.Skill{
		Name:          "deploy",
		Description:   "Deploy.",
		SkillFilePath: "/skills/deploy/SKILL.md",
		AllowedTools:  []string{"bash:execute"},
	}
	mgr := skills.NewManager([]*skills.Skill{skill}, []*skills.Skill{skill}, nil)
	tracker := mgr.NewTracker()
	c := &coordinator{skillsMgr: mgr, skillTracker: tracker}

	prompt := skill.FormatInvocation("staging")
	ctx := c.applyPromptSkill(t.Context(), prompt)
	require.True(t, tracker.IsLoaded("deploy"))

	// The returned context pre-approves the skill's tools for this turn.
	allowed, err := c.permissionCheck(ctx, "bash", "execute")
	require.NoError(t, err)
	require.True(t, allowed)

	// A plain prompt neither marks anything loaded nor grants tools.
	plainCtx := c.applyPromptSkill(t.Context(), "just a message")
	allowed, err = c.permissionCheck(plainCtx, "bash", "execute")
	require.Error(t, err)
	require.False(t, allowed)
}

func TestExpandSlashPromptSkill(t *testing.T) {
	t.Parallel()

	skill := &skills.Skill{
		Name:          "demo",
		Description:   "Demo skill.",
		SkillFilePath: "/skills/demo/SKILL.md",
		Instructions:  "Do $ARGUMENTS.",
		UserInvocable: true,
	}
	mgr := skills.NewManager([]*skills.Skill{skill}, []*skills.Skill{skill}, nil)
	c := &coordinator{skillsMgr: mgr}

	expanded := c.expandSlashPrompt("/demo build it")
	require.Contains(t, expanded, "<loaded_skill>")
	require.Contains(t, expanded, "Do build it.")
	require.Equal(t, "plain text", c.expandSlashPrompt("plain text"))
	require.Equal(t, "/unknown args", c.expandSlashPrompt("/unknown args"))
}

func TestExpandSlashPromptCustomCommand(t *testing.T) {
	isolated := t.TempDir()
	t.Setenv("HOME", isolated)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(isolated, ".config"))
	t.Setenv("LANY_CLEAN", "")
	t.Setenv("CRUSH_CLEAN", "")

	cmdDir := filepath.Join(isolated, ".config", "lany", "commands")
	require.NoError(t, os.MkdirAll(cmdDir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(cmdDir, "hello.md"), []byte("---\ndescription: Say hi\n---\nHello $ARGUMENTS"), 0o644))

	workDir := t.TempDir()
	store, err := config.Load(t.Context(), workDir, t.TempDir(), false)
	require.NoError(t, err)
	c := &coordinator{cfg: store}

	require.Equal(t, "Hello world", c.expandSlashPrompt("/hello world"))
	require.Equal(t, "/missing x", c.expandSlashPrompt("/missing x"))
}

func TestSkillOverrideOptionsUseManagerCatalog(t *testing.T) {
	skill := &skills.Skill{
		Name:          "managed-only",
		Description:   "Managed skill.",
		SkillFilePath: "/live/managed-only/SKILL.md",
	}
	// The manager is installed before buildAgent so the goroutines it
	// starts see a stable value.
	coord := newGateTestCoordinatorWithSkills(t, false,
		skills.NewManager([]*skills.Skill{skill}, []*skills.Skill{skill}, nil))

	pr, err := coord.newPrompt("coder", coord.skillOverrideOptions()...)
	require.NoError(t, err)
	out, err := pr.Build(t.Context(), "test", "test", coord.cfg)
	require.NoError(t, err)
	require.Contains(t, out, "managed-only")
	require.NotContains(t, out, "lany-config", "builtin disk discovery must be skipped when the manager supplies skills")
}
