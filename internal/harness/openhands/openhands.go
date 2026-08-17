// Package openhands reads OpenHands CLI conversation stores
// (~/.openhands/conversations/<hex32>/events/event-00000-<id>.json, one JSON
// event per file). Only MessageEvent records carry conversation text; action
// and observation events are omitted because their schemas are tool-class
// specific. Cwd and model are not recorded in the event stream. Read-only:
// events validate strictly (extra fields forbidden) against the installed
// SDK, so foreign writes would be fragile.
package openhands

import (
	"bytes"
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

const Name = "openhands"

// Harness scans an OpenHands store rooted at Root (~/.openhands).
type Harness struct {
	Root string
}

func New(root string) *Harness { return &Harness{Root: root} }

func (h *Harness) Name() string { return Name }

func (h *Harness) convDir() string { return filepath.Join(h.Root, "conversations") }

func (h *Harness) StorePresent() bool {
	fi, err := os.Stat(h.convDir())
	return err == nil && fi.IsDir()
}

type event struct {
	Kind       string `json:"kind"`
	Timestamp  string `json:"timestamp"`
	Source     string `json:"source"` // user | agent | environment
	LLMMessage *struct {
		Role    string `json:"role"`
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
	} `json:"llm_message"`
}

func (h *Harness) Scan() ([]model.Session, error) {
	dirs, err := os.ReadDir(h.convDir())
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("openhands: reading %s: %w", h.convDir(), err)
	}
	var out []model.Session
	for _, d := range dirs {
		if !d.IsDir() {
			continue
		}
		s, err := h.parseDir(filepath.Join(h.convDir(), d.Name()), false)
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
		return nil, fmt.Errorf("openhands: %s has no events", s.Path)
	}
	return p.Msgs, nil
}

type parsed struct {
	Session model.Session
	Msgs    []model.Message
}

func (h *Harness) parseDir(dir string, withMsgs bool) (*parsed, error) {
	eventsDir := filepath.Join(dir, "events")
	files, err := os.ReadDir(eventsDir)
	if err != nil || len(files) == 0 {
		return nil, nil // not a conversation dir
	}
	var names []string
	for _, f := range files {
		if !f.IsDir() && strings.HasPrefix(f.Name(), "event-") && strings.HasSuffix(f.Name(), ".json") {
			names = append(names, f.Name())
		}
	}
	if len(names) == 0 {
		return nil, nil
	}
	sort.Strings(names) // zero-padded indices give chronological order

	p := &parsed{Session: model.Session{Harness: Name, ID: filepath.Base(dir), Path: dir}}
	var firstUser string
	for _, name := range names {
		b, err := os.ReadFile(filepath.Join(eventsDir, name))
		if err != nil {
			continue
		}
		var e event
		if json.Unmarshal(bytes.TrimPrefix(b, []byte{0xEF, 0xBB, 0xBF}), &e) != nil {
			continue
		}
		t, _ := time.Parse(time.RFC3339, e.Timestamp)
		if t.IsZero() {
			// SDK timestamps have no zone suffix in some builds.
			t, _ = time.Parse("2006-01-02T15:04:05.999999", e.Timestamp)
		}
		if !t.IsZero() {
			if p.Session.CreatedAt.IsZero() {
				p.Session.CreatedAt = t
			}
			p.Session.UpdatedAt = t
		}
		if e.Kind != "MessageEvent" || e.LLMMessage == nil {
			continue
		}
		var texts []string
		for _, c := range e.LLMMessage.Content {
			if c.Type == "text" && strings.TrimSpace(c.Text) != "" {
				texts = append(texts, c.Text)
			}
		}
		text := strings.TrimSpace(strings.Join(texts, "\n"))
		if text == "" {
			continue
		}
		role := model.RoleAssistant
		if e.Source == "user" || e.LLMMessage.Role == "user" {
			role = model.RoleUser
			if firstUser == "" {
				firstUser = text
			}
		}
		p.Session.NumMsgs++
		if withMsgs {
			p.Msgs = append(p.Msgs, model.Message{Role: role, Text: text, Time: t})
		}
	}
	if p.Session.UpdatedAt.IsZero() {
		if fi, err := os.Stat(dir); err == nil {
			p.Session.UpdatedAt = fi.ModTime()
		}
	}
	p.Session.Title = scanutil.Truncate(firstUser, 80)
	return p, nil
}

func (h *Harness) ResumeCmd(s *model.Session) (string, []string) {
	return s.Cwd, []string{"openhands", "--resume", s.ID}
}
