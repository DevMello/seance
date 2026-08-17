# Completed

## 2026-08-16 — v0.1.0 (commits 0808e54..72ef4c5)

- 5-agent research workflow: source-verified formats for all five harnesses +
  prior-art sweep (casr/SessionView/seshport/rses/Codex-import).
- SPEC.md with honest occupancy assessment; scope in/out; runnable DoD.
- Scanner/loader for claude, codex, pi, gemini (both generations), copilot.
- Transplant writers for claude, codex, pi with fresh ids, provenance preamble,
  tool folding; resume-command emission with install-state notes.
- CLI (list/show/port/export, --store overrides, JSON output) + bubbletea TUI
  (browse/filter/preview/menu/result/launch).
- Golden fixtures + tests: parser assertions, writer round-trips, munge/encode
  unit cases, registry Find semantics, uid formats, markdown export.
- 8-agent adversarial review: 2 confirmed bugs fixed (flags-before-command
  fell through to TUI; unchecked sc.Err() silent truncation) + regression tests.
- Verification gate passed on fresh clone after one restart (.gitignore bare
  `seance` had untracked cmd/seance/). Live claude discovery proven via
  lookup-before-auth differential; TUI walked under real ConPTY; break-it
  battery clean. VERIFICATION.md records observed outputs.
- Ledger entry + run log (.builder/runs/2026-08-16.md run 2).
