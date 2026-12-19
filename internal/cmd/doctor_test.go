package cmd

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestFormatDoctorCheck(t *testing.T) {
	t.Parallel()

	require.Equal(t, "[✓] 版本：v1.0.4", formatDoctorCheck(doctorCheck{Status: "ok", Label: "版本", Detail: "v1.0.4"}))
	require.Equal(t, "[!] 提供商：未选择", formatDoctorCheck(doctorCheck{Status: "warn", Label: "提供商", Detail: "未选择"}))
	require.Equal(t, "[✗] 配置目录：不存在", formatDoctorCheck(doctorCheck{Status: "fail", Label: "配置目录", Detail: "不存在"}))
}

func TestDirCheckAndWritableCheck(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	require.Equal(t, "ok", dirCheck("数据目录", dir).Status)
	require.Equal(t, "fail", dirCheck("数据目录", filepath.Join(dir, "missing")).Status)
	require.Equal(t, "ok", writableCheck("数据目录", dir).Status)
	require.Equal(t, "fail", writableCheck("数据目录", filepath.Join(dir, "missing")).Status)

	file := filepath.Join(dir, "file.txt")
	require.NoError(t, os.WriteFile(file, []byte("x"), 0o644))
	require.Equal(t, "fail", dirCheck("配置目录", file).Status)
}

func TestWriteDoctorPlain(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	writeDoctorPlain(&buf, []doctorCheck{
		{Status: "ok", Label: "版本", Detail: "v1"},
		{Status: "fail", Label: "配置", Detail: "坏了"},
	})
	require.Equal(t, "[✓] 版本：v1\n[✗] 配置：坏了\n", buf.String())
}
