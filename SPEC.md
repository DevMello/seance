# seance — SPEC

## One-liner

A terminal UI that lists every AI coding agent session stored on this machine, across harnesses, and continues a selected session either in its original harness or in a different one.

## The gap

Coding-agent sessions are siloed per harness. Each CLI stores transcripts in its own private format and its own directory, and each CLI's resume picker only sees its own store. Moving a conversation from one tool to another means abandoning the thread and re-explaining, or hand-writing a summary prompt.

Direct demand signals:

- Users cross-resume mainly when they hit rate/quota limits in one tool — stated by the author of `rses` in its Show HN (<https://news.ycombinator.com/item?id=47528990>), where a commenter immediately asked for pi coding agent support.
- OpenAI made session import first-party: Codex CLI 0.140/0.145 `/import` pulls recent Claude Code and Cursor sessions into Codex (<https://releasebot.io/updates/openai/codex>) — but only into Codex, and only from two sources.
- anthropics/claude-code issues asking for session portability: [#48990](https://github.com/anthropics/claude-code/issues/48990) ("conversation histories are completely siloed"), [#54880](https://github.com/anthropics/claude-code/issues/54880) ("you abandon the thread and start over, losing context"), [#18645](https://github.com/anthropics/claude-code/issues/18645) (export/import so `--resume` "just works").
- openai/codex [#21079](https://github.com/openai/codex/issues/21079): make local Codex sessions visible in other surfaces.

This build is also a direct operator request (2026-08-16): a TUI that detects sessions from any harness on the machine and continues them in Codex, pi, or another harness.

## Prior art

The conversion layer and the browsing layer each have occupants; no tool combines them.

- **casr** (Dicklesworthstone/cross_agent_session_resumer, 104★, Rust, pushed 2026-08-16) — native-format session conversion across 17+ providers through an IR. It is a one-shot CLI: you must already know the session id; there is no unified browser, no preview, no picker. Owns the engine lane, not the UX lane.
- **SessionView** (tyql688/cc-session, 12★, Tauri desktop GUI) — browses ~10 harnesses with search and analytics, but resume is same-harness only. No cross-harness continuation, and it is a desktop app, not a terminal tool.
- **seshport** (Harshil-Jani/seshport, 11★) — native transplant for Claude Code/Codex/Grok Build only. No browser, no preview, no pi/Gemini/Copilot.
- **rses** (yazcaleb/rses, 10★, stale since 2026-03) — summary-prompt handoff (not native transplant) between CC/Codex/OpenCode, macOS/Linux only.
- **agent-session-resume** (234★ skill) — prompt-discipline handoff summaries. No format conversion, no native resume in the target.
- **ccresume** (177★) and the Claude-Code-only TUI cottage — browse/resume one harness.
- **Codex `/import`** (first-party) — one direction (into Codex), two sources, recent-50 sessions only.

The open slice this project takes: one TUI that scans all local stores, previews any transcript, and continues the session in a chosen harness by writing the target's native session file — Windows-first, engine and UX in one tool. Occupancy risk is acknowledged: casr is active and vendors are absorbing single directions (Codex `/import`); the durable value here is the unified local browser + transplant UX, which none of them ship.

## Scope: in (v0.1.0)

1. **Scan + list + preview** sessions from five harnesses' local stores: Claude Code (`~/.claude/projects`), Codex CLI (`~/.codex/sessions`, `CODEX_HOME` honored), pi (`~/.pi/agent/sessions`, `PI_CODING_AGENT_DIR` honored), Gemini CLI (`~/.gemini/tmp`, both legacy JSON and current JSONL), GitHub Copilot CLI (`~/.copilot/session-state`, no SQLite). TUI: sortable/filterable list, transcript preview pane.
2. **Continue natively**: launch the origin harness's own resume command for the selected session (or print it if the binary is not installed).
3. **Continue elsewhere (transplant)**: convert the selected session and write a native session file into the target store for Claude Code, Codex, or pi, so the target's own resume lists and loads it; then offer to launch, or print the exact resume command.
4. **Scriptable subcommands** so every behavior is verifiable without the TUI: `seance list [--json]`, `seance show <harness>:<id>`, `seance port <harness>:<id> --to <target>`, `seance export <harness>:<id> [-o file.md]` (markdown transcript).

## Scope: out

- Transplant **into** Gemini, Copilot, or OpenCode (Gemini's slug-registry ownership dance is untested; Copilot requires coordinated SQLite + event-chain writes; OpenCode is not installed here and has the highest format churn).
- OpenCode, Cursor, Cline, Aider, Antigravity as sources.
- Touching any harness's SQLite databases (Codex `state_5.sqlite` read-repairs itself; Copilot `session-store.db` is bypassed by reading `session-state/`).
- Modifying or deleting source sessions — sources are strictly read-only; transplant only ever creates new files in the target store.
- Legacy pre-rust-v0.33 Codex rollout files and `.jsonl.zst` compressed rollouts (skipped, not parsed).
- pi forks with rebranded config dirs (`~/.tau` etc.).
- Session editing, redaction, secret scanning (leakrake exists), merging, or splitting.
- Token/cost analytics (ccusage owns this), full-text search indexes, watch/daemon modes.
- Cross-machine sync or claude.ai ↔ CLI portability.
- Batch/multi-select porting.
- Any network access at runtime.

## Definition of done

Run each item and record observed output in VERIFICATION.md:

- [ ] `go build ./...` exits 0; `go vet ./...` clean; `go test ./...` passes.
- [ ] `seance list` on this machine finds and prints real Claude Code sessions (harness, title, project, message count, age) — plus real Gemini and Copilot sessions present locally.
- [ ] `seance list --json` emits valid JSON (parses with a JSON parser).
- [ ] `seance show claude:<real-id>` renders a readable transcript of a real local session.
- [ ] With store roots pointed at golden fixtures, `seance list` shows Codex, pi, Gemini (legacy + current), and Copilot fixture sessions; `seance show` renders each.
- [ ] `seance port claude:<fixture-id> --to codex` writes `rollout-<ts>-<uuid>.jsonl` under the dated tree where line 1 is a valid `session_meta` whose `id` equals the filename UUID with `source:"cli"`, a preview-bearing `user_message` event line exists, every line has a timestamp, and the file round-trips through seance's own Codex parser.
- [ ] `seance port codex:<fixture-id> --to claude` writes `<uuid>.jsonl` into the correctly munged project dir; **live-verified**: `claude --resume <uuid>` from the target cwd loads the session (observed, not assumed).
- [ ] `seance port claude:<fixture-id> --to pi` writes a v3 header + parentId-chained entries into the correctly encoded cwd dir and round-trips through seance's own pi parser.
- [ ] TUI: launches, lists real sessions, `/` filters, enter opens preview, `c` opens the continue menu showing native + transplant targets with install state, `q` quits. Walked interactively.
- [ ] Graceful failure: empty/missing stores produce a legible empty state; corrupt JSONL lines are skipped without crashing; `seance show claude:nonexistent` prints a legible error and exits nonzero; transplant to a target whose binary is missing still writes the file and prints the resume command with an install note.

## Shape

TUI-first single binary (Go, bubbletea), with thin CLI subcommands for scripting and verification. No GUI, no service, no daemon. Windows and POSIX both supported; developed and verified on Windows.

---

## v0.2.0 addendum — the harness sweep (2026-08-17)

Operator request: research every remaining harness, add every one that is easy to
support honestly, and document why the rest are skipped.

### Scope: in (v0.2.0)

Read-only sources, added after a six-agent research sweep (source-verified against
vendor repos, community parsers in production, or real local data):

1. **VS Code Copilot Chat** — `workspaceStorage/*/chatSessions/*.json`; verified
   against ~100 real sessions on this machine.
2. **Cline** — all three generations (VS Code globalStorage tasks, `~/.cline/data`
   tasks, SDK session manifests).
3. **Roo Code** and legacy **Kilo Code** — Roo-style task dirs.
4. **Continue** — `~/.continue/sessions` + index.
5. **OpenCode (legacy JSON)** and **Goose (legacy JSONL)** — the plain-file
   generations frozen by each vendor's SQLite migration.
6. **Qwen Code** — Claude-style JSONL project chats.
7. **Factory Droid** — typed-event JSONL (format mirrored from SpecStory's parser).
8. **OpenHands CLI** — event-per-file conversations.
9. **Kimi Code** — state.json + wire.jsonl.
10. **gptme** — flat conversation JSONL.
11. **aider** — the per-repo rolling markdown log, split into sessions at chat
    headers; root defaults to the current directory since aider has no central store.

### Scope: out (v0.2.0) — skips with reasons

- **Cursor, Windsurf, Antigravity, Crush, Amp, Amazon Q/Kiro CLI, Zed, Warp,
  OpenClaw, Grok Build, Rovo Dev, Junie, Kiro IDE, Trae, Hermes, Open Interpreter**
  and the undocumented long tail — each is SQLite-only, encrypted, cloud-only,
  or has an unverifiable/conflicting schema. Full reasons in README and
  `.claude/memory/format-notes.md`.
- New transplant targets (Roo Code write is feasible but its resume-side
  `ui_messages` semantics are unverified — tracked in pending_tasks).

### Definition of done (v0.2.0)

- [ ] `go build ./...` exits 0; `go vet ./...` clean; `go test ./...` passes,
      including one fixture store + parser test per new harness.
- [ ] `seance list` on this machine lists real VS Code Copilot Chat sessions
      alongside the original five harnesses' sessions.
- [ ] With `--store` overrides pointed at fixtures, `seance list` shows sessions
      for all 18 registered harnesses and `seance show` renders each new one.
- [ ] `seance port <new-source>:<fixture-id> --to claude` writes a valid claude
      session file (round-trips through seance's claude parser).
- [ ] Corrupt fixture files (bad JSON, non-session files, SQLite placeholders)
      are skipped without crashing.
- [ ] README documents the full support matrix and every skip with its reason.
