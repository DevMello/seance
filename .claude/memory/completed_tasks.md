# Completed

## 2026-08-17 — v0.2.0 harness sweep

- 6-agent research sweep over the remaining harness landscape (40+ tools):
  landscape enumeration, OpenCode/Crush/Goose, Cursor/Windsurf/Antigravity,
  Cline-family/Continue, Aider/Qwen/Amp/OpenHands/AmazonQ/Factory/Grok,
  second wave (Grok/Kimi/OpenClaw/gptme/OpenInterpreter/Rovo/Factory).
  Findings condensed into format-notes.md.
- 12 new read-only sources with fixtures + tests: vscode (live-verified against
  ~100 real local sessions), cline (3 generations), roo, kilo (legacy),
  continue, opencode (legacy JSON), goose (legacy JSONL), qwen, factory,
  openhands, kimi, gptme, aider (cwd-scoped, session-split of the rolling log).
- Shared helpers: taskdir (Anthropic-style content blocks), scanutil.PathFromFileURI.
- Registry: 18 sources, per-GOOS roots (goose etcetera paths, gptme platformdirs),
  env overrides (CLINE_DATA_DIR, CONTINUE_GLOBAL_DIR, KIMI_CODE_HOME, ...).
- Skip decisions documented with reasons (README + format-notes.md): Cursor,
  Windsurf, Antigravity (locally confirmed encrypted), Crush, Amp, Amazon Q,
  Zed, Warp, OpenClaw, Grok, Rovo, Junie, Kiro IDE, Trae, long tail.
- Transplant from new sources verified (roo fixture → claude store).
- v0.2.0 fresh-clone gate rerun and recorded in VERIFICATION.md (build/vet/
  test, 18-store fixture listing, show per source, vscode→claude round-trip,
  failure battery, ConPTY TUI walk).
- ROADMAP.md: every unsupported IDE/harness/tool marked with status and
  unblock condition; README/CLAUDE.md/pending_tasks cross-referenced.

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
