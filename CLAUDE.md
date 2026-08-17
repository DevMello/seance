# CLAUDE.md — seance

seance is a Go TUI + CLI that scans every AI coding agent session store on the
machine — 18 harnesses: Claude Code, Codex CLI, pi, Gemini CLI, Copilot CLI,
VS Code Copilot Chat, Cline, Roo Code, Kilo Code (legacy), Continue, OpenCode
(legacy), Goose (legacy), Qwen Code, Factory Droid, OpenHands, Kimi Code,
gptme, aider — previews transcripts, and continues any session in another
harness by writing the target's **native** session file into its own store
(targets: claude, codex, pi) so the target's own `--resume` picks it up.
Skipped harnesses (Cursor, Windsurf, Antigravity, ...) are skipped for
documented reasons — ROADMAP.md tracks every unsupported tool with its status
and unblock condition; read it and format-notes.md before re-litigating one.

## Read the memory first

`.claude/memory/MEMORY.md` is the index. Minimum before coding:
[latest.md](.claude/memory/latest.md) (state + priorities),
[dev_rules.md](.claude/memory/dev_rules.md) (invariants),
[format-notes.md](.claude/memory/format-notes.md) (the harness format research
everything is built on). Deep dives: design-decisions.md, product.md,
source-map.md. Also: SPEC.md (scope contract, runnable DoD) and
VERIFICATION.md (gate procedure + last observed results).

## Commands

```bash
go build -o seance.exe ./cmd/seance   # build (POSIX: -o seance)
go test ./...                         # full suite; golden fixtures in testdata/stores/
go vet ./...
./seance.exe                          # TUI
./seance.exe list --json              # scriptable surface used by tests/verification
./seance.exe show <harness>:<idprefix>
./seance.exe port <harness>:<idprefix> --to claude|codex|pi
./seance.exe export <harness>:<idprefix> -o out.md
# point any harness at a fixture/alternate store (repeatable):
./seance.exe list --store codex=testdata/stores/codex
```

## Architecture in one paragraph

`internal/harness/<name>` packages each implement Source (StorePresent / Scan /
Load / ResumeCmd) and, for claude+codex+pi, Target (Write). Everything flows
through the neutral IR in `internal/model` (Session metadata + flattened
Message list; tool calls become text, thinking is dropped). `internal/harness`
is the registry (DefaultSet with env/`--store` overrides and per-GOOS roots,
ScanAll, Find by `harness:idprefix`). `cmd/seance` is the CLI; `internal/tui`
is a bubbletea shell over the same registry; `internal/scanutil` (line
scanner, file-URI paths, folding), `internal/harness/taskdir` (Anthropic-style
content blocks shared by the Cline family + Factory) and `internal/uid`
(uuid v4/v7) are shared. Full map: `.claude/memory/source-map.md`.

## Non-negotiable invariants (details in dev_rules.md)

1. Harness stores are **read-only**; transplant only creates new files
   (`O_EXCL`, fresh id). Never touch harness SQLite. No runtime network.
2. Parsers skip bad lines but **must check `sc.Err()`** after every scan loop —
   silent transcript truncation is the worst failure mode.
3. Written files must satisfy the target's listing rules in format-notes.md
   exactly; every writer change needs the raw-line assertions AND round-trip
   test updated.
4. `testdata/**` is byte-exact (`.gitattributes -text`); binary ignores in
   `.gitignore` stay root-anchored (`/seance` — bare `seance` once swallowed
   `cmd/seance/`).
5. Conventional commits, human identity only, no AI attribution trailers.

## Verifying changes

Tests cover parsers/writers/registry; the TUI is verified by a ConPTY keystroke
driver (recipe in source-map.md). Claude-side transplants can be live-verified
without tokens via the lookup-before-auth differential (format-notes.md).
Before calling any release done, rerun the full fresh-clone gate exactly as
VERIFICATION.md describes — it caught a shipping-blocker last time.

## Environment notes (this machine)

`claude`, `gemini`, `copilot`, VS Code (with ~100 real Copilot Chat sessions)
are installed; `codex` and `pi` are **not** (empty `~/.codex/sessions`
exists), nor are any of the v0.2.0 harnesses' binaries. Antigravity is
installed but its conversation store is encrypted (verified) — do not retry
parsing it without new information. Nested `claude -p` cannot auth from inside
a Claude Code session — use the differential, don't debug auth.
