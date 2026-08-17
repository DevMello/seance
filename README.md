# seance

**Every session, any harness.** seance is a terminal UI that finds every AI coding agent
session stored on your machine — Claude Code, Codex CLI, pi, Gemini CLI, Copilot CLI,
VS Code Copilot Chat, Cline, Roo Code, Continue, OpenCode, Goose, Qwen Code, Factory
Droid, OpenHands, Kimi Code, gptme, aider and more — and lets you continue any of them
in the harness of your choice.

Hit your Claude quota mid-task? Open the same conversation in Codex. Found an old Codex
session you want to keep going in pi? seance converts the transcript into the target
harness's native session format and drops it into that harness's own store, so the
target's own `--resume` picks it up as if the conversation had always lived there.

```
seance                       # the TUI: browse, preview, continue
seance list                  # every session on this machine, newest first
seance list --json           # the same, machine-readable
seance show codex:0198a7e2   # print a transcript (ids accept unique prefixes)
seance port codex:0198a7e2 --to claude    # continue a Codex session in Claude Code
seance export pi:0198a7e0 -o session.md   # transcript as markdown
```

## What it reads

| Harness | Store | Support |
|---|---|---|
| Claude Code | `~/.claude/projects/` | read + transplant target |
| Codex CLI | `~/.codex/sessions/` (honors `CODEX_HOME`) | read + transplant target |
| pi | `~/.pi/agent/sessions/` (honors `PI_CODING_AGENT_DIR`) | read + transplant target |
| Gemini CLI | `~/.gemini/tmp/` (current JSONL and legacy JSON chats) | read only |
| Copilot CLI | `~/.copilot/session-state/` | read only |
| VS Code Copilot Chat | `<config>/Code/User/workspaceStorage/*/chatSessions/` | read only |
| Cline | `~/.cline/data/` + VS Code globalStorage (all three storage generations) | read only |
| Roo Code | VS Code globalStorage `rooveterinaryinc.roo-cline/tasks/` | read only |
| Kilo Code | VS Code globalStorage `kilocode.kilo-code/tasks/` (≤4.x; 7.x is SQLite) | read only |
| Continue | `~/.continue/sessions/` (honors `CONTINUE_GLOBAL_DIR`) | read only |
| OpenCode | `~/.local/share/opencode/storage/` (pre-v1.2 JSON; v1.2+ is SQLite) | read only |
| Goose | `<data>/goose/sessions/*.jsonl` (pre-v1.10; later is SQLite) | read only |
| Qwen Code | `~/.qwen/projects/*/chats/` | read only |
| Factory Droid | `~/.factory/{sessions,projects}/` | read only |
| OpenHands CLI | `~/.openhands/conversations/` (honors `OPENHANDS_PERSISTENCE_DIR`) | read only |
| Kimi Code | `~/.kimi-code/sessions/` (honors `KIMI_CODE_HOME`) | read only |
| gptme | `<data>/gptme/logs/` (honors `GPTME_LOGS_HOME`) | read only |
| aider | `./.aider.chat.history.md` (per-repo; run seance in the repo, or `--store aider=<repo>`) | read only |

Sources are strictly read-only. Transplanting only ever creates a new file in the
target harness's store; nothing is modified or deleted, and no network is touched.

## What it deliberately skips, and why

seance only parses formats it can verify, and never touches a harness's SQLite
database (they are often WAL-locked by a running app, and corrupting another tool's
index is the one unforgivable failure). That rules out, as of August 2026:

- **Cursor** — IDE chats and the `cursor-agent` CLI both live in SQLite
  (`state.vscdb` / content-addressed protobuf blobs in `store.db`). No plain files.
- **Windsurf Cascade** — conversation payloads are encrypted/obfuscated protobuf;
  even dedicated indexers ship without Windsurf support.
- **Google Antigravity** — IDE conversation bodies are encrypted `.pb` blobs
  (confirmed against a real local install: high-entropy from byte 0), indices in
  SQLite. The CLI reportedly keeps plain JSONL transcripts, but reports conflict
  and it could not be verified here — revisit when a local install exists.
- **Crush** — per-project SQLite (`.crush/crush.db`), no plain transcripts at all.
- **Amp** — threads are cloud-side (ampcode.com); local files hold only pointers.
- **Amazon Q / Kiro CLI** — SQLite only (`data.sqlite3`), plain files only via manual `/save`.
- **Zed** — `threads.db` SQLite with binary blob content.
- **Warp** — undocumented SQLite.
- **OpenClaw** — SQLite-authoritative since 2026, and it is an assistant gateway
  rather than a coding harness.
