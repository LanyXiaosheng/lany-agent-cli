package skills

import (
	"context"
	"log/slog"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/charlievieth/fastwalk"
)

// defaultWatchInterval is how often the skill watcher stats SKILL.md
// files under the trusted roots. Polling (rather than fsnotify) keeps
// symlinked skill directories, atomically replaced files, and roots
// that do not exist yet working the same way on every platform.
const defaultWatchInterval = 2 * time.Second

// watchDebounce coalesces rapid writes (atomic saves, editor temp-file
// renames) before paying for a rediscovery pass.
const watchDebounce = 300 * time.Millisecond

// StartWatcher polls the manager's trusted skill roots and rediscoveries
// when SKILL.md files are added, edited, or removed. It is a no-op for
// managers built without NewManagerFromConfig and when a watcher is
// already running. StopWatcher, or cancelling ctx, ends the goroutine.
func (m *Manager) StartWatcher(ctx context.Context) {
	if m == nil {
		return
	}
	m.reloadMu.Lock()
	if !m.hasDiscovery {
		m.reloadMu.Unlock()
		return
	}
	interval := m.watchInterval
	if interval <= 0 {
		interval = defaultWatchInterval
	}
	last := m.filesFP
	cfgPaths := append([]string(nil), m.discoveryCfg.SkillsPaths...)
	m.reloadMu.Unlock()

	m.watchMu.Lock()
	if m.watchCancel != nil {
		m.watchMu.Unlock()
		return
	}
	watchCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	m.watchCancel = cancel
	m.watchDone = done
	m.watchMu.Unlock()

	go func() {
		defer close(done)
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-watchCtx.Done():
				return
			case <-ticker.C:
				fp := skillFilesFingerprint(cfgPaths)
				if fp == last {
					continue
				}
				// Wait briefly and re-check so an editor's atomic save
				// does not cause a transient remove-then-add reload.
				select {
				case <-watchCtx.Done():
					return
				case <-time.After(watchDebounce):
				}
				fp = skillFilesFingerprint(cfgPaths)
				if fp == last {
					continue
				}
				last = fp
				if m.Rediscover() {
					slog.Info("Skills reloaded after SKILL.md changed",
						"active", len(m.ActiveSkills()),
						"states", len(m.States()),
					)
				}
			}
		}
	}()
}

// StopWatcher stops the polling goroutine started by StartWatcher and
// waits for it to exit. Safe to call when no watcher is running.
func (m *Manager) StopWatcher() {
	if m == nil {
		return
	}
	m.watchMu.Lock()
	cancel := m.watchCancel
	done := m.watchDone
	m.watchCancel = nil
	m.watchDone = nil
	m.watchMu.Unlock()
	if cancel != nil {
		cancel()
		if done != nil {
			<-done
		}
	}
}

// skillFilesFingerprint hashes metadata for every SKILL.md under paths.
// Following symlinks matches DiscoverWithStates; using size and mtime
// avoids reading file contents on every poll while still catching edits,
// renames, and deletions.
func skillFilesFingerprint(paths []string) string {
	if len(paths) == 0 {
		return ""
	}
	type entry struct {
		path    string
		size    int64
		modTime int64
	}
	var mu sync.Mutex
	var entries []entry
	for _, base := range paths {
		conf := fastwalk.Config{
			Follow:  true,
			ToSlash: fastwalk.DefaultToSlash(),
		}
		_ = fastwalk.Walk(&conf, base, func(path string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() || d.Name() != SkillFileName {
				return nil
			}
			info, statErr := os.Stat(path)
			if statErr != nil {
				return nil
			}
			mu.Lock()
			entries = append(entries, entry{
				path:    path,
				size:    info.Size(),
				modTime: info.ModTime().UnixNano(),
			})
			mu.Unlock()
			return nil
		})
	}
	sort.Slice(entries, func(i, j int) bool {
		return entries[i].path < entries[j].path
	})
	var b strings.Builder
	for _, e := range entries {
		b.WriteString(e.path)
		b.WriteByte('\x00')
		b.WriteString(strconv.FormatInt(e.size, 10))
		b.WriteByte('\x00')
		b.WriteString(strconv.FormatInt(e.modTime, 10))
		b.WriteByte('\n')
	}
	return b.String()
}
