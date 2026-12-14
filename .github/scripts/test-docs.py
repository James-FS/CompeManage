"""Exercise both documentation checks in a disposable Git repository."""

import subprocess
import sys
import tempfile
import unittest
from pathlib import Path


class DocumentationTests(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.root = Path(temp.name)
        subprocess.run(["git", "init", "-q"], cwd=self.root, check=True)
        self.skill = self.root / ".agents/skills/demo/SKILL.md"
        self.skill.parent.mkdir(parents=True)
        self.skill.write_text("---\nname: demo\ndescription: >\n  Example\n---\n# Usage\n")
        self.index = self.root / "docs/ai/Skills使用说明.md"
        self.index.parent.mkdir(parents=True)
        self.index.write_text("| [`demo`](../../.agents/skills/demo/SKILL.md) | Example |\n")
        subprocess.run(["git", "add", "."], cwd=self.root, check=True)

    def check(self, script, *args, error=None):
        result = subprocess.run(
            [sys.executable, Path(__file__).with_name(script), *args],
            cwd=self.root, capture_output=True, text=True,
        )
        output = result.stdout + result.stderr
        if error is None:
            self.assertEqual(result.returncode, 0, output)
        else:
            self.assertNotEqual(result.returncode, 0)
            self.assertIn(error, output)

    def test_links(self):
        target = self.root / "api.go"
        target.touch()
        self.index.write_text("[API](../../api.go) [Usage](../../.agents/skills/demo/SKILL.md#usage)")
        self.check("check-doc-links.py", ".")
        target.unlink()
        self.check("check-doc-links.py", ".", error="api.go")
        self.skill.write_text("# Renamed")
        self.check("check-doc-links.py", ".", error="#usage")

    def test_skills(self):
        (self.skill.parent.parent / "removed").mkdir()
        self.index.write_text("| [`demo`](../../.agents/skills/demo/SKILL.md) (formerly example) |")
        self.check("check-skills.py")
        self.index.write_text("")
        self.check("check-skills.py", error="expected one entry")
        self.skill.write_text("---\nname: other\n---")
        self.check("check-skills.py", error="name must match")
        self.skill.write_text("---\nname: demo\ndescription: '  '\n---")
        self.check("check-skills.py", error="non-empty description")


if __name__ == "__main__":
    unittest.main()
