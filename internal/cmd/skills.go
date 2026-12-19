package cmd

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"text/tabwriter"

	"github.com/charmbracelet/crush/internal/config"
	"github.com/charmbracelet/crush/internal/skills"
	"github.com/spf13/cobra"
)

var skillsListJSON bool

var skillsCmd = &cobra.Command{
	Use:   "skills",
	Short: "查看已发现的 Skills",
	Long:  "List discovered Agent Skills with their source, path, and validation errors.",
	RunE:  runSkillsList,
}

var skillsListCmd = &cobra.Command{
	Use:   "list",
	Short: "列出 Skill（含来源与校验错误）",
	RunE:  runSkillsList,
}

type skillListEntry struct {
	Name          string `json:"name"`
	Source        string `json:"source"`
	Status        string `json:"status"`
	Path          string `json:"path"`
	Error         string `json:"error,omitempty"`
	Disabled      bool   `json:"disabled"`
	UserInvocable bool   `json:"user_invocable"`
}

func runSkillsList(cmd *cobra.Command, _ []string) error {
	cwd, err := ResolveCwd(cmd)
	if err != nil {
		return err
	}
	dataDir, _ := cmd.Flags().GetString("data-dir")
	debug, _ := cmd.Flags().GetBool("debug")
	store, err := config.Init(cmd.Context(), cwd, dataDir, debug)
	if err != nil {
		return err
	}

	opts := store.Config().Options
	var paths, disabled []string
	if opts != nil {
		paths = opts.SkillsPaths
		disabled = opts.DisabledSkills
	}
	var resolver func(string) (string, error)
	if r := store.Resolver(); r != nil {
		resolver = r.ResolveValue
	}

	cfg := skills.DiscoveryConfig{
		SkillsPaths:    paths,
		DisabledSkills: disabled,
		WorkingDir:     store.WorkingDir(),
		Resolver:       resolver,
	}
	cfg.SkillsPaths = skills.TrustedRoots(cfg.ResolvePaths(), config.ProjectBoundary(store.WorkingDir()))

	all, _, states := skills.DiscoverFromConfig(cfg)
	catalog := skills.Catalog(all, cfg.SkillsPaths, cfg.WorkingDir)
	disabledSet := make(map[string]bool)
	for _, name := range skills.EffectiveDisabled(cfg.DisabledSkills, cfg.RepoDisabled, cfg.RepoEnabled) {
		disabledSet[name] = true
	}

	entries := make([]skillListEntry, 0, len(catalog))
	for _, entry := range catalog {
		status := "ok"
		disabled := disabledSet[entry.Name]
		if disabled {
			status = "disabled"
		}
		entries = append(entries, skillListEntry{
			Name:          entry.Name,
			Source:        string(entry.Source),
			Status:        status,
			Path:          entry.ID,
			Disabled:      disabled,
			UserInvocable: entry.UserInvocable,
		})
	}
	for _, state := range states {
		if state.State != skills.StateError {
			continue
		}
		name := state.Name
		if name == "" {
			name = filepath.Base(filepath.Dir(state.Path))
		}
		entries = append(entries, skillListEntry{
			Name:   name,
			Source: "invalid",
			Status: "error",
			Path:   state.Path,
			Error:  errString(state.Err),
		})
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].Name == entries[j].Name {
			return entries[i].Path < entries[j].Path
		}
		return entries[i].Name < entries[j].Name
	})

	if skillsListJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(entries)
	}

	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "NAME\tSOURCE\tSTATUS\tPATH\tERROR")
	for _, e := range entries {
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\n", e.Name, e.Source, e.Status, e.Path, singleLine(e.Error))
	}
	return w.Flush()
}

func errString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func singleLine(s string) string {
	return strings.ReplaceAll(strings.TrimSpace(s), "\n", " ")
}

func init() {
	skillsCmd.Flags().BoolVar(&skillsListJSON, "json", false, "以 JSON 输出")
	skillsListCmd.Flags().BoolVar(&skillsListJSON, "json", false, "以 JSON 输出")
	skillsCmd.AddCommand(skillsListCmd)
}
