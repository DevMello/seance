# Pending / candidate next work

Nothing here is committed scope — SPEC v0.1.0 is done. Ordered by value.

1. **Live codex/pi resume verification** — the moment either binary lands on
   this machine, transplant a session and run `codex resume <id>` /
   `pi --session <id>` for real; upgrade VERIFICATION.md from rule-verified to
   live-verified. (Codex requires auth; even reaching its picker/loader is
   evidence.)
2. **OpenCode read source** — layout researched (storage/session/<projectID>/
   ses_*.json + message/ + part/; recent builds add SQLite). Not installed
   here; needs local data or careful web re-verification. Highest-churn store
   of the lot.
3. **Scan performance** — header-only fast path for list (title/cwd/count via
   bounded head-scan), full parse stays in Load. Only needed if stores grow
   well past ~100 sessions.
4. **Resume-command quoting polish** — emit PowerShell-friendly single-backslash
   quoting on Windows instead of `%q` doubled backslashes.
5. **Gemini as transplant target** — requires safely exercising the
   projects.json slug-ownership handshake against a real gemini binary in a
   throwaway HOME. Feasibility rated moderate in research; do NOT attempt
   without live verification.
6. **Cursor / Antigravity / Cline as read sources** — unresearched.
7. **TUI niceties** — multi-select batch port was scoped out of v0.1.0; a
   per-harness filter toggle; preview search.
8. **Watch for casr/vendor absorption** — if Codex `/import` grows sources or
   casr ships a browser UI, revisit positioning in product.md.
