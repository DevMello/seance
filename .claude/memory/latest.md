# Current state (2026-08-17)

**v0.2.0 harness sweep built on top of shipped v0.1.0.** Twelve read-only
sources added after a six-agent research sweep; support matrix and skip
rationale documented in README + format-notes.md. v0.1.0's gate passed on a
fresh clone (VERIFICATION.md); the v0.2.0 gate section records the sweep's
verification. Local only — never pushed, no remote configured.

## What works, verified

- Scans 18 harness stores. On the dev machine `seance list` finds ~120 real
  sessions (claude 48, vscode 46, copilot 19, gemini 9) — the vscode source is
  live-verified against ~100 real VS Code Copilot Chat files.
- New sources (all read-only, each with fixture + parser test): vscode, cline
  (3 generations), roo, kilo (legacy), continue, opencode (legacy JSON), goose
  (legacy JSONL), qwen, factory, openhands, kimi, gptme, aider (cwd-scoped).
- Transplant from new sources works: roo fixture → claude store verified
  (munged dir + fresh uuid + resume command).
- Transplant targets unchanged: claude / codex / pi.

## Environment facts that shaped verification

- This machine has `claude`, `gemini`, `copilot`, VS Code on PATH; **no codex,
  pi, or any of the new harnesses' binaries**. New-source parsers are
  source-verified (vendor repos / production community parsers) + fixture
  round-tripped; vscode additionally live-verified. Antigravity is installed
  but its conversations are encrypted .pb (verified locally) → skipped.
- Nested `claude -p` cannot auth; use the lookup-before-auth differential.

## Last changes

- v0.2.0 sweep: 12 new source packages, taskdir shared parser,
  scanutil.PathFromFileURI, registry wiring with per-GOOS store roots
  (goose/gptme), README support matrix + skip list, SPEC v0.2.0 addendum.
- ROADMAP.md added (commit 63b06b5): every unsupported harness marked with a
  status (needs-verification / blocked: sqlite|encrypted|cloud / watchlist)
  and its unblock condition, plus future targets and engine work. Keep it in
  sync with pending_tasks.md.
- Session lessons recorded: gitattributes last-match-wins reclaimed markdown
  fixtures (*.md text after testdata/** -text — fixed, rule now last);
  PowerShell `| Select-Object -First N` kills the upstream's exit code
  (re-measure unpiped); conflicting research reports on a closed format
  (Grok, Antigravity CLI) = skip signal, wait for local data.

## Next priorities (see pending_tasks.md for the full list)

1. Roo Code as a transplant target (listing rules verified — fs.watch adopts
   foreign task dirs; blocked on verifying resume-side ui_messages semantics).
2. Antigravity CLI + Grok Build readers when a local install exists to verify
   the conflicting schema reports.
3. Live codex/pi resume verification if those CLIs get installed.
4. Scan performance (whole-file parse per Scan; ~120 sessions is still fine).
