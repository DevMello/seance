# Dev rules — read before touching code

## Hard invariants (breaking these breaks the product's promise)

1. **Sources are read-only.** Scanners and loaders never write, rename, or touch
   files in any harness store. Transplant writers only ever CREATE new files, with
   `O_CREATE|O_EXCL` and a freshly generated id — never overwrite, never reuse an
   existing session id.
2. **Parsers skip, they don't crash** — a corrupt line, unknown record type, or
   unknown field must never take down a scan (mirrors every harness's own reader).
   BUT: after every scan loop you MUST check `sc.Err()` and return it — an
   oversized line (>32MiB token cap) or read error otherwise truncates a
   transcript silently, and a truncated transplant is worse than a failed one.
   All five parsers do this; keep it that way in new ones.
3. **No harness SQLite.** Codex `state_5.sqlite` read-repairs itself from the
   JSONL; Copilot's `session-store.db` is bypassed via `session-state/` dirs.
   Adding a SQLite driver dependency to write one is explicitly out of scope.
4. **Written files must satisfy the target's listing rules exactly** (see
   format-notes.md). If you change a writer, re-verify against the rules AND the
   round-trip test through our own parser for that harness.
5. **No network at runtime.** Ever.

## Repo mechanics

- `.gitignore` binary ignores must stay **root-anchored** (`/seance`, not
  `seance`) — a bare name matches the `cmd/seance/` DIRECTORY and silently
  untracks the CLI. This actually happened; the fresh-clone gate caught it.
- `testdata/**` is marked `-text` in `.gitattributes` — fixtures must stay
  byte-exact; never let autocrlf rewrite them. New fixture dirs inherit this;
  don't add fixtures outside `testdata/`.
- Dependencies: exactly three (bubbletea, bubbles, lipgloss), pinned via
  go.mod/go.sum. Adding a dependency needs a strong reason; prefer stdlib
  (uuid gen, YAML-subset parsing are hand-rolled deliberately).
- Commit style: conventional commits, imperative mood, small checkpoints.
  Commits are authored solely by the configured human identity — never add
  Co-Authored-By, "Generated with" footers, or any AI attribution.

## Testing rules

- Every parser change: fixture test asserting counts, roles, title, cwd, model.
- Every writer change: round-trip test (write → Scan → Load → compare) PLUS
  raw-line assertions for the target's load-bearing fields.
- Fixtures contain deliberately corrupt lines — keep them; they're the
  skip-don't-crash regression.
- The verification gate (fresh clone → README-literal build → test → DoD walk →
  break-it battery) reruns IN FULL after any failure. Results go to
  VERIFICATION.md with observed outputs, never "should work".
- TUI changes: rerun the ConPTY keystroke driver (see source-map.md) — TUI code
  has no unit tests; the driver is its verification.
