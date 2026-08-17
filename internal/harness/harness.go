// Package harness wires the per-harness packages into one registry with
// default store locations, env overrides, and session lookup by reference.
package harness

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"github.com/DevMello/seance-tui/internal/harness/aider"
	"github.com/DevMello/seance-tui/internal/harness/claude"
	"github.com/DevMello/seance-tui/internal/harness/cline"
	"github.com/DevMello/seance-tui/internal/harness/codex"
	continuedev "github.com/DevMello/seance-tui/internal/harness/continue"
	"github.com/DevMello/seance-tui/internal/harness/copilot"
	"github.com/DevMello/seance-tui/internal/harness/factory"
	"github.com/DevMello/seance-tui/internal/harness/gemini"
	"github.com/DevMello/seance-tui/internal/harness/goose"
	"github.com/DevMello/seance-tui/internal/harness/gptme"
	"github.com/DevMello/seance-tui/internal/harness/kilo"
	"github.com/DevMello/seance-tui/internal/harness/kimi"
	"github.com/DevMello/seance-tui/internal/harness/opencode"
	"github.com/DevMello/seance-tui/internal/harness/openhands"
	"github.com/DevMello/seance-tui/internal/harness/pi"
	"github.com/DevMello/seance-tui/internal/harness/qwen"
	"github.com/DevMello/seance-tui/internal/harness/roo"
	"github.com/DevMello/seance-tui/internal/harness/vscode"
	"github.com/DevMello/seance-tui/internal/model"
)

// Source lists and loads sessions from one harness's local store.
type Source interface {
	Name() string
	StorePresent() bool
	Scan() ([]model.Session, error)
	Load(*model.Session) ([]model.Message, error)
	// ResumeCmd returns the working directory and argv of the harness's own
	// resume command for the session.
	ResumeCmd(*model.Session) (string, []string)
}

// Target writes a transplanted session into one harness's local store.
type Target interface {
	Name() string
	Write(title, cwd, srcHarness string, msgs []model.Message) (model.WriteResult, error)
}

// Set is the active registry.
type Set struct {
	Sources map[string]Source
	Targets map[string]Target
}

// SourceNames is the fixed display order.
var SourceNames = []string{
	"claude", "codex", "pi", "gemini", "copilot", "vscode",
	"cline", "roo", "kilo", "continue", "opencode", "goose",
	"qwen", "factory", "openhands", "kimi", "gptme", "aider",
}

// TargetNames lists harnesses seance can transplant into.
var TargetNames = []string{"claude", "codex", "pi"}

// DefaultSet builds the registry from real store locations. overrides maps a
// harness name to a replacement store root (used to point at fixtures).
func DefaultSet(overrides map[string]string) (*Set, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, fmt.Errorf("cannot determine home directory: %w", err)
	}
	root := func(name, def string, envs ...string) string {
		if r, ok := overrides[name]; ok {
			return r
		}
		for _, e := range envs {
			if v := os.Getenv(e); v != "" {
				return v
			}
		}
		return def
	}
	for name := range overrides {
		if !contains(SourceNames, name) {
			return nil, fmt.Errorf("unknown harness %q in --store (known: %s)", name, strings.Join(SourceNames, ", "))
		}
	}
	cfg, err := os.UserConfigDir()
	if err != nil {
		cfg = filepath.Join(home, ".config")
	}
	globalStorage := filepath.Join(cfg, "Code", "User", "globalStorage")

	cl := claude.New(root("claude", filepath.Join(home, ".claude")))
	cx := codex.New(root("codex", filepath.Join(home, ".codex"), "CODEX_HOME"))
	p := pi.New(root("pi", filepath.Join(home, ".pi", "agent"), "PI_CODING_AGENT_DIR"))
	gm := gemini.New(root("gemini", filepath.Join(home, ".gemini")))
	cp := copilot.New(root("copilot", filepath.Join(home, ".copilot")))
	vs := vscode.New(root("vscode", filepath.Join(cfg, "Code", "User")))

	// Cline reads two roots (SDK data dir + gen1 VS Code globalStorage); an
	// override or CLINE_DATA_DIR replaces both with one.
	var cn *cline.Harness
	if r, ok := overrides["cline"]; ok {
		cn = cline.New(r)
	} else if env := os.Getenv("CLINE_DATA_DIR"); env != "" {
		cn = cline.New(env)
	} else {
		cn = cline.New(
			filepath.Join(home, ".cline", "data"),
			filepath.Join(globalStorage, "saoudrizwan.claude-dev"),
		)
	}
	ro := roo.New(root("roo", filepath.Join(globalStorage, "rooveterinaryinc.roo-cline")))
	ki := kilo.New(root("kilo", filepath.Join(globalStorage, "kilocode.kilo-code")))
	co := continuedev.New(root("continue", filepath.Join(home, ".continue"), "CONTINUE_GLOBAL_DIR"))
	oc := opencode.New(root("opencode", opencodeData(home)))
	gooseDef := gooseData(home)
	if env := os.Getenv("GOOSE_PATH_ROOT"); env != "" {
		gooseDef = filepath.Join(env, "data") // GOOSE_PATH_ROOT is the parent of data/
	}
	gs := goose.New(root("goose", gooseDef))
	qw := qwen.New(root("qwen", filepath.Join(home, ".qwen"), "QWEN_RUNTIME_DIR"))
	fa := factory.New(root("factory", filepath.Join(home, ".factory")))
	oh := openhands.New(root("openhands", filepath.Join(home, ".openhands"), "OPENHANDS_PERSISTENCE_DIR"))
	km := kimi.New(root("kimi", filepath.Join(home, ".kimi-code"), "KIMI_CODE_HOME"))
	gp := gptme.New(root("gptme", gptmeLogs(home), "GPTME_LOGS_HOME"))
	ai := aider.New(root("aider", "."))

	sources := map[string]Source{}
	for _, src := range []Source{cl, cx, p, gm, cp, vs, cn, ro, ki, co, oc, gs, qw, fa, oh, km, gp, ai} {
		sources[src.Name()] = src
	}
	return &Set{
		Sources: sources,
		Targets: map[string]Target{cl.Name(): cl, cx.Name(): cx, p.Name(): p},
	}, nil
}

