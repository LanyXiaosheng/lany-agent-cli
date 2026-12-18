package commands

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"

	"github.com/charmbracelet/crush/internal/config"
	"github.com/charmbracelet/crush/internal/home"
	"github.com/charmbracelet/crush/internal/skills"
	"github.com/stretchr/testify/require"
)

func TestLoadFromSource_NonExistentDir(t *testing.T) {
	t.Parallel()

	dir := filepath.Join(t.TempDir(), "does-not-exist")

	cmds, err := loadFromSource(commandSource{path: dir, prefix: userCommandPrefix})
	require.NoError(t, err)
	require.Empty(t, cmds)

	// directory must NOT have been created
	_, statErr := os.Stat(dir)
	require.True(t, os.IsNotExist(statErr))
}

func TestLoadFromSource_ExistingDir(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "hello.md"), []byte("say hello"), 0o644))

	cmds, err := loadFromSource(commandSource{path: dir, prefix: userCommandPrefix})
	require.NoError(t, err)
	require.Len(t, cmds, 1)
	require.Equal(t, "user:hello", cmds[0].ID)
	require.Equal(t, "say hello", cmds[0].Content)
}

func TestLoadAll_MixedSources(t *testing.T) {
	t.Parallel()

	existing := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(existing, "cmd.md"), []byte("content"), 0o644))

	missing := filepath.Join(t.TempDir(), "nope")

	cmds, err := loadAll([]commandSource{
		{path: existing, prefix: userCommandPrefix},
		{path: missing, prefix: projectCommandPrefix},
	})
	require.NoError(t, err)
	require.Len(t, cmds, 1)
	require.Equal(t, "user:cmd", cmds[0].ID)
}

func TestFromSkillCatalog_UserInvocableOnly(t *testing.T) {
	t.Parallel()

	cmds := FromSkillCatalog([]skills.CatalogEntry{
		{
			ID:            "/skills/on/SKILL.md",
			Name:          "on",
			Description:   "Enabled.",
			Label:         "user:on",
			UserInvocable: true,
		},
		{
			ID:            "/skills/off/SKILL.md",
			Name:          "off",
			Description:   "Not invocable.",
			Label:         "user:off",
			UserInvocable: false,
		},
	})

	require.Len(t, cmds, 1)
	require.Equal(t, "user:on", cmds[0].ID)
	require.Equal(t, "/on", cmds[0].Name)
	require.Equal(t, "on", cmds[0].Skill.Name)
	require.Equal(t, "Enabled.", cmds[0].Skill.Description)
	require.Equal(t, "/skills/on/SKILL.md", cmds[0].Skill.SkillFilePath)
}

func TestFromSkillCatalog_UsesDiscoveredSymlinkedSkills(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink creation requires special privileges on Windows")
	}
	t.Parallel()

	root := t.TempDir()
	targetParent := t.TempDir()
	targetSkillDir := filepath.Join(targetParent, "linked-skill")
	require.NoError(t, os.MkdirAll(targetSkillDir, 0o755))
	require.NoError(t, os.WriteFile(
		filepath.Join(targetSkillDir, skills.SkillFileName),
		[]byte("---\nname: linked-skill\ndescription: Symlinked.\nuser-invocable: true\n---\nUse me.\n"),
		0o644,
	))

	link := filepath.Join(root, "linked-skill")
	require.NoError(t, os.Symlink(targetSkillDir, link))

	_, activeSkills, _ := skills.DiscoverFromConfig(skills.DiscoveryConfig{
		SkillsPaths: []string{root},
	})
	entries := skills.Catalog(activeSkills, []string{root}, "")
	cmds := FromSkillCatalog(entries)

	var linked *CustomCommand
	for i := range cmds {
		if cmds[i].Skill != nil && cmds[i].Skill.Name == "linked-skill" {
			linked = &cmds[i]
		}
	}
	require.NotNil(t, linked)
	require.Equal(t, "user:linked-skill", linked.ID)
	require.Equal(t, "/linked-skill", linked.Name)
	require.Equal(t, filepath.Join(link, skills.SkillFileName), linked.Skill.SkillFilePath)
}

func TestLoadAll_DedupesByPriority(t *testing.T) {
	t.Parallel()

	high := t.TempDir()
	low := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(high, "same.md"), []byte("high priority"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(low, "same.md"), []byte("low priority"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(low, "only-low.md"), []byte("only low"), 0o644))

	cmds, err := loadAll([]commandSource{
		{path: high, prefix: userCommandPrefix},
		{path: low, prefix: userCommandPrefix},
	})
	require.NoError(t, err)
	require.Len(t, cmds, 2)

	byID := make(map[string]CustomCommand, len(cmds))
	for _, cmd := range cmds {
		byID[cmd.ID] = cmd
	}
	require.Equal(t, "high priority", byID["user:same"].Content)
	require.Equal(t, "only low", byID["user:only-low"].Content)
}

