// Package harness wires the per-harness packages into one registry with
// default store locations, env overrides, and session lookup by reference.
package harness

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/DevMello/seance-tui/internal/harness/claude"
	"github.com/DevMello/seance-tui/internal/harness/codex"
	"github.com/DevMello/seance-tui/internal/harness/copilot"
	"github.com/DevMello/seance-tui/internal/harness/gemini"
	"github.com/DevMello/seance-tui/internal/harness/pi"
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
var SourceNames = []string{"claude", "codex", "pi", "gemini", "copilot"}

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
	cl := claude.New(root("claude", filepath.Join(home, ".claude")))
	cx := codex.New(root("codex", filepath.Join(home, ".codex"), "CODEX_HOME"))
	p := pi.New(root("pi", filepath.Join(home, ".pi", "agent"), "PI_CODING_AGENT_DIR"))
	gm := gemini.New(root("gemini", filepath.Join(home, ".gemini")))
	cp := copilot.New(root("copilot", filepath.Join(home, ".copilot")))
	return &Set{
		Sources: map[string]Source{
			cl.Name(): cl, cx.Name(): cx, p.Name(): p, gm.Name(): gm, cp.Name(): cp,
		},
		Targets: map[string]Target{cl.Name(): cl, cx.Name(): cx, p.Name(): p},
	}, nil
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
