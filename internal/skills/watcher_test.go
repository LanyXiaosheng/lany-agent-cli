package skills

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func writeTestSkill(t *testing.T, root, name, description string) {
	t.Helper()
	dir := filepath.Join(root, name)
	require.NoError(t, os.MkdirAll(dir, 0o755))
	content := "---\nname: " + name + "\ndescription: " + description + "\n---\nDo the thing.\n"
	require.NoError(t, os.WriteFile(filepath.Join(dir, SkillFileName), []byte(content), 0o644))
}

func findActiveSkill(skills []*Skill, name string) *Skill {
	for _, s := range skills {
		if s.Name == name {
			return s
		}
	}
	return nil
}

func TestManagerRediscoverAddsEditsAndRemoves(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	mgr := NewManagerFromConfig(DiscoveryConfig{
		SkillsPaths: []string{root},
		WorkingDir:  root,
	}, "")
	t.Cleanup(mgr.Shutdown)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	events := mgr.SubscribeEvents(ctx)

	require.Nil(t, findActiveSkill(mgr.ActiveSkills(), "fresh-skill"))

	writeTestSkill(t, root, "fresh-skill", "first description")
	require.True(t, mgr.Rediscover(), "adding a SKILL.md must change the snapshot")
	require.NotNil(t, findActiveSkill(mgr.ActiveSkills(), "fresh-skill"))

	select {
	case ev := <-events:
		found := false
		for _, st := range ev.Payload.States {
			if st.Name == "fresh-skill" && st.State == StateNormal {
				found = true
			}
		}
		require.True(t, found, "published states must include the new skill")
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for skills event")
	}

	require.False(t, mgr.Rediscover(), "no file change must not re-publish")

	writeTestSkill(t, root, "fresh-skill", "second description")
	require.True(t, mgr.Rediscover(), "editing a SKILL.md must change the snapshot")
	got := findActiveSkill(mgr.ActiveSkills(), "fresh-skill")
	require.NotNil(t, got)
	require.Equal(t, "second description", got.Description)

	require.NoError(t, os.RemoveAll(filepath.Join(root, "fresh-skill")))
	require.True(t, mgr.Rediscover(), "removing a SKILL.md must change the snapshot")
	require.Nil(t, findActiveSkill(mgr.ActiveSkills(), "fresh-skill"))
}

func TestManagerRediscoverPreservesDisabled(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeTestSkill(t, root, "disabled-skill", "disabled")
	mgr := NewManagerFromConfig(DiscoveryConfig{
		SkillsPaths: []string{root},
		WorkingDir:  root,
	}, "")
	t.Cleanup(mgr.Shutdown)

	mgr.SetDisabled([]string{"disabled-skill"})
	require.Nil(t, findActiveSkill(mgr.ActiveSkills(), "disabled-skill"))

	writeTestSkill(t, root, "new-skill", "new")
	require.True(t, mgr.Rediscover())
	require.Nil(t, findActiveSkill(mgr.ActiveSkills(), "disabled-skill"), "disabled list must survive rediscovery")
	require.NotNil(t, findActiveSkill(mgr.ActiveSkills(), "new-skill"))
}

func TestManagerWatcherDetectsChanges(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	mgr := NewManagerFromConfig(DiscoveryConfig{
		SkillsPaths: []string{root},
		WorkingDir:  root,
	}, "")
	t.Cleanup(mgr.Shutdown)
	mgr.reloadMu.Lock()
	mgr.watchInterval = 20 * time.Millisecond
	mgr.reloadMu.Unlock()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	mgr.StartWatcher(ctx)
	t.Cleanup(mgr.StopWatcher)

	writeTestSkill(t, root, "watched-skill", "from watcher")
	require.Eventually(t, func() bool {
		return findActiveSkill(mgr.ActiveSkills(), "watched-skill") != nil
	}, 3*time.Second, 20*time.Millisecond, "watcher must pick up a new skill")

	writeTestSkill(t, root, "watched-skill", "updated description")
	require.Eventually(t, func() bool {
		s := findActiveSkill(mgr.ActiveSkills(), "watched-skill")
		return s != nil && s.Description == "updated description"
	}, 3*time.Second, 20*time.Millisecond, "watcher must pick up edited metadata")

	require.NoError(t, os.RemoveAll(filepath.Join(root, "watched-skill")))
	require.Eventually(t, func() bool {
		return findActiveSkill(mgr.ActiveSkills(), "watched-skill") == nil
	}, 3*time.Second, 20*time.Millisecond, "watcher must pick up removals")
}

func TestManagerWatcherNoopWithoutDiscoveryConfig(t *testing.T) {
	t.Parallel()
	mgr := NewManager(nil, nil, nil)
	mgr.StartWatcher(context.Background())
	mgr.StopWatcher()
	require.False(t, mgr.Rediscover())
}
