# Harness format notes (condensed research, source-verified Aug 2026)

Full citations live in the package doc comments and `.builder/runs/2026-08-16.md`.
Formats are internal and churn — re-verify against harness source before relying
on anything here for a NEW feature.

## Claude Code (2.1.x) — verified against 29k local records + live probes
- Store: `~/.claude/projects/<munged-cwd>/<sessionId>.jsonl`. Munge: every char
  not `[A-Za-z0-9-]` → `-` (lossy; underscores too). Dir derives from session's
  STARTING cwd.
- **The filename uuid is the resume lookup key**; inner `sessionId`/`cwd` fields
  are ignored by lookup. Discovery is cwd-scoped via the munged dir name.
- Load-bearing minimum per record: `type` (user/assistant), `message`
  ({role, content}), `timestamp` (ISO-8601 Z) — a file with no timestamps is
  NOT found. Everything else (uuid chain, version, gitBranch...) is fidelity,
  not discovery.
- Titles: `custom-title` > `ai-title` sidecar records; picker also reads
  `last-prompt`. Resume APPENDS to the same file (no fork by default;
  `--fork-session` opts in). `<synthetic>` is the accepted model value for
  non-API records.
- Content: string OR block array; blocks text / tool_use / tool_result /
  thinking. `isMeta` = command expansions; `isCompactSummary` = post-compaction
  summary; `compact_boundary` system records restart the parent chain
  (`parentUuid: null`, `logicalParentUuid` links back).
- **Nested-verification trick**: `claude -p --resume <id>` as a child of a
  Claude session always fails auth, but lookup runs BEFORE auth →
  "Not logged in" = session found+loaded; "No conversation found" = not found.
  Three-way differential (right id/right cwd, bogus id, wrong cwd) proves
  discovery with zero tokens.

## Codex CLI (rust-v0.147) — verified from openai/codex source
- Store: `$CODEX_HOME|~/.codex/sessions/YYYY/MM/DD/rollout-<YYYY-MM-DDTHH-MM-SS>-<uuid>.jsonl`
  (ts exactly 19 chars, dashes). Ids are UUIDv7 (sort-relevant).
- Every line: `{"timestamp","type","payload"}`. Types: session_meta,
  response_item, event_msg, turn_context, compacted (+ others).
- **Picker lists a file only if** head-scan finds (a) parseable session_meta AND
  (b) a non-empty preview from an `event_msg user_message`. Resume-by-id
  re-reads meta and requires `payload.id == filename uuid`.
- Writer rules: `source:"cli"` (default "vscode" also visible; exec/mcp hidden);
  omit `model_provider` (missing matches default) and `history_mode` (unknown
  values make the file UNREADABLE); omit `ordinal` (paginated-mode only);
  newline-terminate. `state_5.sqlite` read-repairs from the filesystem — never
  touch it. mtime = "updated" sort key.
- Reader: response_items are canonical for messages; event_msg user_message used
  for title only (legacy files persist BOTH → double-count risk). Skip `.zst`
  and pre-v0.33 headerless files.

## pi (session v3) — verified from earendil-works/pi source
- Store: `~/.pi/agent/sessions/--<encoded-cwd>--/<ts>_<id>.jsonl`; encode: strip
  ONE leading slash, replace `/ \ :` with `-`, wrap in `--`. Env overrides:
  `PI_CODING_AGENT_DIR`, `PI_CODING_AGENT_SESSION_DIR`.
- First parseable line MUST be `{"type":"session","id":...}` or the whole file
  is rejected. Always write `"version":3` — missing version = v1 → migration
  rewrites the file.
- Entries: tree via id/parentId (first null). **Resume leaf = last line in file
  order.** Discovery = readdir + mtime (`pi -c` picks newest). No index files.
  Entry ids just need in-file uniqueness (pi uses 8 hex chars).
- Repo moved badlogic/pi-mono → earendil-works/pi (Aug 2026); forks can rebrand
  `~/.pi` entirely (out of scope).

## Gemini CLI (v0.40.x) — verified from local data + bundle source
- Two generations under `~/.gemini/tmp/<project-id>/chats/`: legacy single-JSON
  (sha256-of-path dir names) and current JSONL (slug dirs registered in
  `~/.gemini/projects.json`, keys lowercased on Windows; `.project_root` marker
  owns the slug).
- Current JSONL: header line (sessionId/projectHash/startTime/lastUpdated/kind),
  user records (content = Part array), gemini records (content = string, may be
  RE-EMITTED with the same id once toolCalls resolve → last emission wins),
  `{"$set":{...}}` patch records update the header.
- Write support intentionally absent: slug ownership verification
  (`verifySlugOwnership`) makes foreign writes fragile.

## Copilot CLI (1.0.x) — verified from local data
- Per-session dir `~/.copilot/session-state/<uuid>/`: `workspace.yaml` (flat
  key:value — id, cwd, name, created_at/updated_at) + `events.jsonl`
  (`{"type","data","id","timestamp","parentId"}` chain; user.message /
  assistant.message / tool.execution_start carry the transcript;
  `transformedContent` holds the system-reminder-wrapped version — use plain
  `content`). Older dirs are metadata-only (no events.jsonl) — still list them.
- `session-store.db` (SQLite, WAL) is the index — deliberately bypassed.
