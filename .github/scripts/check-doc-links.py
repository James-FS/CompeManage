"""Check local Markdown links affected by a documentation update."""

import re
import subprocess
import sys
import unicodedata
from pathlib import Path
from urllib.parse import unquote, urlsplit


ROOT = Path(sys.argv[1]).resolve()
BASE = sys.argv[2]
LINK = re.compile(
    r"""!?\[[^\]\n]+\]\(\s*(<[^>]+>|[^()\s]+)\s*(?:["'][^\n]*?["'])?\)"""
    r"""|^ {0,3}\[[^\]]+\]:\s*(<[^>]+>|\S+)"""
)
HEADING = re.compile(r"^ {0,3}#{1,6}\s+(.+?)\s*#*\s*$")
FENCE = re.compile(r"^ {0,3}(`{3,}|~{3,})(.*)$")


def git_paths(*args):
    result = subprocess.check_output(["git", "-C", str(ROOT), *args])
    return {ROOT / path for path in result.decode().split("\0") if path}


def markdown_lines(path):
    fence = ""
    for number, line in enumerate(path.read_text(encoding="utf-8-sig").splitlines(), 1):
        mark = FENCE.match(line)
        if not fence and mark:
            fence = mark[1]
        elif fence and mark and mark[1].startswith(fence) and not mark[2].strip():
            fence = ""
        elif not fence:
            yield number, line


def anchors(path):
    headings = set()
    named = set()
    for _, line in markdown_lines(path):
        named.update(re.findall(r"""(?:id|name)=["']([^"']+)""", line))
        match = HEADING.match(line)
        if not match:
            continue
        title = LINK.sub(lambda link: link[0].split("]", 1)[0].lstrip("!["), match[1])
        title = re.sub(r"<[^>]+>", "", title).lower().replace(" ", "-")
        base = "".join(c for c in title if c in "_-" or unicodedata.category(c)[0] in "LMN")
        slug = base
        suffix = 1
        while slug in headings:
            slug = f"{base}-{suffix}"
            suffix += 1
        headings.add(slug)
    return headings | named


def main():
    changed = git_paths("diff", "--no-renames", "--name-only", "-z", BASE, "HEAD", "--", "*.md")
    files = git_paths("ls-files", "-z", "--", "*.md")
    checked = 0
    errors = []
    for file in sorted(files):
        for number, line in markdown_lines(file):
            for match in LINK.finditer(line):
                url = urlsplit((match[1] or match[2]).strip("<>"))
                if url.scheme or url.netloc:
                    continue
                name = unquote(url.path)
                target = (
                    (ROOT / name.lstrip("/")).resolve()
                    if name.startswith("/")
                    else (file.parent / name).resolve() if name else file
                )
                if file not in changed and target not in changed:
                    continue
                checked += 1
                missing_path = not target.is_relative_to(ROOT) or not target.exists()
                missing_anchor = (
                    not missing_path and target.is_file() and target.suffix.lower() == ".md" and url.fragment
                    and unquote(url.fragment) not in anchors(target)
                )
                if missing_path or missing_anchor:
                    errors.append(f"{file.relative_to(ROOT)}:{number}: {match[0]}")
    print(f"Checked {checked} local links involving {len(changed)} changed Markdown files.")
    if errors:
        print("\n".join(errors))
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
