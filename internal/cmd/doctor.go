package cmd

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/charmbracelet/crush/internal/config"
	"github.com/charmbracelet/crush/internal/update"
	"github.com/charmbracelet/crush/internal/version"
	"github.com/spf13/cobra"
)

// doctorCheck is one diagnostic result.
type doctorCheck struct {
	// Status is "ok", "warn" or "fail".
	Status string
	Label  string
	Detail string
}

var doctorCmd = &cobra.Command{
	Use:   "doctor",
	Short: "检查 lany 安装、配置与运行环境",
	Long: `Diagnose the local lany installation: version, config and data
directories, configured providers and credentials, MCP and LSP entries,
and whether GitHub Releases can be reached.`,
	Args: cobra.NoArgs,
	Example: `
# 运行全部检查
lany doctor

# 跳过网络检查（离线环境）
lany doctor --offline
  `,
	RunE: runDoctor,
}

func init() {
	doctorCmd.Flags().Bool("offline", false, "跳过联网检查")
	rootCmd.AddCommand(doctorCmd)
}

func runDoctor(cmd *cobra.Command, _ []string) error {
	out := cmd.OutOrStdout()
	offline, _ := cmd.Flags().GetBool("offline")

	checks := []doctorCheck{
		{Status: "ok", Label: "版本", Detail: fmt.Sprintf("%s（%s/%s）", version.Version, runtime.GOOS, runtime.GOARCH)},
	}
	failed := false
	report := func(c doctorCheck) {
		checks = append(checks, c)
		if c.Status == "fail" {
			failed = true
		}
	}

	cwd, err := ResolveCwd(cmd)
	if err != nil {
		report(doctorCheck{Status: "fail", Label: "工作目录", Detail: err.Error()})
		cwd = "."
	} else {
		report(doctorCheck{Status: "ok", Label: "工作目录", Detail: cwd})
	}

	globalConfig := config.GlobalConfig()
	dataDir := filepath.Dir(config.GlobalConfigData())
	// The config directory is optional: lany runs on defaults until the
	// first global write creates it, so a missing one is a note rather
	// than a failure.
	report(optionalDirCheck("配置目录", filepath.Dir(globalConfig)))
	report(dirCheck("数据目录", dataDir))
	report(optionalWritableCheck("配置目录可写", filepath.Dir(globalConfig)))
	report(writableCheck("数据目录可写", dataDir))

	cfgStore, cfgErr := config.Init(cmd.Context(), cwd, "", false)
	if cfgErr != nil {
		report(doctorCheck{Status: "fail", Label: "配置加载", Detail: cfgErr.Error()})
	} else {
		cfg := cfgStore.Config()
		report(doctorCheck{Status: "ok", Label: "配置加载", Detail: "已加载"})
		report(providerCheck(cfg))
		report(mcpCheck(cfg))
		report(lspCheck(cfg))
	}

	if offline {
		report(doctorCheck{Status: "warn", Label: "更新检查", Detail: "已跳过（--offline）"})
	} else {
		report(updateCheck(cmd))
	}

	for _, c := range checks {
		fmt.Fprintln(out, formatDoctorCheck(c))
	}
	if failed {
		return fmt.Errorf("诊断发现需要处理的问题")
	}
	return nil
}

// formatDoctorCheck renders one check line with a status marker.
func formatDoctorCheck(c doctorCheck) string {
	mark := "[✓]"
	switch c.Status {
	case "warn":
		mark = "[!]"
	case "fail":
		mark = "[✗]"
	}
	return fmt.Sprintf("%s %s：%s", mark, c.Label, c.Detail)
}

// optionalDirCheck reports a directory that lany creates on first use.
// A missing one is normal, so it is reported as a note instead of a
// failure.
func optionalDirCheck(label, dir string) doctorCheck {
	c := dirCheck(label, dir)
	if c.Status == "fail" {
		c.Status = "warn"
		c.Detail = dir + "（尚未创建，首次写入时自动创建）"
	}
	return c
}

// optionalWritableCheck verifies a directory lany may not have created
// yet. A missing parent is not a failure: it is created on the first
// write, and the note above already says so.
func optionalWritableCheck(label, dir string) doctorCheck {
	if _, err := os.Stat(dir); err != nil {
		return doctorCheck{Status: "warn", Label: label, Detail: "目录尚未创建，首次写入时自动创建"}
	}
	return writableCheck(label, dir)
}

