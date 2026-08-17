// Package kimi reads Kimi Code CLI session stores
// (~/.kimi-code/sessions/wd_<slug>_<sha12>/<session_id>/ with state.json
// metadata and agents/main/wire.jsonl event streams). The wire file's first
// line must be a protocol metadata record; transcripts come from
// context.append_message events. Read-only.
package kimi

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

const Name = "kimi"

// Harness scans a Kimi Code home rooted at Root (~/.kimi-code).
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

// state is the per-session state.json. createdAt/updatedAt are ISO strings
// or epoch numbers depending on version.
type state struct {
	CreatedAt  json.RawMessage `json:"createdAt"`
	UpdatedAt  json.RawMessage `json:"updatedAt"`
	Title      string          `json:"title"`
	LastPrompt string          `json:"lastPrompt"`
}

// wireRecord is one agents/main/wire.jsonl line.
type wireRecord struct {
	Type    string `json:"type"`
	Time    int64  `json:"time"`
	Cwd     string `json:"cwd"`     // config.update
	Model   string `json:"model"`   // usage.record
	Message *struct {
		Role    string `json:"role"`
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
	} `json:"message"` // context.append_message
}

func (h *Harness) Scan() ([]model.Session, error) {
	buckets, err := os.ReadDir(h.sessionsDir())
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("kimi: reading %s: %w", h.sessionsDir(), err)
	}
	var out []model.Session
	for _, bucket := range buckets {
		if !bucket.IsDir() {
			continue
		}
		sessDirs, err := os.ReadDir(filepath.Join(h.sessionsDir(), bucket.Name()))
		if err != nil {
			continue
		}
		for _, d := range sessDirs {
			if !d.IsDir() {
				continue
			}
			p, err := h.parseDir(filepath.Join(h.sessionsDir(), bucket.Name(), d.Name()), false)
			if err != nil || p == nil {
				continue
			}
			out = append(out, p.Session)
		}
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
		return nil, fmt.Errorf("kimi: %s is not a session dir", s.Path)
	}
	return p.Msgs, nil
}

type parsed struct {
	Session model.Session
	Msgs    []model.Message
}

func (h *Harness) parseDir(dir string, withMsgs bool) (*parsed, error) {
	sb, err := os.ReadFile(filepath.Join(dir, "state.json"))
	if err != nil {
		return nil, nil // not a session dir
	}
	var st state
	if err := json.Unmarshal(bytes.TrimPrefix(sb, []byte{0xEF, 0xBB, 0xBF}), &st); err != nil {
		return nil, fmt.Errorf("kimi: parsing state.json in %s: %w", dir, err)
	}
	p := &parsed{Session: model.Session{
		Harness: Name, ID: filepath.Base(dir), Path: dir, Title: st.Title,
	}}
	p.Session.CreatedAt = flexTime(st.CreatedAt)
	p.Session.UpdatedAt = flexTime(st.UpdatedAt)

	wf, err := os.Open(filepath.Join(dir, "agents", "main", "wire.jsonl"))
	if err == nil {
		defer wf.Close()
		var firstUser string
		sc := scanutil.NewScanner(wf)
		for sc.Scan() {
			var rec wireRecord
			if json.Unmarshal(sc.Bytes(), &rec) != nil {
				continue
			}
			switch rec.Type {
			case "config.update":
				if rec.Cwd != "" {
					p.Session.Cwd = rec.Cwd
				}
			case "usage.record":
				if rec.Model != "" {
					p.Session.Model = rec.Model
				}
			case "context.append_message":
				if rec.Message == nil {
					continue
				}
				var texts []string
				for _, c := range rec.Message.Content {
					if c.Type == "text" && strings.TrimSpace(c.Text) != "" {
						texts = append(texts, c.Text)
					}
				}
				text := strings.TrimSpace(strings.Join(texts, "\n"))
				if text == "" {
					continue
				}
				role := model.RoleAssistant
				if rec.Message.Role == "user" {
					role = model.RoleUser
					if firstUser == "" {
						firstUser = text
					}
				}
				p.Session.NumMsgs++
				var t time.Time
				if rec.Time > 0 {
					t = time.UnixMilli(rec.Time)
				}
				if withMsgs {
					p.Msgs = append(p.Msgs, model.Message{Role: role, Text: text, Time: t})
				}
			}
		}
		if err := sc.Err(); err != nil {
			return nil, fmt.Errorf("kimi: reading %s (transcript would be truncated): %w", dir, err)
		}
		if p.Session.Title == "" {
			p.Session.Title = scanutil.Truncate(firstUser, 80)
		}
	}
	if p.Session.Title == "" {
		p.Session.Title = scanutil.Truncate(st.LastPrompt, 80)
	}
	if p.Session.UpdatedAt.IsZero() {
		if fi, err := os.Stat(dir); err == nil {
			p.Session.UpdatedAt = fi.ModTime()
		}
	}
	return p, nil
}

// flexTime parses a createdAt/updatedAt value that is either an ISO string
// or an epoch-milliseconds number.
func flexTime(raw json.RawMessage) time.Time {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		t, _ := time.Parse(time.RFC3339, s)
		return t
	}
	var ms int64
	if json.Unmarshal(raw, &ms) == nil && ms > 0 {
		return time.UnixMilli(ms)
	}
	return time.Time{}
}

func (h *Harness) ResumeCmd(s *model.Session) (string, []string) {
	return s.Cwd, []string{"kimi", "--session", s.ID}
}
