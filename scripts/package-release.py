#!/usr/bin/env python3
"""把按平台编译好的二进制打成发布用的压缩包和 checksums.txt。

输入目录结构（由 release.yml 的 build matrix 每个 job 上传同名 artifact）：
  <artifacts>/bin-<goos>-<goarch>/lany-agent-cli[.exe]
  <artifacts>/bin-linux-amd64/completions/lany-agent-cli.{bash,zsh,fish}
  <artifacts>/bin-linux-amd64/manpages/lany-agent-cli.1.gz

输出（与旧 goreleaser 配置保持同样的文件名和目录结构，供 install.sh 和
internal/update 使用）：
  lany-agent-cli_<version>_<OS>_<arch>.tar.gz   (Windows 为 .zip)
  checksums.txt
"""

import argparse
import hashlib
import shutil
import sys
import tarfile
import zipfile
from pathlib import Path

PROJECT = "lany-agent-cli"

# goos / goarch / 展示用 OS 名 / 展示用架构名。顺序与 checksums.txt 的
# 排序无关，checksums 统一按文件名 ASCII 排序。
PLATFORMS = [
    ("linux", "amd64", "Linux", "x86_64"),
    ("linux", "arm64", "Linux", "arm64"),
    ("darwin", "amd64", "Darwin", "x86_64"),
    ("darwin", "arm64", "Darwin", "arm64"),
    ("windows", "amd64", "Windows", "x86_64"),
    ("windows", "arm64", "Windows", "arm64"),
]

# 共享文档（completions / manpage）从 linux/amd64 的 artifact 取。
META_PLATFORM = "linux-amd64"
COMPLETIONS = [
    f"completions/{PROJECT}.bash",
    f"completions/{PROJECT}.zsh",
    f"completions/{PROJECT}.fish",
]
MANPAGES = [f"manpages/{PROJECT}.1.gz"]


def binary_name(goos: str) -> str:
    return f"{PROJECT}.exe" if goos == "windows" else PROJECT


def archive_name(version: str, os_title: str, arch_label: str, goos: str) -> str:
    ext = "zip" if goos == "windows" else "tar.gz"
    return f"{PROJECT}_{version}_{os_title}_{arch_label}.{ext}"


def add_tar(tar_path: Path, root: str, files: list[tuple[str, Path, int]]) -> None:
    with tarfile.open(tar_path, "w:gz") as tf:
        for rel, src, mode in files:
            info = tf.gettarinfo(str(src), arcname=f"{root}/{rel}")
            info.mode = mode
            info.uid = 0
            info.gid = 0
            info.uname = ""
            info.gname = ""
            with src.open("rb") as f:
                tf.addfile(info, f)


def add_zip(zip_path: Path, root: str, files: list[tuple[str, Path, int]]) -> None:
    with zipfile.ZipFile(zip_path, "w", compression=zipfile.ZIP_DEFLATED) as zf:
        for rel, src, mode in files:
            zi = zipfile.ZipInfo(f"{root}/{rel}")
            zi.compress_type = zipfile.ZIP_DEFLATED
            zi.external_attr = (mode & 0xFFFF) << 16
            with zf.open(zi, "w") as dst, src.open("rb") as fd:
                shutil.copyfileobj(fd, dst)


def sha256(path: Path) -> str:
    h = hashlib.sha256()
    with path.open("rb") as f:
        for chunk in iter(lambda: f.read(1 << 20), b""):
            h.update(chunk)
    return h.hexdigest()


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--artifacts", required=True, type=Path)
    parser.add_argument("--version", required=True, help="不带 v 的版本号，如 1.0.7")
    parser.add_argument("--out", required=True, type=Path)
    args = parser.parse_args()

    artifacts: Path = args.artifacts
    out: Path = args.out
    version: str = args.version.lstrip("v")
    if not version:
        print("version is required", file=sys.stderr)
        return 1

    meta_dir = artifacts / f"bin-{META_PLATFORM}"
    shared: list[tuple[str, Path, int]] = [
        ("README.md", Path("README.md"), 0o644),
        ("LICENSE.md", Path("LICENSE.md"), 0o644),
    ]
    for rel in COMPLETIONS + MANPAGES:
        src = meta_dir / rel
        if not src.is_file():
            print(f"missing shared file: {src}", file=sys.stderr)
            return 1
        shared.append((rel, src, 0o644))

    out.mkdir(parents=True, exist_ok=True)
    archives: list[Path] = []
    for goos, goarch, os_title, arch_label in PLATFORMS:
        bin_rel = binary_name(goos)
        bin_src = artifacts / f"bin-{goos}-{goarch}" / bin_rel
        if not bin_src.is_file():
            print(f"missing binary: {bin_src}", file=sys.stderr)
            return 1

        root = f"{PROJECT}_{version}_{os_title}_{arch_label}"
        # download-artifact 不保留可执行位，这里显式设回 0755。
        files: list[tuple[str, Path, int]] = [(bin_rel, bin_src, 0o755), *shared]
        target = out / archive_name(version, os_title, arch_label, goos)
        if goos == "windows":
            add_zip(target, root, files)
        else:
            add_tar(target, root, files)
        archives.append(target)
        print(f"packaged {target.name}")

    checksums = out / "checksums.txt"
    with checksums.open("w", encoding="utf-8") as f:
        for path in sorted(archives, key=lambda p: p.name):
            f.write(f"{sha256(path)}  {path.name}\n")
    print(f"wrote {checksums.name} ({len(archives)} archives)")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
