#!/usr/bin/env python3
"""Print a short progress summary from docs/STATUS.md (raw data for reports)."""
import pathlib
import re
import subprocess

root = pathlib.Path(__file__).resolve().parent.parent
status = (root / "docs" / "STATUS.md").read_text(encoding="utf-8")

rows = re.findall(r"^\| \[([^\]]+)\]\([^)]*\)[^|]*\| (\w+) \| ?([0-9a-f]*) ?\|$", status, re.M)
counts: dict[str, int] = {}
for _, state, _ in rows:
    counts[state] = counts.get(state, 0) + 1
nxt = re.search(r"\*\*Next step:\*\* (.+)", status)

print("next step:", nxt.group(1) if nxt else "?")
print("current phase steps:", ", ".join(f"{k}={v}" for k, v in sorted(counts.items())) or "none")
try:
    n = subprocess.run(["git", "rev-list", "--count", "HEAD"], cwd=root, capture_output=True, text=True).stdout.strip()
    print("commits:", n or "0")
except OSError:
    pass
tests = sum(len(re.findall(r"^func Test", p.read_text(encoding="utf-8"), re.M)) for p in root.rglob("*_test.go"))
print("go test functions:", tests)
print("decisions:", len(re.findall(r"^\| D-\d+", (root / "docs" / "DECISIONS.md").read_text(encoding="utf-8"), re.M)))