// dirCheck reports whether a directory exists.
func dirCheck(label, dir string) doctorCheck {
	info, err := os.Stat(dir)
	switch {
	case err != nil:
		return doctorCheck{Status: "fail", Label: label, Detail: dir + "（不存在）"}
	case !info.IsDir():
		return doctorCheck{Status: "fail", Label: label, Detail: dir + "（不是目录）"}
	}
	return doctorCheck{Status: "ok", Label: label, Detail: dir}
}

// writableCheck verifies a temporary file can be created in dir.
func writableCheck(label, dir string) doctorCheck {
	if _, err := os.Stat(dir); err != nil {
		return doctorCheck{Status: "fail", Label: label, Detail: "目录不存在"}
	}
	f, err := os.CreateTemp(dir, ".lany-doctor-*")
	if err != nil {
		return doctorCheck{Status: "fail", Label: label, Detail: err.Error()}
	}
	name := f.Name()
	_ = f.Close()
	_ = os.Remove(name)
	return doctorCheck{Status: "ok", Label: label, Detail: "可写"}
}

// providerCheck summarizes configured providers and credentials.
func providerCheck(cfg *config.Config) doctorCheck {
	enabled := cfg.EnabledProviders()
	if len(enabled) == 0 {
		return doctorCheck{Status: "fail", Label: "提供商", Detail: "未配置任何提供商，运行 lany 完成初始化"}
	}
	var ready, pending int
	for _, p := range enabled {
		if p.NeedsSignIn() || p.APIKey == "" && p.OAuthToken == nil {
			pending++
			continue
		}
		ready++
	}
	detail := fmt.Sprintf("%d 个已启用，%d 个可用", len(enabled), ready)
	if pending > 0 {
		detail += fmt.Sprintf("，%d 个缺少凭据（运行 lany login）", pending)
		return doctorCheck{Status: "warn", Label: "提供商", Detail: detail}
	}
	if !cfg.HasUsableSelection() {
		return doctorCheck{Status: "warn", Label: "提供商", Detail: detail + "；尚未选择可用模型"}
	}
	return doctorCheck{Status: "ok", Label: "提供商", Detail: detail}
}

// mcpCheck counts configured MCP servers.
func mcpCheck(cfg *config.Config) doctorCheck {
	if len(cfg.MCP) == 0 {
		return doctorCheck{Status: "ok", Label: "MCP", Detail: "未配置"}
	}
	var disabled int
	for _, m := range cfg.MCP {
		if m.Disabled {
			disabled++
		}
	}
	detail := fmt.Sprintf("%d 个服务", len(cfg.MCP))
	if disabled > 0 {
		detail += fmt.Sprintf("，%d 个已禁用", disabled)
	}
	return doctorCheck{Status: "ok", Label: "MCP", Detail: detail}
}

// lspCheck counts configured LSP servers.
func lspCheck(cfg *config.Config) doctorCheck {
	if len(cfg.LSP) == 0 {
		return doctorCheck{Status: "ok", Label: "LSP", Detail: "未配置"}
	}
	var missing []string
	for name, server := range cfg.LSP {
		if server.Disabled {
			continue
		}
		if server.Command == "" {
			missing = append(missing, name)
			continue
		}
		if _, err := exec.LookPath(server.Command); err != nil {
			missing = append(missing, name)
		}
	}
	detail := fmt.Sprintf("%d 个服务", len(cfg.LSP))
	if len(missing) > 0 {
		return doctorCheck{Status: "warn", Label: "LSP", Detail: detail + "，未找到可执行文件：" + strings.Join(missing, "、")}
	}
	return doctorCheck{Status: "ok", Label: "LSP", Detail: detail}
}

// updateCheck asks GitHub whether a newer release exists.
func updateCheck(cmd *cobra.Command) doctorCheck {
	ctx, cancel := context.WithTimeout(cmd.Context(), 8*time.Second)
	defer cancel()
	release, err := updateClient.Latest(ctx)
	if err != nil {
		return doctorCheck{Status: "warn", Label: "更新检查", Detail: "无法访问 GitHub：" + err.Error()}
	}
	info := update.InfoFromRelease(version.Version, release)
	if info.Available() {
		return doctorCheck{Status: "warn", Label: "更新检查", Detail: fmt.Sprintf("有新版本 v%s，运行 lany update", info.Latest)}
	}
	return doctorCheck{Status: "ok", Label: "更新检查", Detail: "已是最新版本 v" + info.Latest}
}

// writeDoctorPlain writes checks without decoration, used by tests.
func writeDoctorPlain(w io.Writer, checks []doctorCheck) {
	for _, c := range checks {
		fmt.Fprintln(w, formatDoctorCheck(c))
	}
}
