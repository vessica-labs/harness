#!/usr/bin/env python3
"""Give the development Codex plugin one fresh, valid cachebuster suffix."""

from __future__ import annotations

import json
import re
import sys
from datetime import datetime, timezone
from pathlib import Path


def main() -> None:
    if len(sys.argv) != 2:
        raise ValueError("usage: update-plugin-cachebuster.py <plugin-root>")
    manifest_path = Path(sys.argv[1]).resolve() / ".codex-plugin" / "plugin.json"
    manifest = json.loads(manifest_path.read_text(encoding="utf-8"))
    version = manifest.get("version")
    if not isinstance(version, str) or not version.strip():
        raise ValueError(f"{manifest_path} requires a non-empty version")
    token = datetime.now(timezone.utc).strftime("%Y%m%d%H%M%S")
    token = re.sub(r"[^a-z0-9-]+", "-", token.lower()).strip("-")
    next_version = f"{version.split('+', 1)[0]}+codex.{token}"
    manifest["version"] = next_version
    manifest_path.write_text(json.dumps(manifest, indent=2) + "\n", encoding="utf-8")
    print(f"Updated plugin version: {version} -> {next_version}")


if __name__ == "__main__":
    try:
        main()
    except Exception as error:  # noqa: BLE001 - command-line error boundary
        print(str(error), file=sys.stderr)
        raise SystemExit(1) from error
