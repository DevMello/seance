// Package copilot reads GitHub Copilot CLI session stores
// (~/.copilot/session-state/<uuid>/). Read-only: writing would require
// coordinated SQLite + event-chain writes and is out of scope. The SQLite
// index (session-store.db) is deliberately bypassed; workspace.yaml and
// events.jsonl in each session dir carry everything needed.
package copilot

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/DevMello/seance-tui/internal/model"
	"github.com/DevMello/seance-tui/internal/scanutil"
)

const Name = "copilot"

// Harness scans a Copilot store rooted at Root (~/.copilot).
type Harness struct {
	Root string
}

func New(root string) *Harness { return &Harness{Root: root} }

func (h *Harness) Name() string { return Name }

func (h *Harness) stateDir() string { return filepath.Join(h.Root, "session-state") }

func (h *Harness) StorePresent() bool {
	fi, err := os.Stat(h.stateDir())
	return err == nil && fi.IsDir()
}

// workspaceMeta is the subset of workspace.yaml seance needs. The file is
// flat "key: value" YAML; a real YAML parser is not worth the dependency.
type workspaceMeta struct {
	ID        string
	Cwd       string
	Name      string
	CreatedAt string
	UpdatedAt string
}

func parseWorkspaceYAML(b []byte) workspaceMeta {
	var m workspaceMeta
	for _, ln := range strings.Split(string(b), "\n") {
		key, val, ok := strings.Cut(ln, ":")
		if !ok {
			continue
		}
		val = strings.TrimSpace(val)
		val = strings.Trim(val, `"'`)
		switch strings.TrimSpace(key) {
		case "id":
			m.ID = val
		case "cwd":
			m.Cwd = val
		case "name":
			m.Name = val
		case "created_at":
			m.CreatedAt = val
		case "updated_at":
			m.UpdatedAt = val
		}
	}
	return m
}

type event struct {
	Type      string          `json:"type"`
	Timestamp string          `json:"timestamp"`
	Data      json.RawMessage `json:"data"`
}

type eventData struct {
	Content   string          `json:"content"`
	Model     string          `json:"model"`
	ToolName  string          `json:"toolName"`
	Arguments json.RawMessage `json:"arguments"`
}

func (h *Harness) Scan() ([]model.Session, error) {
	dirs, err := os.ReadDir(h.stateDir())
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("copilot: reading %s: %w", h.stateDir(), err)
	}
	var out []model.Session
	for _, d := range dirs {
		if !d.IsDir() {
			continue
		}
		s, err := h.parseDir(filepath.Join(h.stateDir(), d.Name()), false)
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
		return nil, fmt.Errorf("copilot: %s has no workspace.yaml", s.Path)
	}
	return p.Msgs, nil
}

type parsed struct {
	Session model.Session
	Msgs    []model.Message
}

func (h *Harness) parseDir(dir string, withMsgs bool) (*parsed, error) {
	wb, err := os.ReadFile(filepath.Join(dir, "workspace.yaml"))
	if err != nil {
		return nil, nil // not a session dir
	}
	ws := parseWorkspaceYAML(wb)
	id := ws.ID
	if id == "" {
		id = filepath.Base(dir)
	}
	p := &parsed{Session: model.Session{
		Harness: Name, ID: id, Path: dir, Cwd: ws.Cwd, Title: ws.Name,
	}}
	p.Session.CreatedAt, _ = time.Parse(time.RFC3339, ws.CreatedAt)
	p.Session.UpdatedAt, _ = time.Parse(time.RFC3339, ws.UpdatedAt)
	if p.Session.UpdatedAt.IsZero() {
		if fi, err := os.Stat(dir); err == nil {
			p.Session.UpdatedAt = fi.ModTime()
		}
	}

	ef, err := os.Open(filepath.Join(dir, "events.jsonl"))
	if err != nil {
		return p, nil // older session dirs have metadata only
	}
	defer ef.Close()

	var firstUser string
	sc := scanutil.NewScanner(ef)
	for sc.Scan() {
		var e event
		if err := json.Unmarshal(sc.Bytes(), &e); err != nil {
			continue
		}
		var d eventData
		if err := json.Unmarshal(e.Data, &d); err != nil {
			continue
		}
		t, _ := time.Parse(time.RFC3339, e.Timestamp)
		add := func(m model.Message) {
			if m.Role == model.RoleUser || m.Role == model.RoleAssistant {
				p.Session.NumMsgs++
			}
			if withMsgs {
				p.Msgs = append(p.Msgs, m)
			}
		}
		switch e.Type {
		case "user.message":
			if strings.TrimSpace(d.Content) == "" {
				continue
			}
			if firstUser == "" {
				firstUser = d.Content
			}
			add(model.Message{Role: model.RoleUser, Text: d.Content, Time: t})
		case "assistant.message":
			if d.Model != "" {
				p.Session.Model = d.Model
			}
			if strings.TrimSpace(d.Content) != "" {
				add(model.Message{Role: model.RoleAssistant, Text: d.Content, Time: t})
			}
		case "tool.execution_start":
			add(model.Message{Role: model.RoleTool, Tool: d.ToolName, Text: scanutil.CompactJSON(d.Arguments, 400), Time: t})
		}
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("copilot: reading %s (transcript would be truncated): %w", dir, err)
	}
	if p.Session.Title == "" {
		p.Session.Title = scanutil.Truncate(firstUser, 80)
	}
	return p, nil
}

func (h *Harness) ResumeCmd(s *model.Session) (string, []string) {
	return s.Cwd, []string{"copilot", "--resume=" + s.ID}
}
