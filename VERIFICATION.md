# VERIFICATION — seance v0.1.0

Gate run 2026-08-16 (local time; UTC 2026-08-17) on Windows 11, Go 1.25.6.
Method: fresh `git clone` to a scratch directory outside the working tree, README
followed literally, every SPEC.md definition-of-done item executed, actual outputs
recorded below.

**Gate restart:** the first gate run failed — `.gitignore` contained a bare `seance`
line, which git matched against the `cmd/seance/` directory, so `main.go` was never
committed and the fresh clone had no CLI. Fixed (root-anchored `/seance`), committed,
and the entire gate was rerun from a new clone. Results below are from the rerun at
commit `dd532cf`.

## Build, vet, test (fresh clone)

```
git clone D:\Projects\oss\seance-tui <scratch>\gate-clone   -> done.
go build ./...      -> exit 0
go vet ./...        -> exit 0
go test ./...       -> all 9 packages ok, exit 0
go build -o seance.exe ./cmd/seance   -> exit 0
.\seance.exe version                  -> seance 0.1.0
```

## DoD: real-machine scan

`seance list` found and printed the machine's real sessions:

```
HARNESS  ID         MSGS  UPDATED   PROJECT           TITLE
claude   0c86a719   32    0m ago    D:\Projects\oss   Session scraper TUI
claude   0b44941d   8     1h ago    D:\Projects\oss   Automatic AI model selection tool
...
```

`seance list --json | ConvertFrom-Json` parsed cleanly: **75 sessions — claude 47,
copilot 19, gemini 9** (the machine's actual stores; codex store is empty here and
pi is not installed).

`seance show claude:d71e1d62` rendered a real transcript (title, project, model
`claude-fable-5`, user/assistant sections).

## DoD: fixture stores

With `--store` pointing all five harnesses at `testdata/stores/`:

```
pi       0198a7e0   3   Config flag rename
codex    0198a7e2   2   Add a healthcheck endpoint to the server
copilot  1111aaaa   2   Fix Login Bug
gemini   aaaa1111   2   Summarize the readme          (current JSONL generation)
claude   6f9a1b2c   3   Demo test fixing
copilot  1111bbbb   0   Metadata Only Session         (no events.jsonl)
gemini   ee23862f   2   What does the deploy script…  (legacy JSON generation)
```

`seance show` rendered each, including codex tool calls (`[tool shell]`) and the
deliberately corrupt lines in the claude and codex fixtures being skipped.

## DoD: transplants

`port claude:6f9a1b2c --to codex` wrote
`sessions/2026/08/17/rollout-2026-08-17T06-21-08-01a00e61-….jsonl`. Verified against
the picker rules from the format research: line 1 `session_meta` with
`payload.id == filename uuid` (True), `source: cli`, absolute `cwd`; line 2 a
preview-bearing `event_msg/user_message`; **0 of 10 lines missing a timestamp**;
newline-terminated (True). Round-trip: `seance show codex:01a00e61` against the
target store parsed 8 messages back.

`port codex:0198a7e2 --to claude` wrote
`projects/D--Projects-demo/806bf554-….jsonl` (munged dir, filename = session id).
Round-trip parsed with title `[seance] Add a healthcheck endpoint to the server`.

`port claude:6f9a1b2c --to pi` wrote
`sessions/--D--Projects-demo--/2026-08-17T06-21-08-313Z_01a00e61-….jsonl`.
Verified: v3 header (`type=session version=3`), **parentId chain intact across all
9 entries** (first null, each parent = previous id). Round-trip parsed.

## DoD: live resume by the real Claude Code binary

Transplanted the codex fixture into the **real** `~/.claude` store, then ran the
real `claude` 2.1.161 binary from the session's cwd:

- `claude -p --resume 5c7d84d0-…` (our id, correct cwd) → **`Not logged in · Please
  run /login`** — the auth gate, which Claude Code reaches only *after* a session
  is found and loaded.
- Control, nonexistent id, same cwd → **`No conversation found with session ID:
  99999999-…`** — what a failed lookup actually looks like.
- Control, our id, wrong cwd → **`No conversation found`** — confirms cwd-scoped
  discovery, i.e. seance's munged-dir placement is what makes discovery work.

Conclusion: Claude Code natively discovered and loaded the transplanted session.
**Honesty note:** a full model reply over the transplanted context could not be
observed — this verification ran inside a nested Claude Code session whose child
processes cannot reach the parent's credentials (also with CLAUDE*/ANTHROPIC* env
cleared). The lookup-before-auth ordering, established independently during format
research with the same binary, is what the three-way differential above relies on.
Test artifacts (session file, project dir, `D:\Projects\demo`) were removed after.

Codex and pi resume could not be exercised live because neither binary is installed
on this machine; their transplants are verified by the file-rule checks and
round-trips above, with the rules sourced from each harness's actual code
(openai/codex rollout crate; pi session-manager.ts) during pre-build research.

## DoD: TUI interactive walkthrough

Driven under a real Windows ConPTY (120x40) with keystrokes `j j ⏎ esc c esc /
gemini esc q`:

```
PASS header        ("every session, any harness" seen)
PASS session row   ("Daily oss" seen)
PASS preview hint  ("scroll · c continue" seen)
PASS menu title    ("Continue session" seen)
PASS menu native   ("Resume in claude (native)" seen)
PASS menu codex    ("Continue in codex" seen)
PASS menu pi       ("Continue in pi" seen)
PASS menu export   ("Export transcript as markdown" seen)
PASS filter row    ("gemini" seen)
```

Empty-store TUI (all five stores pointed at an empty dir):

