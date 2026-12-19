package skills

import (
	"context"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/charmbracelet/crush/internal/home"
	"github.com/charmbracelet/crush/internal/pubsub"
)

// Manager owns per-workspace skill discovery state: the latest discovery
// snapshot, the full skill metadata (with Instructions) for the
// coordinator, and a pubsub broker for change events. There is exactly
// one Manager per workspace.
//
// Package-level helpers (GetLatestStates, SetLatestStates,
// PublishStates, SubscribeEvents) are preserved for callers that share a
// process with the TUI. To bridge a Manager to those globals, construct
// it with WithGlobalMirror. Only do this when the process hosts a single
// workspace (local mode or a client process); the backend server hosts
// multiple workspaces concurrently and must not enable mirroring.
type Manager struct {
	mu           sync.RWMutex
	allSkills    []*Skill
	activeSkills []*Skill
	states       []*SkillState

	// resolvedPaths are the trusted physical skills roots used during
	// discovery. Stored so Catalog/ReadContent can label skills and the
	// view tool can read them without re-resolving.
	resolvedPaths []string
	workingDir    string

	// tracker follows activeSkills so a skill toggled on mid-session can
	// be marked as loaded.
	tracker *Tracker

	broker       *pubsub.Broker[Event]
	globalMirror bool

	// Discovery inputs retained so a file change can trigger a fresh
	// discovery without rebuilding the Manager. Zero values mean the
	// manager was constructed directly and cannot be rediscovered.
	discoveryCfg  DiscoveryConfig
	hasDiscovery  bool
	disabled      []string
	snapshotKey   string
	filesFP       string
	reloadMu      sync.Mutex
	watchInterval time.Duration
	watchMu       sync.Mutex
	watchCancel   context.CancelFunc
	watchDone     chan struct{}
}

// ManagerOption configures a Manager at construction time.
type ManagerOption func(*Manager)

// WithGlobalMirror causes the manager to forward SetLatestStates and
// PublishStates calls to the package-level cache and broker. Only safe
// when the process hosts at most one Manager (e.g. local mode or the
// client process).
func WithGlobalMirror() ManagerOption {
	return func(m *Manager) {
		m.globalMirror = true
	}
}

// WithResolvedPaths stores the physical skills roots that were used
// during discovery. Catalog and ReadContent use these for source
// labelling, and the view tool reads them without asking.
func WithResolvedPaths(paths []string) ManagerOption {
	return func(m *Manager) {
		m.resolvedPaths = paths
	}
}

// WithWorkingDir stores the workspace working directory. Catalog and
// ReadContent use it to distinguish project skills from user skills.
func WithWorkingDir(dir string) ManagerOption {
	return func(m *Manager) {
		m.workingDir = dir
	}
}

// NewManager constructs a workspace-scoped Manager with the given
// pre-computed discovery results. The slices are stored as-is; callers
// should not mutate them afterwards.
func NewManager(allSkills, activeSkills []*Skill, states []*SkillState, opts ...ManagerOption) *Manager {
	m := &Manager{
		allSkills:    allSkills,
		activeSkills: activeSkills,
		states:       states,
		broker:       pubsub.NewBroker[Event](),
	}
	for _, opt := range opts {
		opt(m)
	}
	if m.globalMirror {
		SetLatestStates(states)
	}
	return m
}

