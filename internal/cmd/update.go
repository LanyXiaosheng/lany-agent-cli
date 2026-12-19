package cmd

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/charmbracelet/crush/internal/update"
	"github.com/charmbracelet/crush/internal/version"
	"github.com/spf13/cobra"
)

// updateClient hits the GitHub releases API. It is a variable so tests can
// substitute a fake release feed.
var updateClient update.Client = update.Default

// updateExecutable returns the path of the running binary to replace.
var updateExecutable = func() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		return resolved, nil
	}
	return exe, nil
}

var updateCmd = &cobra.Command{
	Use:   "update",
	Short: "检查并安装最新版本的 lany",
	Long: `Check GitHub Releases for a newer lany-agent-cli build, download the
archive for this platform, verify it against checksums.txt, and atomically
replace the running executable.

Restart lany after updating.`,
	Args: cobra.NoArgs,
	Example: `
# 检查并安装最新版本
lany update

# 只检查是否有新版本，不安装
lany update --check

# 即使版本相同也重新安装最新版
lany update --force
  `,
	RunE: runUpdate,
}

func init() {
	updateCmd.Flags().Bool("check", false, "只检查是否有新版本，不下载安装")
	updateCmd.Flags().Bool("force", false, "即使已是最新版本也重新安装")
	rootCmd.AddCommand(updateCmd)
}

func runUpdate(cmd *cobra.Command, _ []string) error {
	ctx, cancel := context.WithTimeout(cmd.Context(), 5*time.Minute)
	defer cancel()

	checkOnly, _ := cmd.Flags().GetBool("check")
	force, _ := cmd.Flags().GetBool("force")
	out := cmd.OutOrStdout()

	release, err := updateClient.Latest(ctx)
	if err != nil {
		return fmt.Errorf("检查更新失败: %w", err)
	}
	info := update.InfoFromRelease(version.Version, release)

	if !info.Available() && !force {
		fmt.Fprintf(out, "已是最新版本 v%s。\n", info.Current)
		return nil
	}
	if info.IsDevelopment() && !force {
		fmt.Fprintf(out, "当前是开发版本（%s），最新发布版本为 v%s。\n", info.Current, info.Latest)
	}
	if checkOnly {
		if info.Available() {
			fmt.Fprintf(out, "发现新版本 v%s（当前 v%s）：%s\n", info.Latest, info.Current, info.URL)
		} else {
			fmt.Fprintf(out, "已是最新版本 v%s。\n", info.Current)
		}
		return nil
	}
	if runtime.GOOS == "windows" {
		return fmt.Errorf("无法在 Windows 上替换正在运行的程序，请到 %s 下载新版本手动覆盖", info.URL)
	}

	assetName, err := update.AssetName(info.Latest, runtime.GOOS, runtime.GOARCH)
	if err != nil {
		return err
	}
	asset, ok := update.FindAsset(release, assetName)
	if !ok {
		return fmt.Errorf("发布 v%s 中没有适配当前平台的安装包 %s", info.Latest, assetName)
	}
	assetURL := asset.BrowserDownloadURL
	if assetURL == "" {
		assetURL = update.ReleaseAssetURL(info.Latest, assetName)
	}

	checksumsAsset, ok := update.FindAsset(release, update.ChecksumsAssetName)
	if !ok {
		return fmt.Errorf("发布 v%s 缺少 %s，无法校验下载内容", info.Latest, update.ChecksumsAssetName)
	}
	checksumsURL := checksumsAsset.BrowserDownloadURL
	if checksumsURL == "" {
		checksumsURL = update.ReleaseAssetURL(info.Latest, update.ChecksumsAssetName)
	}

	fmt.Fprintf(out, "正在从 v%s 更新到 v%s  (%s)…\n", info.Current, info.Latest, assetName)
	checksums, err := update.Download(ctx, checksumsURL)
	if err != nil {
		return fmt.Errorf("下载校验文件失败: %w", err)
	}
	archive, err := update.Download(ctx, assetURL)
	if err != nil {
		return fmt.Errorf("下载新版本失败: %w", err)
	}
	if err := update.VerifyChecksum(checksums, assetName, archive); err != nil {
		return err
	}
	binary, err := update.ExtractBinary(assetName, archive)
	if err != nil {
		return err
	}
	exe, err := updateExecutable()
	if err != nil {
		return fmt.Errorf("找不到当前可执行文件路径: %w", err)
	}
	if err := update.ReplaceExecutable(exe, binary); err != nil {
		return err
	}
	fmt.Fprintf(out, "已更新到 v%s。重新启动 lany 即可使用新版本。\n", strings.TrimPrefix(info.Latest, "v"))
	return nil
}
