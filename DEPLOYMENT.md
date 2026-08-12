# Distribution and releases

Harness v2 has no deployment phase and deploys no service, daemon, hosted control plane, or database. Target-repository deployment remains a separately approved, repository-owned workflow outside Harness.

## CLI release

A tagged release must:

1. pass `make verify`;
2. build `harness` for supported macOS, Linux, and Windows amd64/arm64 targets with the semantic version injected;
3. package Unix binaries as `harness_<version>_<os>_<arch>.tar.gz` and Windows binaries as `.zip`;
4. publish one `checksums.txt` containing SHA-256 hashes for every archive;
5. attach archives and checksums to the immutable GitHub release;
6. keep the plugin's pinned `ensure-harness` version synchronized with its manifest release;
7. smoke-test version, setup context/apply, SQLite creation, and fake-runner lifecycle behavior from artifacts.

The bootstrap fails closed on unsupported platforms, missing checksum entries, download errors, or digest mismatches.

## Plugin release

Validate the skills-only Codex manifest and shared skill, then publish it to the public Codex plugin directory. The README must continue to lead with `/plugins` installation. The repository Git marketplace remains a development route. Claude packaging may be retained only while it does not fork the operational skill or constrain the Codex-first architecture.
