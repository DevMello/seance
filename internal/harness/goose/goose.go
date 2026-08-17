// Package goose reads legacy Goose session files
// (<data-dir>/sessions/<name>.jsonl: line 1 is session metadata, later lines
// are messages with content-block arrays). Goose >= 1.10.0 stores new
// sessions in sessions.db (SQLite), which seance deliberately does not read —
// the frozen legacy .jsonl files remain on disk on upgraded installs and are
// what appears here. Tool request/response blocks are omitted: their inner
// shapes are version-specific.
package goose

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

const Name = "goose"

// Harness scans a Goose data dir rooted at Root (e.g. %APPDATA%\Block\goose\data).
type Harness struct {
	Root string
}

func New(root string) *Harness { return &Harness{Root: root} }

func (h *Harness) Name() string { return Name }

func (h *Harness) sessionsDir() string { return filepath.Join(h.Root, "sessions") }

func (h *Harness) StorePresent() bool {
	fi, err := os.Stat(h.sessionsDir())
	return err == nil && fi.IsDir()
}

// meta is the first line of a legacy session file.
type meta struct {
	ID          string `json:"id"`
	Description string `json:"description"`
	WorkingDir  string `json:"working_dir"`
	CreatedAt   string `json:"created_at"`
	UpdatedAt   string `json:"updated_at"`
}

// message is one transcript line.
type message struct {
	Role    string `json:"role"`
	Created int64  `json:"created"` // unix seconds
	Content []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"content"`
}

func (h *Harness) Scan() ([]model.Session, error) {
	files, err := os.ReadDir(h.sessionsDir())
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("goose: reading %s: %w", h.sessionsDir(), err)
	}
	var out []model.Session
	for _, f := range files {
		if f.IsDir() || !strings.HasSuffix(f.Name(), ".jsonl") {
			continue
		}
		p, err := h.parseFile(filepath.Join(h.sessionsDir(), f.Name()), false)
		if err != nil || p == nil {
			continue
		}
		out = append(out, p.Session)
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
		return nil, fmt.Errorf("goose: %s is not a legacy session file", s.Path)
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
		return nil, fmt.Errorf("goose: opening %s: %w", path, err)
	}
	defer f.Close()

	name := strings.TrimSuffix(filepath.Base(path), ".jsonl")
	p := &parsed{Session: model.Session{Harness: Name, ID: name, Path: path}}
	var firstUser string
	first := true
	sc := scanutil.NewScanner(f)
	for sc.Scan() {
		line := sc.Bytes()
		if len(strings.TrimSpace(string(line))) == 0 {
			continue
		}
		if first {
			first = false
			var m meta
			if err := json.Unmarshal(line, &m); err != nil || m.WorkingDir == "" {
				return nil, nil // not a legacy goose session file
			}
			p.Session.Cwd = m.WorkingDir
			p.Session.Title = m.Description
			p.Session.CreatedAt, _ = time.Parse(time.RFC3339, m.CreatedAt)
			p.Session.UpdatedAt, _ = time.Parse(time.RFC3339, m.UpdatedAt)
			continue
		}
		var msg message
		if err := json.Unmarshal(line, &msg); err != nil {
			continue
		}
		if msg.Role != "user" && msg.Role != "assistant" {
			continue
		}
		var texts []string
		for _, c := range msg.Content {
			if c.Type == "text" && strings.TrimSpace(c.Text) != "" {
				texts = append(texts, c.Text)
			}
		}
		text := strings.TrimSpace(strings.Join(texts, "\n"))
		if text == "" {
			continue
		}
		t := time.Unix(msg.Created, 0)
		if msg.Role == "user" && firstUser == "" {
			firstUser = text
		}
		p.Session.NumMsgs++
		if !t.IsZero() {
			p.Session.UpdatedAt = t
		}
		if withMsgs {
			role := model.Role(msg.Role)
			p.Msgs = append(p.Msgs, model.Message{Role: role, Text: text, Time: t})
		}
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("goose: reading %s (transcript would be truncated): %w", path, err)
	}
	if first {
		return nil, nil // empty file
	}
	if p.Session.UpdatedAt.IsZero() {
		if fi, err := os.Stat(path); err == nil {
			p.Session.UpdatedAt = fi.ModTime()
		}
	}
	if p.Session.Title == "" {
		p.Session.Title = scanutil.Truncate(firstUser, 80)
	}
	return p, nil
}

// ResumeCmd resumes by legacy session name. On installs that migrated to
// SQLite the imported copy has a new id, so this is best-effort.
func (h *Harness) ResumeCmd(s *model.Session) (string, []string) {
	return s.Cwd, []string{"goose", "session", "-r", "--name", s.ID}
}