// opencodeData is xdg-basedir semantics: $XDG_DATA_HOME/opencode or
// ~/.local/share/opencode on every platform (no Windows special case).
func opencodeData(home string) string {
	if x := os.Getenv("XDG_DATA_HOME"); x != "" {
		return filepath.Join(x, "opencode")
	}
	return filepath.Join(home, ".local", "share", "opencode")
}

// gooseData mirrors goose's etcetera app strategy per platform.
func gooseData(home string) string {
	switch runtime.GOOS {
	case "windows":
		if a := os.Getenv("APPDATA"); a != "" {
			return filepath.Join(a, "Block", "goose", "data")
		}
		return filepath.Join(home, "AppData", "Roaming", "Block", "goose", "data")
	case "darwin":
		return filepath.Join(home, "Library", "Application Support", "Block", "goose")
	default:
		if x := os.Getenv("XDG_DATA_HOME"); x != "" {
			return filepath.Join(x, "goose")
		}
		return filepath.Join(home, ".local", "share", "goose")
	}
}

// gptmeLogs mirrors gptme's dirs.py: prefer ~/.local/share/gptme/logs when it
// exists (legacy compat on every platform), else the platformdirs location.
func gptmeLogs(home string) string {
	legacy := filepath.Join(home, ".local", "share", "gptme", "logs")
	if fi, err := os.Stat(legacy); err == nil && fi.IsDir() {
		return legacy
	}
	switch runtime.GOOS {
	case "windows":
		if l := os.Getenv("LOCALAPPDATA"); l != "" {
			return filepath.Join(l, "gptme", "gptme", "logs")
		}
		return filepath.Join(home, "AppData", "Local", "gptme", "gptme", "logs")
	case "darwin":
		return filepath.Join(home, "Library", "Application Support", "gptme", "logs")
	default:
		return legacy
	}
}

func contains(xs []string, want string) bool {
	for _, x := range xs {
		if x == want {
			return true
		}
	}
	return false
}

// Installed reports whether the harness binary is on PATH.
func Installed(name string) bool {
	_, err := exec.LookPath(name)
	return err == nil
}

// ScanAll scans every source with a present store. Per-harness errors are
// collected, not fatal: one broken store must not hide the others.
func (s *Set) ScanAll() ([]model.Session, map[string]error) {
	var all []model.Session
	errs := map[string]error{}
	for _, name := range SourceNames {
		src := s.Sources[name]
		if !src.StorePresent() {
			continue
		}
		sessions, err := src.Scan()
		if err != nil {
			errs[name] = err
			continue
		}
		all = append(all, sessions...)
	}
	sort.SliceStable(all, func(i, j int) bool { return all[i].UpdatedAt.After(all[j].UpdatedAt) })
	return all, errs
}

// Find resolves a "harness:id" reference, allowing unique id prefixes.
func (s *Set) Find(ref string) (*model.Session, error) {
	hname, idpref, ok := strings.Cut(ref, ":")
	if !ok || hname == "" || idpref == "" {
		return nil, fmt.Errorf("session reference must look like <harness>:<id>, e.g. claude:2f9d81a0 (got %q)", ref)
	}
	src, ok := s.Sources[hname]
	if !ok {
		return nil, fmt.Errorf("unknown harness %q (known: %s)", hname, strings.Join(SourceNames, ", "))
	}
	if !src.StorePresent() {
		return nil, fmt.Errorf("no %s session store found on this machine", hname)
	}
	sessions, err := src.Scan()
	if err != nil {
		return nil, err
	}
	var matches []model.Session
	for _, sess := range sessions {
		if sess.ID == idpref {
			m := sess
			return &m, nil
		}
		if strings.HasPrefix(sess.ID, idpref) {
			matches = append(matches, sess)
		}
	}
	switch len(matches) {
	case 0:
		return nil, fmt.Errorf("no %s session matches id %q (try `seance list` to see ids)", hname, idpref)
	case 1:
		return &matches[0], nil
	default:
		return nil, fmt.Errorf("id prefix %q matches %d %s sessions; give more characters", idpref, len(matches), hname)
	}
}
