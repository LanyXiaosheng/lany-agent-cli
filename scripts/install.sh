#!/bin/sh
# 安装 lany-agent-cli 最新发布版（macOS / Linux）。
#
# 用法：
#   curl -fsSL https://raw.githubusercontent.com/LanyXiaosheng/lany-agent-cli/master/scripts/install.sh | sh
#
# 可选环境变量：
#   VERSION       指定版本（如 v1.0.0），默认取 latest release
#   INSTALL_DIR   安装目录，默认 ~/.local/bin
set -eu

REPO="LanyXiaosheng/lany-agent-cli"
BIN="lany-agent-cli"
INSTALL_DIR="${INSTALL_DIR:-$HOME/.local/bin}"

fail() {
  printf '安装失败: %s\n' "$*" >&2
  exit 1
}

need() {
  command -v "$1" >/dev/null 2>&1 || fail "缺少命令 $1，请先安装"
}

need curl
need tar

os=$(uname -s)
case "$os" in
  Darwin|Linux) ;;
  MINGW*|MSYS*|CYGWIN*)
    fail "Windows 请从 https://github.com/$REPO/releases 下载 Windows_x86_64 / Windows_arm64 的 zip 包手动安装"
    ;;
  *) fail "不支持的操作系统: $os（仅支持 macOS / Linux）" ;;
esac

arch=$(uname -m)
case "$arch" in
  x86_64|amd64) arch=x86_64 ;;
  arm64|aarch64) arch=arm64 ;;
  *) fail "不支持的 CPU 架构: $arch（仅支持 x86_64 / arm64）" ;;
esac

# 未指定版本时，跟随 /releases/latest 的重定向拿到 tag。
if [ -z "${VERSION:-}" ]; then
  VERSION=$(curl -fsSLI -o /dev/null -w '%{url_effective}' \
    "https://github.com/$REPO/releases/latest") || fail "无法获取最新版本号"
  VERSION="${VERSION##*/tag/}"
fi
VERSION="${VERSION#v}"
printf '%s\n' "$VERSION" | grep -Eq '^[0-9]+\.[0-9]+\.[0-9]+' ||
  fail "版本号无效: ${VERSION}（应为 vX.Y.Z 或 X.Y.Z）"

archive="${BIN}_${VERSION}_${os}_${arch}.tar.gz"
base="https://github.com/$REPO/releases/download/v${VERSION}"

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT INT TERM

printf '下载 %s ...\n' "$archive"
curl -fsSL "$base/$archive" -o "$tmp/$archive" || fail "下载失败: $base/$archive"
curl -fsSL "$base/checksums.txt" -o "$tmp/checksums.txt" ||
  fail "下载校验文件失败: $base/checksums.txt"

# 校验 sha256（只校验当前平台的压缩包）。
grep "  ${archive}\$" "$tmp/checksums.txt" >"$tmp/checksum.txt" ||
  fail "checksums.txt 中没有 ${archive}"
if command -v sha256sum >/dev/null 2>&1; then
  (cd "$tmp" && sha256sum -c checksum.txt >/dev/null) || fail "校验和不匹配，已中止"
elif command -v shasum >/dev/null 2>&1; then
  (cd "$tmp" && shasum -a 256 -c checksum.txt >/dev/null) || fail "校验和不匹配，已中止"
else
  printf '警告: 找不到 sha256sum/shasum，跳过校验\n' >&2
fi

tar -xzf "$tmp/$archive" -C "$tmp"
bin_path=$(find "$tmp" -type f -name "$BIN" | head -n 1)
[ -n "$bin_path" ] || fail "压缩包内未找到 $BIN"

install -d "$INSTALL_DIR"
install -m 0755 "$bin_path" "$INSTALL_DIR/$BIN"
ln -sf "$INSTALL_DIR/$BIN" "$INSTALL_DIR/lany"

printf '已安装 %s %s -> %s\n' "$BIN" "$VERSION" "$INSTALL_DIR/$BIN"
printf '短命令: %s/lany\n' "$INSTALL_DIR"
case ":$PATH:" in
  *":$INSTALL_DIR:"*) ;;
  *) printf '提示: %s 不在 PATH 中，请把下面这行加入 shell 配置:\n  export PATH="%s:$PATH"\n' "$INSTALL_DIR" "$INSTALL_DIR" ;;
esac
