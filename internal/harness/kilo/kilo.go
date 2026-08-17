// Package kilo reads legacy Kilo Code task stores
// (<VS Code globalStorage>/kilocode.kilo-code/tasks/<uuid>/, extension <= 4.x,
// Roo-style layout). Kilo 7.x moved sessions into SQLite (~/.local/share/kilo/
// kilo.db) which seance deliberately does not read, so only pre-migration
// tasks appear. Titles come from the first user message: legacy Kilo kept its
// task index inside VS Code's state.vscdb, which is also off-limits.
package kilo

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/DevMello/seance-tui/internal/harness/taskdir"
	"github.com/DevMello/seance-tui/internal/model"
	"github.com/DevMello/seance-tui/internal/scanutil"
)

const Name = "kilo"

// Harness scans a legacy Kilo Code store rooted at Root (the extension's
// globalStorage dir).
type Harness struct {
	Root string
}

func New(root string) *Harness { return &Harness{Root: root} }

func (h *Harness) Name() string { return Name }

func (h *Harness) tasksDir() string { return filepath.Join(h.Root, "tasks") }

func (h *Harness) StorePresent() bool {
	fi, err := os.Stat(h.tasksDir())
	return err == nil && fi.IsDir()
}

func (h *Harness) Scan() ([]model.Session, error) {
	dirs, err := os.ReadDir(h.tasksDir())
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("kilo: reading %s: %w", h.tasksDir(), err)
	}
	var out []model.Session
	for _, d := range dirs {
		if !d.IsDir() || strings.HasPrefix(d.Name(), "_") || strings.HasPrefix(d.Name(), ".") {
			continue
		}
		s, err := h.parseDir(filepath.Join(h.tasksDir(), d.Name()), false)
		if err != nil || s == nil {
			continue
		}
		out = append(out, s.Session)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].UpdatedAt.After(out[j].UpdatedAt) })
	return out, nil
}

func (h *Harness) Load(s *model.Session) ([]model.Message, error) {
	p, err := h.parseDir(s.Path, true)
	if err != nil {
		return nil, err
	}
	if p == nil {
		return nil, fmt.Errorf("kilo: %s has no api_conversation_history.json", s.Path)
	}
	return p.Msgs, nil
}

type parsed struct {
	Session model.Session
	Msgs    []model.Message
}

func (h *Harness) parseDir(dir string, withMsgs bool) (*parsed, error) {
	b, err := os.ReadFile(filepath.Join(dir, "api_conversation_history.json"))
	if err != nil {
		return nil, nil // not a task dir
	}
	r, err := taskdir.ParseMessages(b, withMsgs)
	if err != nil {
		return nil, fmt.Errorf("kilo: parsing %s: %w", dir, err)
	}
	p := &parsed{Session: model.Session{
		Harness: Name, ID: filepath.Base(dir), Path: dir,
		Title: scanutil.Truncate(r.FirstUser, 80), NumMsgs: r.NumMsgs,
	}, Msgs: r.Msgs}
	p.Session.CreatedAt = r.FirstTs
	p.Session.UpdatedAt = r.LastTs
	if p.Session.UpdatedAt.IsZero() {
		if fi, err := os.Stat(dir); err == nil {
			p.Session.UpdatedAt = fi.ModTime()
		}
	}
	return p, nil
}

// ResumeCmd opens VS Code; legacy tasks appear in Kilo's migration/import
// flow rather than a live picker.
func (h *Harness) ResumeCmd(s *model.Session) (string, []string) {
	if s.Cwd == "" {
		return "", []string{"code"}
	}
	return s.Cwd, []string{"code", "."}
}
