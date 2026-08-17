# Source map

## Layout and data flow

```
cmd/seance/main.go        CLI: subcommand dispatch (list/show/port/export/version/help),
                          interleaved flag parsing (flags before OR after positionals,
                          leftover positional promoted to command), table/JSON output.
                          Bare `seance` -> tui.Run.
internal/model/           Session (metadata) + Message (Role/Tool/Text/Time). The IR.
internal/harness/         Registry: Source + Target interfaces, DefaultSet (real store
                          roots + env overrides + --store overrides), ScanAll (per-store
                          errors collected, never fatal), Find ("harness:idprefix",
                          unique-prefix), Installed (exec.LookPath).
internal/harness/claude/  Scan/Load/Write + MungeCwd. Title: custom-title > ai-title >
                          first real user msg. Skips metadata-only files.
internal/harness/codex/   Scan/Load/Write. WalkDir over dated tree; response_items
                          canonical, event_msg for title; last turn_context = model.
internal/harness/pi/      Scan/Load/Write + EncodeCwd. Header-first enforcement;
                          session_info = title.
internal/harness/gemini/  Scan/Load (read-only). Both generations; $set patches;
                          same-id re-emission dedup (records deduped BEFORE extraction);
                          projects.json reverse map + .project_root fallback for cwd.
internal/harness/copilot/ Scan/Load (read-only). workspace.yaml hand parser (first-colon
                          split, so drive-letter values survive) + events.jsonl.
internal/harness/vscode/  Read-only. workspaceStorage/*/chatSessions/*.json; cwd from
                          workspace.json folder URI; stream-order part walk (text chunks
                          accumulate, tools flush). Live-verified on this machine.
internal/harness/cline/   Read-only, MULTI-ROOT (Roots []string): tasks/ (gen1+gen2) +
                          sessions/ SDK manifests (gen3). taskHistory.json for titles.
internal/harness/roo/     Read-only. tasks/<uuid>/ with history_item.json metadata;
                          skips _/. entries. Write target is feasible — see pending.
internal/harness/kilo/    Read-only, legacy <=4.x only (7.x = SQLite skip). Roo layout
                          minus history_item.json; titles from first user msg.
internal/harness/continue/ Package continuedev (dir named after the harness; "continue"
                          is a Go keyword). sessions/*.json + sessions.json index for
                          created-at. No timestamps in session files -> mtime.
internal/harness/opencode/ Read-only, LEGACY generation only (v1.2+ = SQLite skip).
                          Three-level join: session/ -> message/ -> part/ dirs.
internal/harness/goose/   Read-only, LEGACY .jsonl only (v1.10+ = SQLite skip).
                          Line 1 metadata, then role/created/content-block lines.
internal/harness/qwen/    Read-only. projects/*/chats/*.jsonl (+archive/), claude-style
                          records with Gemini Content parts; custom_title subtype wins;
                          user records with any subtype skipped.
internal/harness/factory/ Read-only. {sessions,projects}/<dashed-cwd>/*.jsonl typed
                          events; session_start flat AND nested variants; model from
                          message or .settings.json sidecar. Dedup across buckets.
internal/harness/openhands/ Read-only. conversations/<hex32>/events/event-*.json;
                          MessageEvent only; no cwd/model in the stream.
internal/harness/kimi/    Read-only. sessions/wd_*/<session_id>/state.json +
                          agents/main/wire.jsonl (context.append_message = transcript;
                          turn.prompt would double-count).
internal/harness/gptme/   Read-only. <logs>/<name>/conversation.jsonl + config.toml
                          workspace key; dir name = id = resume key; hides tmp/test-*.
internal/harness/aider/   Read-only, root = CWD by default (no central store). Splits
                          .aider.chat.history.md at chat-started headers; #### = user,
                          > = tool, bare = assistant.
internal/harness/taskdir/ Shared: Anthropic-style message arrays + ContentMessages
                          (string-or-blocks) used by cline/roo/kilo/factory.
internal/scanutil/        NewScanner (64KB..32MiB buffer, BOM strip; callers MUST check
                          sc.Err()), Truncate/TruncateRaw/CompactJSON, FoldTool (2000-char
                          tool fold).
internal/uid/             UUID v4 + v7 (48-bit ms timestamp), stdlib-only.
internal/export/          Markdown renderer (header + User/Assistant sections, tool
                          fences, system italics).
internal/tui/             bubbletea app. Screens: browse (filter textinput + windowed
                          list) -> preview (viewport) -> menu (resume/port/export with
                          install-state tags) -> result (paths + resume cmd + L launch
                          via tea.ExecProcess). No unit tests: verified via ConPTY driver.
testdata/stores/<h>/      Golden fixtures, one realistic store per harness, including
                          corrupt lines (claude, codex), metadata-only sessions (claude
                          queue-only file, copilot no-events dir), both gemini
                          generations. Byte-exact via .gitattributes -text.
```

Every parser has the shape `parseFile/parseDir(path, withMsgs) (*parsed, error)`:
`(nil, nil)` = not a session (skip silently), error = real failure (Scan skips the
file, Load surfaces it). Writers all follow `Write(title, cwd, srcHarness, msgs)
-> WriteResult{Path, SessionID, Cwd, ResumeCmd}`.

## How to add a read harness

1. `internal/harness/<name>/` with `New(root)`, `Name`, `StorePresent`, `Scan`,
   `Load`, `ResumeCmd` (return cwd + argv).
2. Wire into `harness.DefaultSet` (root + env override) and `SourceNames`
   (display order). Add to `TargetNames` only with a Write + round-trip test.
3. Fixture store under `testdata/stores/<name>/` incl. one corrupt/edge case;
   test asserting counts/roles/title/cwd/model; bump the expected counts in
   `internal/harness/harness_test.go` TestScanAllFixtures.
4. Check `sc.Err()` after any scan loop (dev_rules.md rule 2).

## Verification tooling

- Gate procedure + observed results: VERIFICATION.md. Gate = fresh clone to
  scratch → README-literal build → `go test ./...` → DoD walk → break-it → clean.
- TUI driver: ~80-line Go program using `github.com/UserExistsError/conpty`
  (lives in scratch during gates, not in the repo): starts seance under a
  120x40 ConPTY, sends `j j ⏎ esc c esc / gemini esc q`, greps captured output
  for styled strings ("Continue session", "Resume in claude (native)", ...).
  `TUI_CHECKS=empty` variant checks the all-stores-empty state. Rebuild it from
  this description when needed.
- Live claude discovery proof: the three-way differential in format-notes.md.

## Known warts (accepted, not bugs)

- `printResume`/`resumeLine` use `%q` so Windows paths render as
  `cd "D:\\Projects\\demo"` — doubled backslashes work in PowerShell/cmd but
  look odd. Cosmetic.
- `seance list --store x=...` still scans the OTHER harnesses' real stores
  (override is per-harness, by design).
- Gemini cwds can be lowercase (`d:\projects\demo`) because gemini lowercases
  registry keys; NTFS resolves case-insensitively so transplants from gemini
  sessions still land in dirs the targets find (review-verified).
