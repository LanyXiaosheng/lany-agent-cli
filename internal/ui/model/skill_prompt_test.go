package model

import (
	"testing"

	"github.com/charmbracelet/crush/internal/commands"
	"github.com/charmbracelet/crush/internal/skills"
	"github.com/stretchr/testify/require"
)

func TestParseSkillSlashPrompt(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		value    string
		wantName string
		wantArgs string
		wantOK   bool
	}{
		{name: "name only", value: "/dbs-save", wantName: "dbs-save", wantOK: true},
		{name: "name and args", value: "/dbs-diagnosis 我的业务 is X", wantName: "dbs-diagnosis", wantArgs: "我的业务 is X", wantOK: true},
		{name: "leading whitespace and newline", value: "  \n/foo bar\nbaz", wantName: "foo", wantArgs: "bar\nbaz", wantOK: true},
		{name: "absolute path parses as a non-matching name", value: "/Users/me/file.go", wantName: "Users/me/file.go", wantOK: true},
		{name: "plain text", value: "hello", wantOK: false},
		{name: "bare slash", value: "/", wantOK: false},
		{name: "slash after space only", value: "look at /tmp", wantOK: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			name, args, ok := parseSkillSlashPrompt(tt.value)
			require.Equal(t, tt.wantOK, ok)
			require.Equal(t, tt.wantName, name)
			require.Equal(t, tt.wantArgs, args)
		})
	}
}

func TestFindSkillEntry(t *testing.T) {
	t.Parallel()

	m := &UI{skillEntries: []skills.CatalogEntry{
		{ID: "/skills/foo/SKILL.md", Name: "foo", UserInvocable: true},
		{ID: "/skills/bar/SKILL.md", Name: "bar", UserInvocable: true},
		{ID: "/skills/hidden/SKILL.md", Name: "hidden", UserInvocable: false},
	}}
	entry, ok := m.findSkillEntry("bar")
	require.True(t, ok)
	require.Equal(t, "/skills/bar/SKILL.md", entry.ID)

	_, ok = m.findSkillEntry("hidden")
	require.False(t, ok, "non-user-invocable skills must not resolve from slash prompts")

	_, ok = m.findSkillEntry("missing")
	require.False(t, ok)
}

func TestSkillCompletionValuesIncludeCustomCommands(t *testing.T) {
	t.Parallel()

	m := &UI{
		skillEntries: []skills.CatalogEntry{
			{ID: "/skills/foo/SKILL.md", Name: "foo", Description: "Foo skill.", UserInvocable: true},
			{ID: "/skills/hidden/SKILL.md", Name: "hidden", UserInvocable: false},
		},
		customCommands: []commands.CustomCommand{
			{ID: "user:review", Name: "user:review", Description: "Review code", ArgumentHint: "<path>"},
			{ID: "project:dir:frob", Name: "project:dir:frob"},
			{ID: "user:foo", Name: "user:foo", Description: "Shadowed by skill"},
			{ID: "user:bar", Name: "/bar", Skill: &skills.Skill{Name: "bar"}},
		},
	}

	values := m.skillCompletionValues()
	require.Len(t, values, 3)
	require.Equal(t, "foo", values[0].Name)
	require.Equal(t, "Foo skill.", values[0].Description)
	require.Equal(t, "review", values[1].Name)
	require.Equal(t, "Review code · <path>", values[1].Description)
	require.Equal(t, "dir:frob", values[2].Name)
	require.Empty(t, values[2].Description)
}

func TestFindCustomCommand(t *testing.T) {
	t.Parallel()

	m := &UI{customCommands: []commands.CustomCommand{
		{ID: "user:review", Name: "user:review"},
		{ID: "project:dir:frob", Name: "project:dir:frob"},
		{ID: "user:bar", Name: "/bar", Skill: &skills.Skill{Name: "bar"}},
	}}

	cmd, ok := m.findCustomCommand("review")
	require.True(t, ok)
	require.Equal(t, "user:review", cmd.ID)

	cmd, ok = m.findCustomCommand("dir:frob")
	require.True(t, ok)
	require.Equal(t, "project:dir:frob", cmd.ID)

	_, ok = m.findCustomCommand("bar")
	require.False(t, ok, "skill entries must not resolve as file custom commands")
	_, ok = m.findCustomCommand("missing")
	require.False(t, ok)
}
