// Package roo reads Roo Code task stores
// (<VS Code globalStorage>/rooveterinaryinc.roo-cline/tasks/<uuid>/, or the
// user's roo-cline.customStoragePath). Each task dir holds history_item.json
// (metadata, the source of truth for the picker), api_conversation_history.json
// (Anthropic-style messages) and ui_messages.json. Read-only for now: Roo
// live-watches tasks/ and would list a foreign dir, but resume-side
// ui_messages semantics are unverified.
package roo

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/DevMello/seance-tui/internal/harness/taskdir"
	"github.com/DevMello/seance-tui/internal/model"
	"github.com/DevMello/seance-tui/internal/scanutil"
)

const Name = "roo"

// Harness scans a Roo Code store rooted at Root (the extension's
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

// historyItem is the per-task history_item.json shape.
type historyItem struct {
	ID        string `json:"id"`
	Ts        int64  `json:"ts"`
	Task      string `json:"task"`
	Workspace string `json:"workspace"`
	Mode      string `json:"mode"`
}

func (h *Harness) Scan() ([]model.Session, error) {
	dirs, err := os.ReadDir(h.tasksDir())
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("roo: reading %s: %w", h.tasksDir(), err)
	}
	var out []model.Session
	for _, d := range dirs {
		// _index.json cache and dot/underscore entries are not tasks.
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
		return nil, fmt.Errorf("roo: %s has no api_conversation_history.json", s.Path)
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
		return nil, fmt.Errorf("roo: parsing %s: %w", dir, err)
	}
	var hist historyItem
	if hb, err := os.ReadFile(filepath.Join(dir, "history_item.json")); err == nil {
		_ = json.Unmarshal(bytes.TrimPrefix(hb, []byte{0xEF, 0xBB, 0xBF}), &hist)
	}
	p := &parsed{Session: model.Session{
		Harness: Name, ID: filepath.Base(dir), Path: dir,
		Cwd: hist.Workspace, Title: hist.Task, NumMsgs: r.NumMsgs,
	}, Msgs: r.Msgs}
	if hist.Ts > 0 {
		p.Session.CreatedAt = time.UnixMilli(hist.Ts)
	} else {
		p.Session.CreatedAt = r.FirstTs
	}
	p.Session.UpdatedAt = r.LastTs
	if p.Session.UpdatedAt.IsZero() {
		if fi, err := os.Stat(dir); err == nil {
			p.Session.UpdatedAt = fi.ModTime()
		}
	}
	if p.Session.Title == "" {
		p.Session.Title = scanutil.Truncate(r.FirstUser, 80)
	}
	return p, nil
}

// ResumeCmd opens VS Code in the workspace; the task is then in Roo Code's
// history panel. Roo has no CLI resume.
func (h *Harness) ResumeCmd(s *model.Session) (string, []string) {
	if s.Cwd == "" {
		return "", []string{"code"}
	}
	return s.Cwd, []string{"code", "."}
}