```
PASS empty state   ("No sessions found in any harness store" seen)
PASS hint          ("press q to quit" seen)
```

## DoD: graceful failure

| Case | Observed | Exit |
|---|---|---|
| all stores empty (CLI) | `No sessions found in any harness store.` + hint | 0 |
| `show claude:ffffffff` | `no claude session matches id "ffffffff" (try \`seance list\`…)` | 1 |
| unknown command | `unknown command "frobnicate"` + usage | 1 |
| `--store nonsense` | `expected <harness>=<dir>, got "nonsense"` + usage | 1 |
| `--store cursor=…` | `unknown harness "cursor" (known: claude, codex, pi, gemini, copilot)` | 1 |
| `port` without `--to` | `port needs --to <target>; targets: claude, codex, pi` | 1 |
| `port --to gemini` | `cannot transplant into "gemini"; supported targets: …` | 1 |
| ambiguous id prefix | `id prefix "1111" matches 2 copilot sessions; give more characters` | 1 |
| corrupt JSONL lines | skipped; sessions still parse (fixtures contain corrupt lines) | — |
| target binary missing | file written + `note: "codex" is not on PATH here; install codex first, the session file will be waiting.` | 0 |

## DoD: export

`seance export codex:0198a7e2 -o export-test.md` → exit 0; file contains title,
source/project/model header, `## User` / `## Assistant` sections.

## Adversarial review (pre-gate)

8-agent review workflow: 2 confirmed findings, both fixed and regression-tested
before the gate — (1) flags before the command silently launched the TUI instead of
running the command; (2) scanner errors (`sc.Err()`) were never checked, so an
oversized line or read error could silently truncate a transcript, including into a
transplant. Refuted-with-evidence: flag-after-positional parsing (works), claude/pi
munge casing on NTFS (case-insensitive path resolution), among others.

Scratch clone and all gate artifacts deleted after this run.

---

# VERIFICATION — v0.2.0 harness sweep

Gate run 2026-08-17 on Windows 11, Go 1.25.6, commit `5a23b62` (+ `a10173b`
gitattributes fix). Method: fresh `git clone` to a scratch directory, every
SPEC.md v0.2.0 definition-of-done item executed, actual outputs recorded.

## Build, vet, test (fresh clone)

```
git clone D:\Projects\oss\seance-tui <scratch>\gate-clone-v02   -> done.
go build -o seance.exe ./cmd/seance   -> exit 0
go vet ./...                          -> exit 0
go test ./...                         -> all 20 test packages ok
```

## DoD: real-machine scan includes vscode

```
seance list --json  ->  claude: 48, copilot: 19, gemini: 9, vscode: 46
```

The 46 vscode sessions are real VS Code Copilot Chat transcripts (out of ~100
files on disk; zero-request shells are correctly skipped). Titles, cwds, and
models (`copilot/gpt-5`, `copilot/grok-code-fast-1`, ...) match the real data.

## DoD: fixture listing for all 18 harnesses

With `--store <h>=testdata/stores/<h>` for every harness:

```
aider: 2  claude: 1  cline: 2  codex: 1  continue: 2  copilot: 2
factory: 1  gemini: 2  goose: 1  gptme: 1  kilo: 1  kimi: 1
opencode: 1  openhands: 1  pi: 1  qwen: 2  roo: 1  vscode: 2   TOTAL: 25
```

`seance show` rendered the fixture transcript for every new source (observed
OK for vscode, cline task + cline SDK id, roo, kilo, continue, opencode,
goose, qwen, factory, openhands, kimi, gptme, aider).

## DoD: transplant from a new source

```
seance port vscode:7d3f2a10 --to claude --store vscode=<fixtures> --store claude=<scratch>
  -> wrote projects\d--Projects-demo\0918fc9e-d901-4749-b49c-bb7996f80f54.jsonl
seance list --store claude=<scratch>
  -> claude  [seance] Add college search feature  msgs=6  cwd=d:\Projects\demo
```

Round-trips through seance's own claude parser (correct munged dir, fresh
uuid, provenance title). An earlier equivalent check ported roo -> claude with
the same result.

## DoD: graceful failure

| Case | Observed | Exit |
|---|---|---|
| `show vscode:ffffffff` | `no vscode session matches id "ffffffff" …` | 1 |
| `show mystery:abc` | `unknown harness "mystery" (known: … 18 names …)` | 1 |
| aider pointed at a non-aider dir | 0 sessions, no error | 0 |
| corrupt fixtures (bad JSON in vscode/continue/qwen, sessions.db placeholder in goose, `_index.json` in roo, ActionEvent in openhands, test- dir in gptme) | skipped, asserted by the package tests | — |

Note: exit codes were first observed as 0 because the check piped seance into
`Select-Object -First 1`, which terminates the upstream process early —
re-measured without the pipe.

## DoD: TUI

ConPTY driver (120x40, keystrokes `j j ⏎ esc c esc / vscode esc q`) against
the gate clone binary and the machine's real stores:

```
PASS: session list header   PASS: vscode rows listed   PASS: claude rows listed
PASS: preview opened        PASS: native resume entry
driver exit: 0
```

## Honesty notes

- vscode is live-verified against real local data. The other new sources are
  source-verified (vendor repos, or SpecStory's production parser for
  Factory) and fixture round-tripped — none of their binaries exist on this
  machine to resume against.
- opencode/goose/kilo readers see only the pre-SQLite-migration generations;
  current-generation sessions of those tools do not appear, by design.
- aider's reader is scoped to the directory seance runs in (or `--store
  aider=<repo>`) because aider has no central store.

Scratch clone and gate artifacts deleted after this run.
