# Product context

## One-liner
A terminal UI that lists every AI coding agent session stored on this machine,
across harnesses, and continues a selected session in its original harness or a
different one.

## The gap
Sessions are siloed per harness: each CLI has a private format, private store,
and a resume picker that only sees its own. Moving a conversation means
abandoning the thread or hand-writing a summary. Demand evidence (2026): users
cross-resume mainly on rate/quota limits (rses Show HN, HN 47528990); OpenAI
made CC→Codex import first-party (Codex CLI 0.140/0.145 `/import`);
anthropics/claude-code issues #48990, #54880, #18645 ask for session
portability. Origin: direct operator request 2026-08-16 ("detect codex
sessions, continue in codex or PI").

## Competitive position (as of 2026-08-16 — re-check before big investments)
- **casr** (Dicklesworthstone/cross_agent_session_resumer, 104★, Rust, very
  active): IR-based native conversion, 17+ providers, one-shot CLI. Owns the
  engine lane. No browser, no preview, must know the session id.
- **SessionView** (tyql688/cc-session, Tauri GUI): browses ~10 harnesses,
  same-harness resume only. Owns desktop browsing.
- **seshport** (11★): CC/Codex/Grok transplant CLI. Took the obvious name.
- **rses** (10★, stale): summary-prompt handoff, not native transplant.
- **agent-session-resume** (234★ skill): summary-level, no format conversion.
- **ccresume** (177★) + cottage: Claude-Code-only TUIs.
- **Codex `/import`** (first-party): CC→Codex only, recent-50 sessions.

seance's slice: the only tool combining browse-all-stores + transcript preview +
native cross-harness transplant in a TUI. Occupancy risk is real — casr is
active and vendors absorb single directions; the defensible part is the unified
local UX, not the conversion trick.

## Scope v0.1.0
IN: scan/list/preview 5 harnesses (claude, codex, pi, gemini, copilot); native
resume launch; transplant into claude/codex/pi; scriptable subcommands
(`list [--json]`, `show`, `port --to`, `export`).
OUT (deliberate, see SPEC.md): transplant into gemini/copilot/opencode; other
sources; touching harness SQLite; modifying sources; legacy pre-rust-v0.33
codex + .zst rollouts; pi forks with rebranded dirs; editing/redaction/
analytics/search/daemon/sync; batch porting; runtime network.

## Scope v0.2.0 (2026-08-17, operator-directed harness sweep)
IN: 12 more read-only sources — vscode (Copilot Chat), cline, roo, kilo
(legacy), continue, opencode (legacy), goose (legacy), qwen, factory,
openhands, kimi, gptme, aider. 18 sources total.
OUT with documented reasons (README + format-notes.md): Cursor, Windsurf,
Antigravity, Crush, Amp, Amazon Q/Kiro, Zed, Warp, OpenClaw, Grok, Rovo,
Junie, Kiro IDE, Trae, long tail — each SQLite-only, encrypted, cloud-only,
or unverifiable. No new transplant targets (Roo is the tracked candidate).
This widens the "browse everything" moat: no competitor lists VS Code Copilot
Chat, the Cline family, and the CLI long tail in one place.

## Users / use cases
1. Quota-hopper: burned the Claude limit mid-task → continue the exact session
   in Codex (or vice versa).
2. Tool migrator: trying pi, wants their history to come along.
3. Archaeologist: "what did I do in that session three weeks ago, in whichever
   tool" — one list, one filter, one preview.

## Status
v0.1.0 shipped 2026-08-16, gate-verified (VERIFICATION.md); v0.2.0 harness
sweep 2026-08-17 (12 new sources, all tested; vscode live-verified).
Local-only repo, MIT, never published to any registry. Ledger entry:
`.builder/ledger.jsonl` slug `seance-tui`; build stories in
`.builder/runs/2026-08-16.md` (run 2) and `2026-08-17.md`.
