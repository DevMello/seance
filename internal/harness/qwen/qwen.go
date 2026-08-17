// Package qwen reads Qwen Code session stores
// (~/.qwen/projects/<sanitized-cwd>/chats/<uuid>.jsonl, plus chats/archive/).
// Qwen Code diverged from its Gemini CLI roots into a Claude-Code-style
// layout: append-only JSONL with uuid/parentUuid chains and Gemini API
// Content payloads. Read-only; transcripts are read linearly, so rewound
// (dead) branches appear like they do in claude files.
package qwen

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

const Name = "qwen"

// Harness scans a Qwen Code store rooted at Root (~/.qwen).
type Harness struct {
	Root string
}

func New(root string) *Harness { return &Harness{Root: root} }

func (h *Harness) Name() string { return Name }

func (h *Harness) projectsDir() string { return filepath.Join(h.Root, "projects") }

func (h *Harness) StorePresent() bool {
	fi, err := os.Stat(h.projectsDir())
	return err == nil && fi.IsDir()
}

// record is one chat JSONL line.
type record struct {
	SessionID string  `json:"sessionId"`
	Timestamp string  `json:"timestamp"`
	Type      string  `json:"type"` // user | assistant | tool_result | system
	Subtype   string  `json:"subtype"`
	Cwd       string  `json:"cwd"`
	Model     string  `json:"model"`
	Message   content `json:"message"`
}

// content is a Gemini API Content value.
type content struct {
	Role  string `json:"role"`
	Parts []part `json:"parts"`
}

type part struct {
	Text         string          `json:"text"`
	Thought      bool            `json:"thought"`
	FunctionCall *struct {
		Name string          `json:"name"`
		Args json.RawMessage `json:"args"`
	} `json:"functionCall"`
	FunctionResponse *struct {
		Name     string          `json:"name"`
		Response json.RawMessage `json:"response"`
	} `json:"functionResponse"`
}

func (h *Harness) Scan() ([]model.Session, error) {
	projects, err := os.ReadDir(h.projectsDir())
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("qwen: reading %s: %w", h.projectsDir(), err)
	}
	var out []model.Session
	for _, proj := range projects {
		if !proj.IsDir() {
			continue
		}
		chats := filepath.Join(h.projectsDir(), proj.Name(), "chats")
		for _, dir := range []string{chats, filepath.Join(chats, "archive")} {
			files, err := os.ReadDir(dir)
			if err != nil {
				continue
			}
			for _, f := range files {
				if f.IsDir() || !strings.HasSuffix(f.Name(), ".jsonl") {
					continue
				}
				p, err := h.parseFile(filepath.Join(dir, f.Name()), false)
				if err != nil || p == nil {
					continue
				}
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
		return nil, fmt.Errorf("qwen: %s has no parseable records", s.Path)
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
		return nil, fmt.Errorf("qwen: opening %s: %w", path, err)
	}
	defer f.Close()

	p := &parsed{Session: model.Session{
		Harness: Name, ID: strings.TrimSuffix(filepath.Base(path), ".jsonl"), Path: path,
	}}
	var sawRecord bool
	var firstUser, customTitle string
	sc := scanutil.NewScanner(f)
	for sc.Scan() {
		var rec record
		if err := json.Unmarshal(sc.Bytes(), &rec); err != nil {
			continue
		}
		if rec.Type == "" {
			continue
		}
		sawRecord = true
		if rec.SessionID != "" {
			p.Session.ID = rec.SessionID
		}
		if rec.Cwd != "" {
			p.Session.Cwd = rec.Cwd
		}
		if rec.Model != "" {
			p.Session.Model = rec.Model
		}
		t, _ := time.Parse(time.RFC3339, rec.Timestamp)
		if !t.IsZero() {
			if p.Session.CreatedAt.IsZero() {
				p.Session.CreatedAt = t
			}
			p.Session.UpdatedAt = t
		}
		if rec.Subtype == "custom_title" {
			if txt := partsText(rec.Message.Parts); txt != "" {
				customTitle = txt
			}
			continue
		}
		add := func(m model.Message) {
			m.Time = t
			if m.Role == model.RoleUser || m.Role == model.RoleAssistant {
				p.Session.NumMsgs++
			}
			if withMsgs {
				p.Msgs = append(p.Msgs, m)
			}
		}
		switch rec.Type {
		case "user":
			if rec.Subtype != "" {
				continue // slash-command expansions, session bookkeeping, ...
			}
			if txt := partsText(rec.Message.Parts); txt != "" {
				if firstUser == "" {
					firstUser = txt
				}
				add(model.Message{Role: model.RoleUser, Text: txt})
			}
		case "assistant":
			if txt := partsText(rec.Message.Parts); txt != "" {
				add(model.Message{Role: model.RoleAssistant, Text: txt})
			}
			for _, pt := range rec.Message.Parts {
				if pt.FunctionCall != nil {
					add(model.Message{Role: model.RoleTool, Tool: pt.FunctionCall.Name, Text: scanutil.CompactJSON(pt.FunctionCall.Args, 400)})
				}
			}
		case "tool_result":
			for _, pt := range rec.Message.Parts {
				if pt.FunctionResponse != nil {
					add(model.Message{Role: model.RoleTool, Tool: pt.FunctionResponse.Name, Text: scanutil.CompactJSON(pt.FunctionResponse.Response, 400)})
				}
			}
		}
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("qwen: reading %s (transcript would be truncated): %w", path, err)
	}
	if !sawRecord {
		return nil, nil // not a qwen chat file
	}
	if p.Session.UpdatedAt.IsZero() {
		if fi, err := os.Stat(path); err == nil {
			p.Session.UpdatedAt = fi.ModTime()
		}
	}
	p.Session.Title = customTitle
	if p.Session.Title == "" {
		p.Session.Title = scanutil.Truncate(firstUser, 80)
	}
	return p, nil
}

// partsText joins the non-thought text parts of a Content value.
func partsText(parts []part) string {
	var texts []string
	for _, p := range parts {
		if p.Thought {
			continue
		}
		if strings.TrimSpace(p.Text) != "" {
			texts = append(texts, p.Text)
		}
	}
	return strings.TrimSpace(strings.Join(texts, "\n"))
}

func (h *Harness) ResumeCmd(s *model.Session) (string, []string) {
	return s.Cwd, []string{"qwen", "--resume", s.ID}
}
