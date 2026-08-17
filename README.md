# seance

**Every session, any harness.** seance is a terminal UI that finds every AI coding agent
session stored on your machine — Claude Code, Codex CLI, pi, Gemini CLI, GitHub Copilot
CLI — and lets you continue any of them in the harness of your choice.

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

Sources are strictly read-only. Transplanting only ever creates a new file in the
target harness's store; nothing is modified or deleted, and no network is touched.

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
- Codex sessions written before rust-v0.33 (September 2025) and `.jsonl.zst` compressed
  rollouts are skipped.
- Harness session formats are internal and move; seance targets the formats as of
  August 2026 (Claude Code 2.1.x, Codex rust-v0.147, pi session v3, Gemini v0.40.x,
  Copilot CLI 1.0.x). Parsers skip what they cannot read rather than crash.

## Prior art

[casr](https://github.com/Dicklesworthstone/cross_agent_session_resumer) converts
sessions between many providers as a one-shot CLI; [SessionView](https://github.com/tyql688/cc-session)
browses many harnesses in a desktop GUI but resumes same-harness only; ccresume and
friends browse Claude Code only. seance's slice is the combination: one TUI that
browses everything and does native cross-harness continuation.

## License

MIT
