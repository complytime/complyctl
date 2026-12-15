# Verification

## Retirement

- Starting revision: `72b66acb14adcb40a34415bead7315eb891b98d4`.
- Branch: `opsx/retire-workflow-setup-harden-spdx`.
- Source history: introduced in #321; retirement suggested in #375.
- No active usage documentation or callers were found. Retained
  references describe retirement in this change and the changelog.
- The maintainer removed the script's `.gitleaks.toml` allowlist
  entry before implementation and requested inclusion in commit one.
  No agent-authored scanner configuration changes were made.
- README needs no change: complyctl runtime and installation are
  unaffected. AGENTS lists no setup-script command or structure entry
  requiring removal.
