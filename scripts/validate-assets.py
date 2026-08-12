#!/usr/bin/env python3
"""Validate the checked-in plugin manifests and shared skill without dependencies."""

from __future__ import annotations

import json
import re
import sys
from pathlib import Path


ROOT = Path(__file__).resolve().parents[1]
PLUGIN = ROOT / "internal" / "plugin" / "assets" / "vessica-harness"


def fail(message: str) -> None:
    print(f"asset validation failed: {message}", file=sys.stderr)
    raise SystemExit(1)


def load_manifest(path: Path) -> dict:
    try:
        value = json.loads(path.read_text())
    except (OSError, json.JSONDecodeError) as exc:
        fail(f"{path}: {exc}")
    for field in ("name", "version", "description", "author"):
        if not value.get(field):
            fail(f"{path} is missing {field}")
    if value["name"] != "vessica-harness":
        fail(f"{path} name must match the plugin directory")
    if not re.fullmatch(r"\d+\.\d+\.\d+(?:[-+][0-9A-Za-z.-]+)?", value["version"]):
        fail(f"{path} has an invalid semantic version")
    return value


def main() -> None:
    codex = load_manifest(PLUGIN / ".codex-plugin" / "plugin.json")
    claude = load_manifest(PLUGIN / ".claude-plugin" / "plugin.json")
    if codex.get("skills") != "./skills/":
        fail("Codex manifest must expose ./skills/")
    if codex.get("license") != "Apache-2.0" or claude.get("license") != "Apache-2.0":
        fail("both manifests must declare Apache-2.0")

    skill = PLUGIN / "skills" / "engineering-harness" / "SKILL.md"
    body = skill.read_text()
    if "[TODO" in body:
        fail(f"{skill} contains a TODO placeholder")
    if not body.startswith("---\nname: engineering-harness\ndescription: "):
        fail(f"{skill} has invalid frontmatter")
    if not (PLUGIN / "skills" / "engineering-harness" / "references" / "knowledge-base.md").is_file():
        fail("shared knowledge base is missing")
    print("plugin manifests and shared skill are valid")


if __name__ == "__main__":
    main()