// AllSkills returns the deduplicated list of all discovered skills; a nil
// manager has none.
func (m *Manager) AllSkills() []*Skill {
	if m == nil {
		return nil
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.allSkills
}

// ActiveSkills returns the post-filter list of active skills (after
// removing disabled entries); a nil manager has none.
func (m *Manager) ActiveSkills() []*Skill {
	if m == nil {
		return nil
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.activeSkills
}

// NewTracker returns a tracker over the active skills that follows later
// SetDisabled calls.
func (m *Manager) NewTracker() *Tracker {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.tracker = NewTracker(m.activeSkills)
	return m.tracker
}

// SetDisabled rebuilds the active skills from the discovered ones minus
// the given effective disabled list, so a skill toggle takes effect
// without rediscovery. A nil manager ignores it.
func (m *Manager) SetDisabled(disabled []string) {
	if m == nil {
		return
	}
	m.reloadMu.Lock()
	defer m.reloadMu.Unlock()
	m.mu.Lock()
	defer m.mu.Unlock()
	m.disabled = slices.Clone(disabled)
	m.activeSkills = Filter(m.allSkills, disabled)
	m.tracker.SetActive(m.activeSkills)
}

// ResolvedPaths returns the physical skills roots stored at construction
// time; a nil manager has none.
func (m *Manager) ResolvedPaths() []string {
	if m == nil {
		return nil
	}
	return m.resolvedPaths
}

// WorkingDir returns the workspace working directory stored at
// construction time.
func (m *Manager) WorkingDir() string {
	return m.workingDir
}

// States returns a clone of the latest discovery state snapshot.
func (m *Manager) States() []*SkillState {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return cloneStates(m.states)
}

// SetLatestStates updates the manager's cached discovery snapshot.
func (m *Manager) SetLatestStates(states []*SkillState) {
	m.mu.Lock()
	m.states = cloneStates(states)
	m.mu.Unlock()
	if m.globalMirror {
		SetLatestStates(states)
	}
}

// PublishStates updates the manager's cached snapshot and publishes a
// discovery event to subscribers. Callers should not call
// SetLatestStates separately — PublishStates is the single mutation
// point, keeping Manager.States(), workspaceToProto, and (when
// WithGlobalMirror is set) skills.GetLatestStates consistent with what
// subscribers observe.
func (m *Manager) PublishStates(states []*SkillState) {
	m.mu.Lock()
	m.states = cloneStates(states)
	m.mu.Unlock()
	if m.globalMirror {
		SetLatestStates(states)
	}
	m.broker.Publish(pubsub.UpdatedEvent, Event{States: cloneStates(states)})
	if m.globalMirror {
		PublishStates(states)
	}
}

// SubscribeEvents returns a channel of discovery events for the
// manager's workspace.
func (m *Manager) SubscribeEvents(ctx context.Context) <-chan pubsub.Event[Event] {
	return m.broker.Subscribe(ctx)
}

// Shutdown releases broker resources.
func (m *Manager) Shutdown() {
	if m == nil {
		return
	}
	m.StopWatcher()
	if m.broker != nil {
		m.broker.Shutdown()
	}
}

// NewManagerFromConfig trusts cfg's skills paths for projectDir (see
// TrustedRoots), discovers skills in the trusted roots, and returns a
// manager holding the results, the roots and cfg.WorkingDir.
func NewManagerFromConfig(cfg DiscoveryConfig, projectDir string, opts ...ManagerOption) *Manager {
	cfg.SkillsPaths = TrustedRoots(cfg.ResolvePaths(), projectDir)
	// Snapshot the file metadata before discovery: a change landing while
	// discovery runs still differs from this snapshot on the first
	// watcher tick and triggers a fresh pass.
	fp := skillFilesFingerprint(cfg.SkillsPaths)
	allSkills, activeSkills, states := DiscoverFromConfig(cfg)
	opts = append([]ManagerOption{WithResolvedPaths(cfg.SkillsPaths), WithWorkingDir(cfg.WorkingDir)}, opts...)
	m := NewManager(allSkills, activeSkills, states, opts...)
	m.reloadMu.Lock()
	m.discoveryCfg = cfg
	m.hasDiscovery = true
	m.disabled = EffectiveDisabled(cfg.DisabledSkills, cfg.RepoDisabled, cfg.RepoEnabled)
	m.snapshotKey = skillsSnapshotKey(allSkills, states)
	m.filesFP = fp
	m.reloadMu.Unlock()
	return m
}

// Rediscover re-runs skill discovery against the manager's stored
// discovery config and swaps in the new snapshot when anything changed.
// It returns true when the snapshot changed and events were published.
// A manager built without a discovery config is a no-op.
func (m *Manager) Rediscover() bool {
	if m == nil {
		return false
	}
	m.reloadMu.Lock()
	defer m.reloadMu.Unlock()

	m.mu.RLock()
	hasDiscovery := m.hasDiscovery
	cfg := m.discoveryCfg
	disabled := slices.Clone(m.disabled)
	prevKey := m.snapshotKey
	m.mu.RUnlock()
	if !hasDiscovery {
		return false
	}

	allSkills, _, states := DiscoverFromConfig(cfg)
	activeSkills := Filter(allSkills, disabled)
	key := skillsSnapshotKey(allSkills, states)
	if key == prevKey {
		return false
	}

	m.mu.Lock()
	m.allSkills = allSkills
	m.activeSkills = activeSkills
	m.states = cloneStates(states)
	m.disabled = disabled
	m.snapshotKey = key
	m.tracker.SetActive(activeSkills)
	m.mu.Unlock()

	m.PublishStates(states)
	return true
}

// skillsSnapshotKey fingerprints everything the rest of the app derives
// from a discovery pass: skill metadata used in prompts/catalogs and the
// per-file states used by diagnostics. Instructions are excluded because
// invocation and view tools read SKILL.md from disk on demand.
func skillsSnapshotKey(all []*Skill, states []*SkillState) string {
	var b strings.Builder
	for _, s := range all {
		if s == nil {
			continue
		}
		b.WriteString("s\x00")
		b.WriteString(s.Name)
		b.WriteString("\x00")
		b.WriteString(s.Description)
		b.WriteString("\x00")
		b.WriteString(s.Path)
		b.WriteString("\x00")
		b.WriteString(s.SkillFilePath)
		b.WriteString("\x00")
		if s.UserInvocable {
			b.WriteString("1")
		} else {
			b.WriteString("0")
		}
		b.WriteString("\x00")
		if s.DisableModelInvocation {
			b.WriteString("1")
		} else {
			b.WriteString("0")
		}
		b.WriteString("\x00")
		b.WriteString(s.ArgumentHint)
		b.WriteString("\n")
	}
	for _, st := range states {
		if st == nil {
			continue
		}
		errStr := ""
		if st.Err != nil {
			errStr = st.Err.Error()
		}
		b.WriteString("t\x00")
		b.WriteString(st.Name)
		b.WriteString("\x00")
		b.WriteString(st.Path)
		b.WriteString("\x00")
		b.WriteString(string(rune('0' + int(st.State))))
		b.WriteString("\x00")
		b.WriteString(errStr)
		b.WriteString("\n")
	}
	return b.String()
}

// DiscoverFromConfig walks the embedded builtin FS and every path in
// cfg.Options.SkillsPaths (after home / env expansion), then dedups and
// filters by the effective disabled list: the config's DisabledSkills
// merged with the repository-scoped RepoDisabled/RepoEnabled overrides.
// It returns the three slices the rest of the system needs:
//
//   - allSkills:    deduplicated, pre-filter (includes disabled).
//   - activeSkills: post-filter (effectively disabled removed).
//   - states:       per-file discovery outcome for diagnostics/UI.
func DiscoverFromConfig(cfg DiscoveryConfig) (allSkills, activeSkills []*Skill, states []*SkillState) {
	builtin, builtinStates := DiscoverBuiltinWithStates()
	discovered := append([]*Skill(nil), builtin...)

	var userStates []*SkillState
	userPaths := cfg.ResolvePaths()
	if len(userPaths) > 0 {
		var userSkills []*Skill
		userSkills, userStates = DiscoverWithStates(userPaths)
		discovered = append(discovered, userSkills...)
	}

	allSkills = Deduplicate(discovered)
	activeSkills = Filter(allSkills, EffectiveDisabled(cfg.DisabledSkills, cfg.RepoDisabled, cfg.RepoEnabled))

	allStates := append([]*SkillState(nil), builtinStates...)
	allStates = append(allStates, userStates...)
	allStates = DeduplicateStates(allStates)
	slices.SortStableFunc(allStates, func(a, b *SkillState) int {
		return strings.Compare(strings.ToLower(a.Path), strings.ToLower(b.Path))
	})
	return allSkills, activeSkills, allStates
}

// DiscoveryConfig contains the inputs DiscoverFromConfig needs. Using a
// dedicated struct (rather than importing internal/config) keeps the
// skills package's dependency graph small.
type DiscoveryConfig struct {
	SkillsPaths    []string
	DisabledSkills []string
	// RepoDisabled and RepoEnabled carry the repository-scoped skill
	// toggle overrides. RepoDisabled skills hide even without a config
	// entry; RepoEnabled restores a config-disabled skill unless the
	// repository also disables it. Both may be nil.
	RepoDisabled []string
	RepoEnabled  []string
	WorkingDir   string
	// Resolver expands $VAR-style references in paths. May be nil.
	Resolver func(string) (string, error)
}

// ResolvePaths expands home-directory and $VAR references in
// SkillsPaths. This is the canonical path-resolution logic used by
// DiscoverFromConfig; callers that need the resolved list (e.g. for
// Catalog labels) can call this directly.
func (c DiscoveryConfig) ResolvePaths() []string {
	if len(c.SkillsPaths) == 0 {
		return nil
	}
	out := make([]string, 0, len(c.SkillsPaths))
	for _, pth := range c.SkillsPaths {
		expanded := home.Long(pth)
		if strings.HasPrefix(expanded, "$") && c.Resolver != nil {
			if resolved, err := c.Resolver(expanded); err == nil {
				expanded = resolved
			}
		}
		out = append(out, expanded)
	}
	return out
}
