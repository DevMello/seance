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

## VS Code Copilot Chat — verified from ~100 real local sessions (2026-08)
- Store: `<config>/Code/User/workspaceStorage/<md5>/chatSessions/<uuid>.json`
  (single JSON doc, version 3). Sibling `workspace.json` `folder` file:// URI
  is the cwd (multi-root/empty windows have none). Files reach 10MB+.
- Doc: sessionId, customTitle?, creationDate/lastMessageDate (epoch ms),
  requests[]: {message.text, response[], timestamp, modelId (e.g.
  "copilot/gpt-5"), agent.id}. Zero-request files exist (canceled) — skip.
- response[] parts by `kind`: absent kind + string `value` = markdown text
  chunk (concat in order); `thinking`; `inlineReference` ({fsPath|path} URI
  object — render basename); `toolInvocationSerialized` ({toolId,
  invocationMessage string|{value}}); textEditGroup/codeblockUri/undoStop/
  progressMessage/confirmation are rendering noise.
- No CLI resume; opening VS Code in the workspace surfaces the session in the
  chat history panel.

## Cline family — verified from vendor repos (2026-08)
- **Cline** (4.1.x): three generations, all on disk. Gen1
  `<globalStorage>/saoudrizwan.claude-dev/{state/taskHistory.json,tasks/<epochms>/}`;
  gen2 same shapes under `~/.cline/data` (env CLINE_DATA_DIR); gen3 SDK
  `~/.cline/data/sessions/<id>/{<id>.json manifest, <id>.messages.json}` (+
  sessions.db SQLite record store with manifest-scan fallback — manifests alone
  suffice to read). taskHistory.json HistoryItem: {id, ts, task,
  cwdOnTaskInitialization, modelId}. api_conversation_history.json =
  Anthropic MessageParam[] (+ per-message ts in newer builds).
- **Roo Code** (3.53): `<globalStorage>/rooveterinaryinc.roo-cline/tasks/<uuidv7>/`
  with per-task history_item.json ({id, ts, task, workspace, mode}) as source
  of truth + `tasks/_index.json` cache. Live fs.watch on tasks/ re-adopts
  foreign dirs — write target is FEASIBLE but ui_messages resume semantics
  unverified, so read-only for now. Skip `_`/`.` entries.
- **Kilo Code**: 7.x is an opencode fork, SQLite-only (~/.local/share/kilo/kilo.db)
  → skip; legacy ≤4.x dirs under `kilocode.kilo-code/tasks/` read Roo-style,
  titles recovered from first user message (index was in state.vscdb).
- First user text carries a `<task>...</task>` wrapper — strip for titles.

## Continue (1.3.x) — verified from source
- `~/.continue/sessions/<uuid>.json` + sessions.json index (env
  CONTINUE_GLOBAL_DIR). Session files have NO timestamps: created from index
  dateCreated (stringified ms), updated from mtime. workspaceDirectory is a
  file:// URI (IDE) or plain path (CLI). Model = chatModelTitle (display name).
  history[].message: role user|assistant|thinking|system|tool; content string
  or parts; assistant toolCalls[].function{name,arguments}. `cn --resume`
  reopens newest-by-mtime only — no resume-by-id.

## OpenCode — legacy JSON only (v1.2.0 2026-02 migrated to opencode.db SQLite)
- `~/.local/share/opencode/storage/` (xdg-basedir: same path on Windows):
  session/<projectID>/ses_*.json ({id, directory, title, time{created,updated} ms}),
  message/<sessionID>/msg_*.json ({id, role, modelID, time.created}; text lives
  in parts), part/<messageID>/prt_*.json ({type text|tool|reasoning|..., text,
  tool, state}). Ids sort ascending (msg_/prt_). Migration left files in place —
  legacy history stays readable; post-1.2 sessions invisible. Sanctioned write
  path exists via `opencode import` CLI (shell-out — future option).

## Goose — legacy JSONL only (v1.10 migrated to sessions.db SQLite)
- Data dir (etcetera): Windows `%APPDATA%\Block\goose\data`, macOS
  `~/Library/Application Support/Block/goose`, Linux `~/.local/share/goose`;
  env GOOSE_PATH_ROOT = parent of data/. sessions/<name>.jsonl: line 1 metadata
  {description, working_dir, created_at/updated_at RFC3339}; lines 2+
  {role, created (unix s), content:[{type:text,...}]} camelCase blocks
  (toolRequest/toolResponse inner shapes churn — omitted). `goose session
  import` accepts claude/codex/pi files natively (future shell-out target).

## Qwen Code (0.2.x) — verified from source; NOT gemini-layout anymore
- `~/.qwen/projects/<sanitized-cwd>/chats/<uuid>.jsonl` (+ chats/archive/);
  sanitize = lowercase (win32) then [^A-Za-z0-9]→`-`. Claude-style records:
  {uuid, parentUuid, sessionId, timestamp ISO, type user|assistant|tool_result|
  system, subtype (skip user records with any subtype; custom_title carries the
  title), cwd, model, message = Gemini Content {role, parts:[{text|thought|
  functionCall|functionResponse}]}}. Resume `qwen --resume <id>`.

