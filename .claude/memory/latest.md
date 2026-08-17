# Current state (2026-08-16)

**v0.1.0 shipped.** Verification gate passed on a fresh clone at commit `72ef4c5`
(see VERIFICATION.md for observed outputs). Working tree clean, 8 commits, local
only — never pushed, no remote configured.

## What works, verified

- Scans 5 harness stores; on the dev machine it finds ~75 real sessions
  (claude 47, copilot 19, gemini 9; codex store empty, pi not installed).
- Transplant into claude / codex / pi writes files that satisfy each target's
  source-verified listing rules; the claude direction was verified live against
  the real `claude` 2.1.161 binary (native discovery proven via the
  lookup-before-auth differential — see format-notes.md).
- TUI walked under a real ConPTY (keystroke driver); CLI break-it battery all
  legible with correct exit codes.

## Environment facts that shaped verification

- This machine has `claude`, `gemini`, `copilot` on PATH; **no `codex`, no `pi`**
  (`~/.codex/sessions` exists but is empty). Codex/pi transplants are therefore
  rule-verified + round-tripped, not live-resumed. If either binary appears,
  running a live resume of a transplanted session is the top verification upgrade.
- Nested `claude -p` cannot auth (child of a Claude Code session); do not burn
  time on it — use the differential in format-notes.md instead.

## Last changes

- Review fixes: flags-before-command promotion, `sc.Err()` checks in all five
  parsers, BOM stripping in the shared scanner.
- Gate-restart fix: `.gitignore` root-anchoring (`/seance` — a bare `seance`
  ignored the whole `cmd/seance/` directory).

## Next priorities (see pending_tasks.md for the full list)

1. Live `codex resume` / `pi --session` verification if those CLIs get installed.
2. OpenCode as a read source (layout researched, not installed here).
3. Scan performance: parsers currently read whole files during Scan; fine at ~75
   sessions, lazy header-scan is the obvious optimization if stores grow.
