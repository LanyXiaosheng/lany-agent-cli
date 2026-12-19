#!/usr/bin/env python3
"""生成 GitHub Release 说明：分组 changelog + 安装提示 footer。

行为对齐之前 .goreleaser.yml 的 github changelog 配置：
- 从上一个 tag 到当前 tag 的提交；
- 按消息前缀过滤（chore/ci/build/test/docs/merge 等）；
- 按 feat / fix / refactor|style|perf / 其他 分组，组内按消息字典序升序；
- 每条格式 `* <sha>: <消息> (<作者>)`。
"""

import argparse
import re
import subprocess
import sys
from pathlib import Path

EXCLUDES = [
    r"^chore",
    r"^ci:",
    r"^build:",
    r"^test",
    r"^docs:",
    r"Merge branch",
    r"Merge pull request",
    r"go mod tidy",
]

GROUPS = [
    ("新功能", r"^.*feat[(\w)]*:+.*$", 100),
    ("修复", r"^.*fix[(\w)]*:+.*$", 200),
    ("体验优化", r"^.*(refactor|style|perf)[(\w)]*:+.*$", 300),
    ("其他改动", "", 9999),
]

COAUTHOR_RE = re.compile(r"^co-authored-by:\s*([^<]+[^<\s])\s*<([^>]+)>", re.IGNORECASE | re.ASCII)
GITHUB_NOREPLY_RE = re.compile(r"^(?:\d+\+)?([^@]+)@users\.noreply\.github\.com$", re.ASCII)

# git log 记录分隔符；字段分隔符用 0x1f，避免和正常提交信息冲突。
RECORD_SEP = "\x1e"
FIELD_SEP = "\x1f"


def git(*args: str) -> str:
    out = subprocess.run(
        ["git", "--no-pager", *args],
        check=True,
        stdout=subprocess.PIPE,
        stderr=subprocess.PIPE,
    )
    return out.stdout.decode("utf-8", errors="replace")


def previous_tag(tag: str) -> str:
    """返回 tag 之前最近的一个 tag；没有则返回空串。"""
    try:
        return git("describe", "--tags", "--abbrev=0", f"{tag}^").strip()
    except subprocess.CalledProcessError:
        return ""


def coauthors(body: str) -> list[tuple[str, str, str]]:
    """解析 Co-Authored-By trailer，返回 (name, email, username) 列表。"""
    result = []
    for line in body.splitlines():
        m = COAUTHOR_RE.match(line.strip())
        if m:
            result.append((m.group(1).strip(), m.group(2).strip(), ""))
    return result


def author_username(email: str) -> str:
    m = GITHUB_NOREPLY_RE.match(email.strip())
    return m.group(1) if m else ""


def commit_records(prev: str, cur: str) -> list[dict]:
    """读取 prev..cur 的提交，字段：sha / subject / body / author / email。"""
    rev = f"{prev}..{cur}" if prev else cur
    fmt = FIELD_SEP.join(["%H", "%s", "%b", "%an", "%ae"]) + RECORD_SEP
    out = git("log", "--no-decorate", "--no-color", f"--pretty=format:{fmt}", rev)
    records = []
    for raw in out.split(RECORD_SEP):
        raw = raw.lstrip("\n")
        if not raw.strip():
            continue
        parts = raw.split(FIELD_SEP)
        if len(parts) < 5:
            continue
        sha, subject, body, name, email = parts[:5]
        records.append(
            {
                "sha": sha,
                "subject": subject,
                "body": body,
                "name": name,
                "email": email,
            }
        )
    return records


def display_author(record: dict) -> str:
    """模拟 goreleaser github changelog 的作者显示。

    GitHub 的 compare 接口只有在提交邮箱能关联到 GitHub 账号时才返回
    author（此时模板显示 @login）；本仓库的提交邮箱是 gitee noreply，
    关联不上，于是取 Co-Authored-By 里的第一位作者显示 `Name <email>`。
    """
    username = author_username(record["email"])
    if username:
        return "@" + username
    cos = coauthors(record["body"])
    if cos:
        name, email, _ = cos[0]
        return f"{name} <{email}>"
    return f"{record['name']} <{record['email']}>"


def build_notes(tag: str, footer_path: Path, repo: str) -> str:
    prev = previous_tag(tag)
    records = commit_records(prev, tag)

    excluded = [re.compile(p, re.ASCII) for p in EXCLUDES]
    entries = [
        r for r in records if not any(rx.search(r["subject"]) for rx in excluded)
    ]
    entries.sort(key=lambda r: r["subject"])

    remaining = list(entries)
    sections: list[tuple[int, list[str]]] = []
    for title, pattern, order in GROUPS:
        lines: list[str] = []
        if pattern == "":
            matched = remaining
            remaining = []
        else:
            rx = re.compile(pattern, re.ASCII)
            matched = [e for e in remaining if rx.search(e["subject"])]
            remaining = [e for e in remaining if not rx.search(e["subject"])]
        for e in matched:
            lines.append(f"* {e['sha']}: {e['subject']} ({display_author(e)})")
        sections.append((order, [f"### {title}", *lines] if lines else []))

    parts = ["## Changelog"]
    for _, lines in sorted(sections, key=lambda s: s[0]):
        parts.extend(lines)
    changelog = "\n".join(parts)

    footer = footer_path.read_text(encoding="utf-8").replace("{{REPO}}", repo).rstrip("\n")
    # 与 goreleaser 产物保持同样的结尾格式（正文与 footer 之间空一行，
    # GitHub release body 末尾保留三个换行）。
    return f"{changelog}\n\n{footer}\n\n\n"


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--tag", required=True, help="当前发布 tag，例如 v1.0.7")
    parser.add_argument("--repo", required=True, help="GitHub 仓库，owner/name")
    parser.add_argument(
        "--footer",
        default=str(Path(__file__).with_name("release-footer.md")),
        help="footer 模板路径",
    )
    parser.add_argument("--output", help="输出文件；省略则写到 stdout")
    args = parser.parse_args()

    notes = build_notes(args.tag, Path(args.footer), args.repo)
    if args.output:
        Path(args.output).write_text(notes, encoding="utf-8")
    else:
        sys.stdout.write(notes)
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
