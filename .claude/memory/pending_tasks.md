# Pending / candidate next work

Nothing here is committed scope — SPEC v0.1.0 + the v0.2.0 addendum are done.
Ordered by value. The public, exhaustive version of this list is ROADMAP.md at
the repo root (every unsupported harness with status + unblock condition);
keep the two in sync when either changes.

1. **Roo Code as transplant target** — write tasks/<uuidv7>/{history_item.json,
   api_conversation_history.json, ui_messages.json}; Roo's TaskHistoryStore
   fs.watches tasks/ and adopts foreign dirs live (source-verified). Blocked on
   verifying what ui_messages.json must contain for resume to behave; research
   pointers in format-notes.md. Would be the first non-CLI target.
2. **Live codex/pi resume verification** — the moment either binary lands,
   transplant and run `codex resume <id>` / `pi --session <id>` for real;
   upgrade VERIFICATION.md from rule-verified to live-verified.
3. **Antigravity CLI reader** — `~/.gemini/antigravity-cli/` reportedly keeps
   plain transcript_full.jsonl under brain/<uuid>/.system_generated/logs/, but
   two research passes disagreed on details and the store isn't on this
   machine. Verify against a real install before writing a parser.
4. **Grok Build reader** — plain files (~/.grok/sessions/<urlenc-cwd>/<id>/)
   but conflicting community accounts of chat_history.jsonl's record schema
   (type vs role keys, <user_query> unwrapping). Needs a local install.
5. **Open Interpreter 2026 as codex-variant** — the Rust rewrite stores Codex
   rollouts under ~/.openinterpreter; a renamed-root codex reader would work if
   the fork's rollout schema matches. Requires making codex.Harness name/root
   configurable and verifying schema drift.
6. **Shell-out read/write for SQLite-era OpenCode and Goose** — both ship
   sanctioned CLIs (`opencode session list/export/import`, `goose session
   list/export/import`; goose even imports claude/codex/pi files natively).
   A different mechanism than file parsing — design decision needed.
7. **Scan performance** — header-only fast path for list. Matters sooner now:
   vscode chat files reach 10MB and ~120 sessions parse on every list.
8. **Resume-command quoting polish** — PowerShell-friendly quoting instead of
   %q doubled backslashes.
9. **Gemini as transplant target** — projects.json slug-ownership handshake;
   do NOT attempt without live verification.
10. **TUI niceties** — multi-select batch port; per-harness filter toggle;
    preview search. With 18 sources a harness filter is now genuinely useful.
11. **Watch for absorption** — casr grows providers; Codex `/import` grows
    sources; goose already imports claude/codex/pi natively. Revisit
    product.md positioning if a vendor ships a unified browser.
