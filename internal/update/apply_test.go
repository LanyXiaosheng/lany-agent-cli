package update

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDefaultTargetsLanyRepo(t *testing.T) {
	t.Parallel()
	require.Contains(t, githubApiUrl, "LanyXiaosheng/lany-agent-cli")
	require.NotContains(t, githubApiUrl, "charmbracelet/crush")
	require.Contains(t, userAgent, "lany-agent-cli")
}

func TestAssetName(t *testing.T) {
	t.Parallel()
	tests := []struct {
		version, goos, goarch, want string
	}{
		{"v1.0.4", "darwin", "arm64", "lany-agent-cli_1.0.4_Darwin_arm64.tar.gz"},
		{"1.0.4", "linux", "amd64", "lany-agent-cli_1.0.4_Linux_x86_64.tar.gz"},
		{"v2.0.0", "windows", "amd64", "lany-agent-cli_2.0.0_Windows_x86_64.zip"},
		{"v2.0.0", "windows", "arm64", "lany-agent-cli_2.0.0_Windows_arm64.zip"},
	}
	for _, tc := range tests {
		got, err := AssetName(tc.version, tc.goos, tc.goarch)
		require.NoError(t, err)
		require.Equal(t, tc.want, got)
	}
	_, err := AssetName("v1.0.0", "plan9", "amd64")
	require.Error(t, err)
	_, err = AssetName("v1.0.0", "linux", "riscv64")
	require.Error(t, err)
}

func TestChecksumForAndVerify(t *testing.T) {
	t.Parallel()
	payload := []byte("new binary contents")
	sum := sha256.Sum256(payload)
	line := hex.EncodeToString(sum[:]) + "  lany-agent-cli_1.0.4_Darwin_arm64.tar.gz\n"
	checksums := []byte("# comment\n" + line)

	got, err := ChecksumFor(checksums, "lany-agent-cli_1.0.4_Darwin_arm64.tar.gz")
	require.NoError(t, err)
	require.Equal(t, hex.EncodeToString(sum[:]), got)
	require.NoError(t, VerifyChecksum(checksums, "lany-agent-cli_1.0.4_Darwin_arm64.tar.gz", payload))
	require.Error(t, VerifyChecksum(checksums, "lany-agent-cli_1.0.4_Darwin_arm64.tar.gz", []byte("tampered")))
	_, err = ChecksumFor(checksums, "other.tar.gz")
	require.Error(t, err)
}

func TestExtractBinaryTarGz(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(zw)
	require.NoError(t, tw.WriteHeader(&tar.Header{Name: "lany-agent-cli_1.0.4_Darwin_arm64/README.md", Mode: 0o644, Size: 2, Typeflag: tar.TypeReg}))
	_, err := tw.Write([]byte("hi"))
	require.NoError(t, err)
	payload := []byte("#!/bin/sh\necho lany\n")
	require.NoError(t, tw.WriteHeader(&tar.Header{Name: "lany-agent-cli_1.0.4_Darwin_arm64/lany-agent-cli", Mode: 0o755, Size: int64(len(payload)), Typeflag: tar.TypeReg}))
	_, err = tw.Write(payload)
	require.NoError(t, err)
	require.NoError(t, tw.Close())
	require.NoError(t, zw.Close())

	got, err := ExtractBinary("lany-agent-cli_1.0.4_Darwin_arm64.tar.gz", buf.Bytes())
	require.NoError(t, err)
	require.Equal(t, payload, got)
}

func TestExtractBinaryZip(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create("lany-agent-cli_1.0.4_Windows_x86_64/README.md")
	require.NoError(t, err)
	_, err = w.Write([]byte("readme"))
	require.NoError(t, err)
	payload := []byte("MZ fake exe")
	w, err = zw.Create("lany-agent-cli_1.0.4_Windows_x86_64/lany-agent-cli.exe")
	require.NoError(t, err)
	_, err = w.Write(payload)
	require.NoError(t, err)
	require.NoError(t, zw.Close())

	got, err := ExtractBinary("lany-agent-cli_1.0.4_Windows_x86_64.zip", buf.Bytes())
	require.NoError(t, err)
	require.Equal(t, payload, got)
}

func TestReplaceExecutableReplacesAtomically(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("ReplaceExecutable refuses to run on Windows by design")
	}
	t.Parallel()
	dir := t.TempDir()
	dest := filepath.Join(dir, "lany-agent-cli")
	require.NoError(t, os.WriteFile(dest, []byte("old"), 0o755))

	require.NoError(t, ReplaceExecutable(dest, []byte("new binary")))
	got, err := os.ReadFile(dest)
	require.NoError(t, err)
	require.Equal(t, "new binary", string(got))
	info, err := os.Stat(dest)
	require.NoError(t, err)
	// Windows does not map Go's permission bits onto real ACLs, so the
	// mode read back is not the one requested.
	if runtime.GOOS != "windows" {
		require.Equal(t, os.FileMode(0o755), info.Mode().Perm())
	}

	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	require.Len(t, entries, 1, "no temp files left behind")
}

func TestFindAsset(t *testing.T) {
	t.Parallel()
	release := &Release{Assets: []Asset{{Name: "checksums.txt", BrowserDownloadURL: "https://example.test/sums"}, {Name: "a.tar.gz", BrowserDownloadURL: "https://example.test/a"}}}
	a, ok := FindAsset(release, "a.tar.gz")
	require.True(t, ok)
	require.Equal(t, "https://example.test/a", a.BrowserDownloadURL)
	_, ok = FindAsset(release, "missing")
	require.False(t, ok)
}
