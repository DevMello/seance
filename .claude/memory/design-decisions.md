# Design decisions and their whys

## Stack: Go + bubbletea, single binary
Cross-platform TUI with zero runtime deps for users; bubbletea is the boring,
well-supported choice. Three libraries total, everything else stdlib. Rust was
rejected (slower to iterate), Python/textual rejected (distribution weight).

## Neutral transcript model, lossy by design
`model.Message{Role, Tool, Text, Time}` with roles user/assistant/tool/system.
Everything flattens to text. Deliberate: carrying provider tool-call semantics
(call ids, schemas, signatures) across harnesses is fragile and unnecessary —
the target model only needs the *context*, not replayable tool state. Thinking
blocks are dropped everywhere (reasoning is not conversation content and Claude
signatures don't transfer anyway).

## Tool folding on write
Targets receive tool activity as assistant-text lines `[toolname] <output>`
capped at 2000 chars per message (`scanutil.FoldTool`). Why assistant-voice:
folding into user messages would misattribute agency; a capped fold keeps
transplants small while preserving what happened. System messages fold to
`[context]`-prefixed user text.

## Transplant = native file in the target's own store
The whole product bet: not a summary prompt (rses does that, lossy), not an
export file — a real session the target's own resume picker lists. Fresh id
every time (uuid v4 for claude, v7 for codex/pi — codex relies on v7's embedded
timestamp for sort), `O_EXCL` create, provenance preamble as the first user
message so the model knows the history came from elsewhere.

## Target set: claude + codex + pi only
Gemini write needs an untested `projects.json` slug-ownership handshake (wrong
moves make the CLI abandon the slug); Copilot write needs coordinated SQLite +
event-chain writes with undocumented `mc_*` fields. Both are read-only until
someone verifies a write end-to-end against a real binary. OpenCode isn't even
installed here. Scope-out is documented in SPEC.md and README.

## CLI subcommands exist for verifiability
`list/show/port/export` make every behavior scriptable — the verification gate
and tests drive them. The TUI is the default (bare `seance`) but is a thin shell
over the same registry. `--store <harness>=<dir>` (repeatable) points any
harness at a fixture/alternate store; it's how tests, the gate, and power users
(e.g. a copied store from another machine) work.

## Session references: `harness:idprefix`
Unique-prefix matching (like git). Ambiguity is an error listing the count, not
a guess.

## Scan reads full files
Correctness first: counts, titles, cwd, model all come from one pass. ~75 real
sessions parse in well under a second. If stores grow 10x, add a header-only
fast path — but keep Load as the single source of transcript truth.

## Sort by UpdatedAt = file mtime for codex/pi
Mirrors each harness's own semantics (codex picker sorts by mtime, `pi -c`
picks newest mtime). Claude/gemini use record timestamps ($set patches for
gemini). Don't "fix" this asymmetry — it matches what the harnesses do.

## Resume commands are emitted, not just executed
Every port/resume path prints `cd <cwd> && <argv>` and notes when the binary is
missing ("install X first, the session file will be waiting"). The TUI can also
launch directly (`tea.ExecProcess`), but the printed command is the contract —
it works even when seance can't launch (missing binary, scripts, CI).

## Naming
Repo/dir `seance-tui` (the slug "seshport" is a competitor; "seance-tui"
verified free on GitHub 2026-08-16). Binary `seance`. The metaphor: summon a
dead session, speak to it through a different medium.
