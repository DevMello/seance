# Roadmap

Every harness, IDE, or tool that seance does **not** support today, with why,
and what would unblock it. Grounded in the August 2026 research sweep
(condensed findings: `.claude/memory/format-notes.md`; product ranking:
`.claude/memory/pending_tasks.md`). Statuses:

- `[needs-verification]` — likely supportable, blocked only on confirming the
  format against a real install or an authoritative source.
- `[blocked: sqlite]` — the transcript or its index lives only in the
  harness's SQLite database, which seance never touches by policy.
- `[blocked: encrypted]` — payloads are encrypted or obfuscated on disk.
- `[blocked: cloud]` — sessions are not stored on the local machine.
- `[watchlist]` — researched but storage details are undetermined or the
  tool is dormant/niche; re-check when something changes.

## Read sources — likely next, pending verification

| Tool | Status | What we know / what unblocks it |
|---|---|---|
| Google Antigravity CLI (`agy`) | `[needs-verification]` | Reportedly plain JSONL transcripts under `~/.gemini/antigravity-cli/brain/<id>/.system_generated/logs/` plus a `history.jsonl` index — but two research passes disagreed on details and the store does not exist on the dev machine. Unblock: a real install to read. (The IDE is separately blocked, see below.) |
| Grok Build (xAI `grok`) | `[needs-verification]` | Plain per-session dirs (`~/.grok/sessions/<urlencoded-cwd>/<id>/` with `chat_history.jsonl` + `summary.json`), but community accounts of the record schema conflict (`type` vs `role` keys, `<user_query>` wrapping). Unblock: a real install to read. |
| VS Code Insiders / VSCodium Copilot Chat | `[needs-verification]` | Same `chatSessions` format seance already parses, different roots (`Code - Insiders/User`, `VSCodium/User`). Cheap win: multi-root the vscode source the way cline already is. Unblock: confirming Copilot Chat actually runs and persists there. |
| Open Interpreter (2026 Rust rewrite) | `[needs-verification]` | It is a Codex fork storing standard rollout JSONL under `~/.openinterpreter/sessions/` (`INTERPRETER_HOME`). Could reuse seance's codex parser with a renamed root and name. Unblock: verifying the fork's rollout schema hasn't drifted from the codex parser's expectations. |
| Rovo Dev CLI (Atlassian) | `[needs-verification]` | `~/.rovodev/sessions/<uuid>/` with `metadata.json` (title/workspace) + `session_context.json` (transcript) — layout is docs-verified but the transcript schema is unpublished and mutable. Unblock: a real install to read. |
| JetBrains Junie / AI Assistant | `[needs-verification]` | Plain `chain-<id>.json` + event files in per-IDE caches (`~/.cache/JetBrains/<IDE>/projects/<p>/matterhorn/.matterhorn/`). Complications: one store per IDE product+version, history breaks when projects move, undocumented schema (community exporters exist). Unblock: schema verification + a sane multi-IDE discovery strategy. |
| Kiro IDE (AWS) | `[needs-verification]` | Plain JSON session dirs reported (`~/.kiro/sessions/` on Windows, `globalStorage/kiro.kiroagent` on macOS) but format only partially documented, with a breaking migration at 1.0. Unblock: a real install to read. |
| Kimi CLI (legacy `~/.kimi`) | `[watchlist]` | The deprecated Python predecessor of Kimi Code (supported). Only worth it if users ask. |
| Mistral Vibe | `[watchlist]` | Local saved sessions exist (config under `~/.vibe/`), exact path/format undocumented. |
| Neovate Code (Ant) | `[watchlist]` | Session log files confirmed to exist, path/format unverified (likely `~/.neovate`). |
| CodeBuddy Code (Tencent) | `[watchlist]` | Claims all conversations saved locally (`~/.codebuddy/`, likely Claude-Code-like layout), unverified. |
| iFlow CLI | `[watchlist]` | `~/.iflow/conversations/` confirmed as a path; format unverified (Gemini CLI lineage). |
| gptme legacy paths / Plandex / SWE-agent / trae-agent | `[watchlist]` | Plandex keeps plans in its own server DB; SWE-agent and trae-agent write per-run trajectory files that are not resumable conversations. |
| Xcode 26 Coding Intelligence | `[watchlist]` | Has local per-project conversation history; storage path undocumented, macOS-only. |
| Codebuff / Forge / Nanocoder / VT Code / Groq Code CLI / Kode / open-codex | `[watchlist]` | Storage undetermined; small install bases. Kode and open-codex are Claude-Code/Codex forks — if they keep the parent layouts, renamed-root reuse applies. |
| Gemini Code Assist / Zencoder / Tabnine / Refact / Blackbox | `[watchlist]` | IDE extensions with cloud/account-side or undocumented session storage. |
| PearAI / Cody / Void | `[watchlist]` | Wound down or deprecated; legacy installs only. |

## Read sources — blocked by policy or by the vendor

