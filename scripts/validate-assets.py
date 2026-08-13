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
    if codex.get("license") != "MIT" or claude.get("license") != "MIT":
        fail("both manifests must declare MIT")

    skill = PLUGIN / "skills" / "engineering-harness" / "SKILL.md"
    body = skill.read_text()
    if "[TODO" in body:
        fail(f"{skill} contains a TODO placeholder")
    if not body.startswith("---\nname: engineering-harness\ndescription: "):
        fail(f"{skill} has invalid frontmatter")
    if not (PLUGIN / "skills" / "engineering-harness" / "references" / "knowledge-base.md").is_file():
        fail("shared knowledge base is missing")
    bootstrap = PLUGIN / "skills" / "engineering-harness" / "scripts" / "ensure-harness"
    if not bootstrap.is_file() or not (bootstrap.stat().st_mode & 0o111):
        fail("pinned ensure-harness bootstrap is missing or not executable")
    bootstrap_body = bootstrap.read_text()
    expected_pin = f'HARNESS_VERSION="{codex["version"].split("+")[0]}"'
    if expected_pin not in bootstrap_body:
        fail("bootstrap version must match the Codex plugin version")
    powershell_bootstrap = PLUGIN / "skills" / "engineering-harness" / "scripts" / "ensure-harness.ps1"
    if not powershell_bootstrap.is_file():
        fail("pinned Windows ensure-harness bootstrap is missing")
    if f'$HarnessVersion = "{codex["version"].split("+")[0]}"' not in powershell_bootstrap.read_text():
        fail("Windows bootstrap version must match the Codex plugin version")
    marketplace = json.loads((ROOT / ".agents" / "plugins" / "marketplace.json").read_text())
    entries = [entry for entry in marketplace.get("plugins", []) if entry.get("name") == "vessica-harness"]
    if len(entries) != 1:
        fail("development marketplace must contain exactly one vessica-harness entry")
    makefile = (ROOT / "Makefile").read_text()
    if "install-plugin-dev:" not in makefile or "HARNESS_DEV_INSTALL_ROOT" not in makefile:
        fail("development plugin install target is missing")
    print("plugin manifests and shared skill are valid")


if __name__ == "__main__":
    main()