- **Grok Build (xAI)** — plain files exist, but the transcript schema is closed-source
  and community accounts of it disagree; unverifiable today.
- **Rovo Dev, JetBrains Junie, Kiro IDE, Trae** — layouts only partially documented
  (mutable provider-shaped blobs, per-IDE cache paths, or vscdb storage).
- **Hermes, Open Interpreter, MiMo, CodeBuddy, Qoder, and the long tail** — SQLite
  current-gen, dormant, or undocumented; not worth an unverifiable parser.

The OpenCode, Goose, and Kilo entries above read the plain-file generations those
tools shipped before migrating to SQLite — old sessions stay browsable even though
each vendor's current format is out of reach.

Every unsupported tool is tracked in [ROADMAP.md](ROADMAP.md) with a status
(`needs-verification`, `blocked: sqlite/encrypted/cloud`, `watchlist`) and the
concrete condition that would unblock it.

## Install

Requires Go 1.25+.

```
go build -o seance.exe ./cmd/seance     # Windows
go build -o seance ./cmd/seance         # macOS / Linux
```

Then put the binary somewhere on your PATH, or run it in place.

Developed and verified on Windows; the store-location and path-munging logic is
OS-neutral and macOS/Linux layouts use the same relative paths under `~`.

## The TUI

- type to filter (`/`), arrows or `j`/`k` to move
- `enter` — preview the full transcript
- `c` — continue: resume natively, transplant into Claude Code / Codex / pi, and
  launch the target harness right there (`L`) if it is installed
- `e` — export the transcript to markdown
- `q` — quit

## How transplanting works

seance parses the source session into a neutral transcript, then writes the target's
native format:

- **Claude Code**: `<uuid>.jsonl` in the munged project directory, with the uuid/parent
  chain, `last-prompt` and `custom-title` records the picker reads. `claude --resume
  <id>` finds it from the session's project directory.
- **Codex CLI**: a `rollout-<ts>-<uuid>.jsonl` under the dated tree, with `session_meta`
  (`source:"cli"`, id matching the filename) and the preview-bearing `user_message`
  event the picker requires. `codex resume <id>` loads it; the picker lists it from the
  session's cwd.
- **pi**: a v3 session file in the encoded-cwd directory with a proper `id`/`parentId`
  entry chain. `pi --session <id>` (or `pi -c`) continues it.

Tool calls and their outputs are folded into text (capped per message) so the target
model keeps the context without any harness-specific tool semantics; a one-line
provenance preamble tells the model where the conversation came from. Session ids are
freshly generated — an import never collides with or overwrites an existing session.

## Scope and honesty notes

- Transplant **into** Gemini/Copilot is deliberately not supported (Gemini requires a
  slug-registry ownership handshake; Copilot requires coordinated SQLite writes).
  The read-only sources above are read-only for similar reasons: their pickers
  index sessions in ways seance cannot safely satisfy (SQLite indices, strict SDK
  validation, or unverified resume semantics).
- Codex sessions written before rust-v0.33 (September 2025) and `.jsonl.zst` compressed
  rollouts are skipped.
- Some resume commands are approximations where the harness has no resume-by-id:
  VS Code-family sources open the workspace (the session is then in the panel's
  history), `cn --resume` reopens Continue's newest session, and
  `aider --restore-chat-history` reloads the repo's whole rolling log.
- Harness session formats are internal and move; seance targets the formats as of
  August 2026 (Claude Code 2.1.x, Codex rust-v0.147, pi session v3, Gemini v0.40.x,
  Copilot CLI 1.0.x, Cline 4.1.x, Roo 3.53, Continue 1.3.x, Qwen Code 0.2.x, and the
  legacy generations noted above). Parsers skip what they cannot read rather than
  crash, and check for silent truncation.

## Prior art

[casr](https://github.com/Dicklesworthstone/cross_agent_session_resumer) converts
sessions between many providers as a one-shot CLI; [SessionView](https://github.com/tyql688/cc-session)
browses many harnesses in a desktop GUI but resumes same-harness only; ccresume and
friends browse Claude Code only. seance's slice is the combination: one TUI that
browses everything and does native cross-harness continuation.

## License

MIT
