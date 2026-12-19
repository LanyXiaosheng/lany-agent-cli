package update

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// ChecksumsAssetName is the release asset holding the sha256 checksums.
const ChecksumsAssetName = "checksums.txt"

// binaryName is the executable name inside every release archive.
func binaryName(goos string) string {
	if goos == "windows" {
		return "lany-agent-cli.exe"
	}
	return "lany-agent-cli"
}

// AssetName returns the release archive file name for a version and
// platform, matching the release workflow's archive naming.
func AssetName(version, goos, goarch string) (string, error) {
	version = strings.TrimPrefix(version, "v")
	if version == "" {
		return "", errors.New("version is required")
	}
	goosTitle := map[string]string{
		"darwin":  "Darwin",
		"linux":   "Linux",
		"windows": "Windows",
	}[goos]
	if goosTitle == "" {
		return "", fmt.Errorf("unsupported platform %s/%s", goos, goarch)
	}
	arch := map[string]string{
		"amd64": "x86_64",
		"arm64": "arm64",
	}[goarch]
	if arch == "" {
		return "", fmt.Errorf("unsupported platform %s/%s", goos, goarch)
	}
	ext := "tar.gz"
	if goos == "windows" {
		ext = "zip"
	}
	return fmt.Sprintf("lany-agent-cli_%s_%s_%s.%s", version, goosTitle, arch, ext), nil
}

// ReleaseAssetURL returns the canonical download URL for an asset of a
// release version. It is used when the release metadata carries no direct
// asset URL.
func ReleaseAssetURL(version, asset string) string {
	return fmt.Sprintf(
		"https://github.com/LanyXiaosheng/lany-agent-cli/releases/download/v%s/%s",
		strings.TrimPrefix(version, "v"), asset,
	)
}

// FindAsset returns the release asset with the given name.
func FindAsset(release *Release, name string) (Asset, bool) {
	if release == nil {
		return Asset{}, false
	}
	for _, asset := range release.Assets {
		if asset.Name == name {
			return asset, true
		}
	}
	return Asset{}, false
}

// Download fetches url and returns its body.
func Download(ctx context.Context, url string) ([]byte, error) {
	client := &http.Client{Timeout: 2 * time.Minute}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("下载失败（HTTP %d）: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return io.ReadAll(resp.Body)
}

// ChecksumFor extracts the lowercase hex sha256 for name from the release's
// checksums.txt file.
func ChecksumFor(checksums []byte, name string) (string, error) {
	for _, line := range strings.Split(string(checksums), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		if path.Base(fields[1]) != name && fields[1] != name {
			continue
		}
		sum := strings.ToLower(fields[0])
		if _, err := hex.DecodeString(sum); err != nil || len(sum) != sha256.Size*2 {
			return "", fmt.Errorf("校验文件中 %s 的摘要格式不正确", name)
		}
		return sum, nil
	}
	return "", fmt.Errorf("校验文件中没有 %s 的记录", name)
}

// VerifyChecksum verifies data against the checksum recorded for name.
func VerifyChecksum(checksums []byte, name string, data []byte) error {
	want, err := ChecksumFor(checksums, name)
	if err != nil {
		return err
	}
	sum := sha256.Sum256(data)
	got := hex.EncodeToString(sum[:])
	if got != want {
		return fmt.Errorf("%s 校验失败：期望 %s，实际 %s", name, want, got)
	}
	return nil
}

// ExtractBinary reads the lany-agent-cli executable out of a release
// archive (tar.gz, or zip on Windows).
func ExtractBinary(archiveName string, data []byte) ([]byte, error) {
	if strings.HasSuffix(strings.ToLower(archiveName), ".zip") {
		return extractZipBinary(data)
	}
	return extractTarGzBinary(data)
}

func extractTarGzBinary(data []byte) ([]byte, error) {
	zr, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("解压归档失败: %w", err)
	}
	defer zr.Close()
	tr := tar.NewReader(zr)
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("读取归档失败: %w", err)
		}
		if hdr.Typeflag != tar.TypeReg {
			continue
		}
		if path.Base(hdr.Name) != "lany-agent-cli" {
			continue
		}
		return io.ReadAll(tr)
	}
	return nil, errors.New("归档中未找到 lany-agent-cli 可执行文件")
}

func extractZipBinary(data []byte) ([]byte, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("解压归档失败: %w", err)
	}
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		if path.Base(f.Name) != binaryName("windows") {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return nil, fmt.Errorf("读取归档失败: %w", err)
		}
		defer rc.Close()
		return io.ReadAll(rc)
	}
	return nil, errors.New("归档中未找到 lany-agent-cli.exe 可执行文件")
}

// ReplaceExecutable atomically replaces the file at dest with data. The
// new contents are written to a temporary file in the same directory and
// renamed into place, so an interrupted update never leaves a half-written
// binary behind.
func ReplaceExecutable(dest string, data []byte) error {
	if dest == "" {
		return errors.New("executable path is empty")
	}
	if runtime.GOOS == "windows" {
		return errors.New("无法在 Windows 上替换正在运行的 exe，请从 GitHub Release 下载新版本手动覆盖")
	}
	dir := filepath.Dir(dest)
	tmp, err := os.CreateTemp(dir, ".lany-update-*")
	if err != nil {
		return fmt.Errorf("创建临时文件失败（目录可能不可写）: %w", err)
	}
	tmpPath := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
	}
	if err := tmp.Chmod(0o755); err != nil {
		cleanup()
		return fmt.Errorf("设置临时文件权限失败: %w", err)
	}
	if _, err := tmp.Write(data); err != nil {
		cleanup()
		return fmt.Errorf("写入新版本失败: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		cleanup()
		return fmt.Errorf("写入新版本失败: %w", err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("写入新版本失败: %w", err)
	}
	if err := os.Rename(tmpPath, dest); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("替换可执行文件失败: %w", err)
	}
	return nil
}