| Tool | Status | Detail |
|---|---|---|
| Cursor (IDE) | `[blocked: sqlite]` | Chats and the history index live in live-WAL `state.vscdb` (`cursorDiskKV` JSON blobs, index migrated again at 3.0). No plain transcript files exist. Would require relaxing the no-SQLite rule to snapshot-copy reads. |
| Cursor CLI (`cursor-agent`) | `[blocked: sqlite]` | Messages live in a content-addressed protobuf Merkle graph inside `store.db`; the plain transcript JSONL is an incomplete fallback. |
| Windsurf Cascade | `[blocked: encrypted]` | `~/.codeium/windsurf/cascade/*.pb` payloads are encrypted/obfuscated; the most serious community indexer ships without Windsurf support. Also drifting cloud-side (Devin). |
| Google Antigravity IDE | `[blocked: encrypted]` | Conversation `.pb` bodies verified encrypted against the real local install (high-entropy from byte 0); both history indices live in `state.vscdb`. If support ever comes it will be via the CLI store above, or the vendor's own IDE→CLI import. |
| Crush (Charmbracelet) | `[blocked: sqlite]` | Per-project `.crush/crush.db` only; no plain transcripts, no import command. |
| Amazon Q Developer CLI / Kiro CLI | `[blocked: sqlite]` | Single `conversations` k/v table in `data.sqlite3`; plain files exist only as manual `/save` exports. |
| Zed agent panel | `[blocked: sqlite]` | `threads.db` with binary/compressed blob content — doubly opaque. |
| Warp / Warp Agent CLI | `[blocked: sqlite]` | Conversations persist locally but in undocumented SQLite (`warp.sqlite`). |
| Hermes Agent (Nous) | `[blocked: sqlite]` | Canonical store is `~/.hermes/state.db`; legacy JSONL no longer written. |
| OpenClaw | `[blocked: sqlite]` | SQLite-authoritative since 2026; also an assistant gateway (sessions keyed by channel, not project) — poor fit even if readable. |
| Kilo Code 7.x | `[blocked: sqlite]` | `~/.local/share/kilo/kilo.db` (opencode fork). Legacy ≤4.x dirs are already supported. |
| OpenCode ≥1.2 / Goose ≥1.10 | `[blocked: sqlite]` | Current generations are SQLite; the pre-migration plain-file generations are already supported. The credible future path is sanctioned CLI shell-outs (see below), not file parsing. |
| Amp (Sourcegraph) | `[blocked: cloud]` | Threads live on ampcode.com; local files hold only last-thread pointers and credentials. |
| Google Jules / Copilot Workspace / Devin cloud | `[blocked: cloud]` | No local transcript store at all. |
| Devin CLI | `[watchlist]` | Local mode exists but on-disk transcript location/format is undocumented. |
| Snowflake CoCo | `[watchlist]` | Docs say only "session IDs and metadata may be stored locally". |
| Qoder (Alibaba) / Trae IDE (ByteDance) / Baidu Comate Zulu / Qodo Command | `[watchlist]` | Cloud-account-backed, vscdb-style, or undocumented storage. |

## Transplant targets (write support)

| Target | Status | Detail |
|---|---|---|
| Roo Code | `[needs-verification]` — top candidate | Listing rules are source-verified: Roo fs-watches `tasks/` and adopts foreign dirs live, and its writes are lockfile-atomic. Blocked only on verifying what `ui_messages.json` must contain for resume to behave. Would be seance's first non-CLI target. |
| Goose | `[needs-verification]` | `goose session import` natively accepts claude/codex/pi session files — a sanctioned write path with no SQLite contact. Requires a shell-out mechanism (design decision: targets that exec the harness binary). |
| OpenCode | `[needs-verification]` | `opencode import` (run in the target project dir) upserts a session from the documented export JSON shape. Same shell-out design decision as Goose. |
| Qwen Code | `[watchlist]` | Claude-style uuid/parentUuid chain with Gemini content shapes — moderate effort, but resume-time validation (writer leases, transcript hashing) needs study. |
| Gemini CLI | `[watchlist]` | Requires the projects.json slug-ownership handshake; do not attempt without live verification against a throwaway HOME. |
| Cline | `[watchlist]` | Legacy path (taskHistory.json append) and SDK manifest drop are both documented to be picked up, but the store is mid-rewrite (4.x) — high churn risk for a writer. |

## Engine / UX improvements

- **Live codex/pi resume verification** the moment either binary lands on
  this machine (upgrades VERIFICATION.md from rule-verified to live-verified).
- **Scan performance**: header-only fast path for `list`; matters now that
  vscode chat files reach 10MB and stores exceed 100 sessions.
- **Shell-out source/target mechanism**: a second kind of Source/Target that
  execs a harness's own CLI (`opencode export`, `goose session export`,
  `crush session show --json`) instead of parsing files — the only honest way
  into the SQLite-era stores. Needs a deliberate design pass (process cost,
  binary presence, output stability).
- **Resume-command quoting**: PowerShell-friendly quoting instead of `%q`
  doubled backslashes.
- **TUI**: per-harness filter toggle (genuinely useful at 18 sources),
  multi-select batch port, preview search.
- **Watch for absorption**: casr adding providers, Codex `/import` adding
  sources, goose already importing claude/codex/pi natively — revisit
  positioning if a vendor ships a unified browser.