func TestBuildCommandSources_IncludesClaudeCommands(t *testing.T) {
	cfgDir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", cfgDir)

	cfg := &config.Config{Options: &config.Options{DataDirectory: filepath.Join("/repo", ".lany")}}
	sources := buildCommandSources(cfg, "/repo")
	paths := make([]string, 0, len(sources))
	for _, s := range sources {
		paths = append(paths, s.path)
	}

	require.Contains(t, paths, filepath.Join(home.Dir(), ".claude", "commands"))
	require.Contains(t, paths, filepath.Join("/repo", ".claude", "commands"))
	// Priority: lany paths must precede crush paths, which precede claude.
	lanyIdx := slices.Index(paths, filepath.Join(cfgDir, "lany", "commands"))
	crushIdx := slices.Index(paths, filepath.Join(cfgDir, "crush", "commands"))
	claudeIdx := slices.Index(paths, filepath.Join(home.Dir(), ".claude", "commands"))
	require.GreaterOrEqual(t, lanyIdx, 0)
	require.GreaterOrEqual(t, crushIdx, 0)
	require.GreaterOrEqual(t, claudeIdx, 0)
	require.Less(t, lanyIdx, crushIdx)
	require.Less(t, crushIdx, claudeIdx)
}

func TestLoadCommand_FrontmatterAndArguments(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	content := "---\ndescription: Review a change\nargument-hint: \"<path>\"\nallowed-tools: Read, Edit\n---\n\nReview $1 in $ARGUMENTS with $SCOPE and $SCOPE.\n"
	require.NoError(t, os.WriteFile(filepath.Join(dir, "review.md"), []byte(content), 0o644))

	cmds, err := loadFromSource(commandSource{path: dir, prefix: userCommandPrefix})
	require.NoError(t, err)
	require.Len(t, cmds, 1)

	cmd := cmds[0]
	require.Equal(t, "user:review", cmd.ID)
	require.Equal(t, "review", cmd.SlashName())
	require.Equal(t, "Review a change", cmd.Description)
	require.Equal(t, "<path>", cmd.ArgumentHint)
	require.Equal(t, skills.StringList{"Read", "Edit"}, cmd.AllowedTools)
	require.Equal(t, "Review $1 in $ARGUMENTS with $SCOPE and $SCOPE.\n", cmd.Content)
	require.Equal(t, []Argument{
		{ID: "ARGUMENTS", Title: "ARGUMENTS", Required: true},
		{ID: "SCOPE", Title: "SCOPE", Required: true},
		{ID: "1", Title: "$1", Required: true},
	}, cmd.Arguments)
}

func TestLoadCommand_InvalidFrontmatterSkipped(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "bad.md"), []byte("---\ndescription: [unclosed\n---\nBody"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "good.md"), []byte("Plain body"), 0o644))

	cmds, err := loadFromSource(commandSource{path: dir, prefix: userCommandPrefix})
	require.NoError(t, err)
	require.Len(t, cmds, 1)
	require.Equal(t, "user:good", cmds[0].ID)
}

func TestCustomCommand_SlashName(t *testing.T) {
	t.Parallel()

	require.Equal(t, "nested:cmd", CustomCommand{ID: "project:nested:cmd"}.SlashName())
	require.Equal(t, "foo", CustomCommand{ID: "user:foo"}.SlashName())
	require.Equal(t, "skill", CustomCommand{ID: "user:x", Skill: &skills.Skill{Name: "skill"}}.SlashName())
}

func TestCustomCommand_Render(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		content string
		args    string
		want    string
	}{
		{
			name:    "arguments placeholder gets full string",
			content: "Fix: $ARGUMENTS",
			args:    "  login  page  ",
			want:    "Fix: login  page",
		},
		{
			name:    "positional placeholders",
			content: "Compare $1 with $2; ignore $3",
			args:    "a b",
			want:    "Compare a with b; ignore ",
		},
		{
			name:    "named placeholders reuse values without re-expanding",
			content: "$ISSUE / $ISSUE / $SCOPE",
			args:    "$SCOPE api",
			want:    "$SCOPE / $SCOPE / api",
		},
		{
			name:    "append args when no placeholder",
			content: "Do the thing.",
			args:    "extra context",
			want:    "Do the thing.\n\nextra context",
		},
		{
			name:    "empty args leave body unchanged",
			content: "Do the thing.",
			want:    "Do the thing.",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			cmd := CustomCommand{Content: tt.content}
			require.Equal(t, tt.want, cmd.Render(tt.args))
		})
	}
}
