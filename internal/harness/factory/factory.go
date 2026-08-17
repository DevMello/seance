// Package factory reads Factory Droid CLI session stores
// (~/.factory/sessions/<dash-encoded-cwd>/<uuid>.jsonl with a
// <uuid>.settings.json sidecar; newer builds use projects/ instead of
// sessions/, so both roots are scanned). Lines are typed events;
// message events carry Anthropic-style content blocks. Read-only:
// the format is unofficial and resume-side validation is a black box.
package factory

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

const Name = "factory"

// Harness scans a Factory store rooted at Root (~/.factory).
type Harness struct {
	Root string
}

func New(root string) *Harness { return &Harness{Root: root} }

func (h *Harness) Name() string { return Name }

func (h *Harness) buckets() []string {
	return []string{filepath.Join(h.Root, "sessions"), filepath.Join(h.Root, "projects")}
}

func (h *Harness) StorePresent() bool {
	for _, b := range h.buckets() {
		if fi, err := os.Stat(b); err == nil && fi.IsDir() {
			return true
		}
	}
	return false
}

// event is one JSONL line. session_start occurs both flat and with a nested
// session object depending on build.
type event struct {
	Type      string `json:"type"`
	ID        string `json:"id"`
	Timestamp string `json:"timestamp"`
	Title     string `json:"title"`
	SessTitle string `json:"sessionTitle"`
	CreatedAt string `json:"created_at"`
	Cwd       string `json:"cwd"`
	Workspace string `json:"workspace_root"`
	Session   *struct {
		ID        string `json:"id"`
		Title     string `json:"title"`
		CreatedAt string `json:"created_at"`
		Cwd       string `json:"cwd"`
	} `json:"session"`
	Message *struct {
		Role    string          `json:"role"`
		Model   string          `json:"model"`
		Content json.RawMessage `json:"content"`
	} `json:"message"`
}

func (h *Harness) Scan() ([]model.Session, error) {
	var out []model.Session
	seen := map[string]bool{}
	for _, bucket := range h.buckets() {
		projDirs, err := os.ReadDir(bucket)
		if err != nil {
			continue
		}
		for _, proj := range projDirs {
			if !proj.IsDir() {
				continue
			}
			dir := filepath.Join(bucket, proj.Name())
			files, err := os.ReadDir(dir)
			if err != nil {
				continue
			}
			for _, f := range files {
				if f.IsDir() || !strings.HasSuffix(f.Name(), ".jsonl") {
					continue
				}
				p, err := h.parseFile(filepath.Join(dir, f.Name()), false)
				if err != nil || p == nil || seen[p.Session.ID] {
					continue
				}
				seen[p.Session.ID] = true
				out = append(out, p.Session)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].UpdatedAt.After(out[j].UpdatedAt) })
	return out, nil
}

func (h *Harness) Load(s *model.Session) ([]model.Message, error) {
	p, err := h.parseFile(s.Path, true)
	if err != nil {
		return nil, err
	}
	if p == nil {
		return nil, fmt.Errorf("factory: %s has no parseable events", s.Path)
	}
	return p.Msgs, nil
}

type parsed struct {
	Session model.Session
	Msgs    []model.Message
}

func (h *Harness) parseFile(path string, withMsgs bool) (*parsed, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("factory: opening %s: %w", path, err)
	}
	defer f.Close()

	p := &parsed{Session: model.Session{
		Harness: Name, ID: strings.TrimSuffix(filepath.Base(path), ".jsonl"), Path: path,
	}}
	var sawEvent bool
	var firstUser string
	sc := scanutil.NewScanner(f)
	for sc.Scan() {
		var e event
		if err := json.Unmarshal(sc.Bytes(), &e); err != nil {
			continue
		}
		if e.Type == "" {
			continue
		}
		sawEvent = true
		t, _ := time.Parse(time.RFC3339, e.Timestamp)
		if !t.IsZero() {
			if p.Session.CreatedAt.IsZero() {
				p.Session.CreatedAt = t
			}
			p.Session.UpdatedAt = t
		}
		switch e.Type {
		case "session_start":
			s := e.Session
			if s != nil {
				if s.ID != "" {
					p.Session.ID = s.ID
				}
				if s.Title != "" {
					p.Session.Title = s.Title
				}
				if s.Cwd != "" {
					p.Session.Cwd = s.Cwd
				}
				if ct, err := time.Parse(time.RFC3339, s.CreatedAt); err == nil {
					p.Session.CreatedAt = ct
				}
			}
			if e.ID != "" {
				p.Session.ID = e.ID
			}
			if e.Title != "" {
				p.Session.Title = e.Title
			} else if e.SessTitle != "" {
				p.Session.Title = e.SessTitle
			}
			if e.Cwd != "" {
				p.Session.Cwd = e.Cwd
			} else if p.Session.Cwd == "" && e.Workspace != "" {
				p.Session.Cwd = e.Workspace
			}
			if ct, err := time.Parse(time.RFC3339, e.CreatedAt); err == nil {
				p.Session.CreatedAt = ct
			}
		case "message":
			if e.Message == nil {
				continue
			}
			if e.Message.Model != "" {
				p.Session.Model = e.Message.Model
			}
			role := model.RoleUser
			if e.Message.Role == "assistant" {
				role = model.RoleAssistant
			}
			for _, m := range taskdir.ContentMessages(role, e.Message.Content) {
				m.Time = t
				if m.Role == model.RoleUser && firstUser == "" {
					firstUser = m.Text
				}
				if m.Role == model.RoleUser || m.Role == model.RoleAssistant {
					p.Session.NumMsgs++
				}
				if withMsgs {
					p.Msgs = append(p.Msgs, m)
				}
			}
		}
		// todo_state / compaction_state are bookkeeping, not transcript.
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("factory: reading %s (transcript would be truncated): %w", path, err)
	}
	if !sawEvent {
		return nil, nil // not a droid session file
	}
	if p.Session.UpdatedAt.IsZero() {
		if fi, err := os.Stat(path); err == nil {
			p.Session.UpdatedAt = fi.ModTime()
		}
	}
	if p.Session.Model == "" {
		p.Session.Model = settingsModel(strings.TrimSuffix(path, ".jsonl") + ".settings.json")
	}
	if p.Session.Title == "" {
		p.Session.Title = scanutil.Truncate(firstUser, 80)
	}
	return p, nil
}

func settingsModel(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	var s struct {
		Model string `json:"model"`
	}
	if json.Unmarshal(bytes.TrimPrefix(b, []byte{0xEF, 0xBB, 0xBF}), &s) != nil {
		return ""
	}
	return s.Model
}

func (h *Harness) ResumeCmd(s *model.Session) (string, []string) {
	return s.Cwd, []string{"droid", "--resume", s.ID}
}