## Factory Droid — format mirrored from SpecStory's production parser
- `~/.factory/{sessions,projects}/<dash-encoded-cwd>/<uuid>.jsonl` (claude-style
  encoding with leading dash; scan both buckets, dedup by id) + <uuid>.settings.json
  ({model, tokenUsage}). Lines: session_start (flat AND nested `session{}`
  variants — id/title/cwd/created_at), message ({timestamp, message{role, model,
  content: Anthropic blocks}}), todo_state, compaction_state. Resume
  `droid --resume <id>`.

## OpenHands CLI — verified from source (OpenHands-CLI + agent-sdk)
- `~/.openhands/conversations/<uuid4hex32>/events/event-<idx05>-<id>.json`
  (env OPENHANDS_PERSISTENCE_DIR). Discriminated on `kind`; only MessageEvent
  ({source user|agent, llm_message{role, content:[{type:text,text}]}}) is
  transcript. No cwd/model in events. Strict extra=forbid validation → never
  write. Resume `openhands --resume <id>`.

## Kimi Code — verified from source + in-repo fixtures
- `~/.kimi-code/sessions/wd_<slug>_<sha12>/<session_id>/` (env KIMI_CODE_HOME):
  state.json ({createdAt/updatedAt ISO-or-epoch, title, lastPrompt}) +
  agents/main/wire.jsonl (line 1 MUST be {type:metadata, protocol_version};
  transcript = context.append_message {message{role, content:[{type:text}]}};
  cwd from config.update; model from usage.record; turn.prompt would
  double-count — ignore). Resume `kimi --session <id>`.

## gptme — verified from source
- Logs dir (env GPTME_LOGS_HOME; prefer ~/.local/share/gptme/logs if present,
  else platformdirs — Windows %LOCALAPPDATA%\gptme\gptme\logs):
  <name>/conversation.jsonl {role, content, timestamp ISO no-tz} + config.toml
  (`workspace` key = cwd). Dir name is id AND resume key (`gptme --name <id>`).
  Hide tmp/test-/gptme-evals- prefixes like gptme does.

## aider — verified from source (io.py/utils.py)
- Per-repo `.aider.chat.history.md` — no central store, so seance's root
  defaults to cwd. Sessions split at `# aider chat started at YYYY-MM-DD
  HH:MM:SS`; `#### ` lines = user (strip trailing "  " hard-breaks), `> ` =
  tool output, bare text = assistant, other `#` headers ignored (mirrors
  aider's own split_chat_history_markdown). No per-session resume:
  `aider --restore-chat-history` reloads the whole file.

## Skips (researched, decided against — 2026-08-17)
- **Cursor**: IDE = state.vscdb SQLite (cursorDiskKV composerData/bubbleId
  blobs, index migrated 2.6→3.0); CLI = store.db SHA-256-addressed protobuf
  Merkle graph. No plain transcript files.
- **Windsurf**: cascade/*.pb encrypted; agentgrep ships without Windsurf
  support; last ~20 conversations only; moving cloud-side (Devin).
- **Antigravity IDE**: conversations/*.pb encrypted (verified locally:
  high-entropy byte 0, no magic); indices in state.vscdb. CLI (`agy`,
  ~/.gemini/antigravity-cli) reportedly has plain transcript_full.jsonl under
  brain/, but research passes conflicted and no local install to verify —
  revisit.
- **Crush**: per-project .crush/crush.db SQLite only; no import path.
- **Amp**: threads cloud-side; local session.json holds only last-thread ids.
- **Amazon Q / Kiro CLI**: SQLite data.sqlite3 (conversations keyed by cwd).
- **Zed**: threads.db with binary blobs. **Warp**: undocumented SQLite.
- **OpenClaw**: SQLite-authoritative 2026; assistant gateway, not coding.
- **Grok Build**: plain files but closed-source; two research passes gave
  conflicting record schemas (`type` vs `role` keys, <user_query> wrapping) —
  unverifiable without a local install.
- **Rovo Dev**: session_context.json is a mutable provider-shaped blob,
  schema unpublished. **Junie**: per-IDE-version cache dirs, breaks on move.
  **Kiro IDE / Trae / CodeBuddy / Qoder / MiMo / Hermes / Open Interpreter**:
  partially documented, dormant, or SQLite current-gen. Open Interpreter 2026
  is a Codex fork storing rollouts under ~/.openinterpreter — could reuse the
  codex parser with a renamed root later.

## Copilot CLI (1.0.x) — verified from local data
- Per-session dir `~/.copilot/session-state/<uuid>/`: `workspace.yaml` (flat
  key:value — id, cwd, name, created_at/updated_at) + `events.jsonl`
  (`{"type","data","id","timestamp","parentId"}` chain; user.message /
  assistant.message / tool.execution_start carry the transcript;
  `transformedContent` holds the system-reminder-wrapped version — use plain
  `content`). Older dirs are metadata-only (no events.jsonl) — still list them.
- `session-store.db` (SQLite, WAL) is the index — deliberately bypassed.
