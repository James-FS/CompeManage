"""Check the project skill index and SKILL.md front matter from the repo root."""

from pathlib import Path

import yaml


index = Path("docs/ai/Skills使用说明.md")
rows = index.read_text(encoding="utf-8").splitlines()
errors = []
for path in sorted(Path(".agents/skills").glob("*/SKILL.md")):
    folder = path.parent
    entry = f"[`{folder.name}`](../../{path.as_posix()})"
    if sum(entry in row for row in rows) != 1:
        errors.append(f"{index}: expected one entry for {folder.name}")
    lines = path.read_text(encoding="utf-8-sig").splitlines()
    if lines[:1] != ["---"] or "---" not in lines[1:]:
        errors.append(f"{path}: missing YAML front matter")
        continue
    try:
        meta = yaml.safe_load("\n".join(lines[1:lines.index("---", 1)]))
    except yaml.YAMLError as error:
        errors.append(f"{path}: {error}")
        continue
    if not isinstance(meta, dict) or meta.get("name") != folder.name:
        errors.append(f"{path}: name must match {folder.name}")
    elif not isinstance(meta.get("description"), str) or not meta["description"].strip():
        errors.append(f"{path}: expected a non-empty description")

if errors:
    raise SystemExit("\n".join(errors))
