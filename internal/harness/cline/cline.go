// Package cline reads Cline task stores. Cline has three storage
// generations, all still on disk and all readable:
//
//	gen1: <VS Code globalStorage>/saoudrizwan.claude-dev/{state/taskHistory.json, tasks/<id>/}
//	gen2: ~/.cline/data/{state/taskHistory.json, tasks/<id>/}      (same shapes, new root)
//	gen3: ~/.cline/data/sessions/<id>/{<id>.json, <id>.messages.json}  (SDK manifests)
//
// Task transcripts are Anthropic-style message arrays
// (api_conversation_history.json); SDK sessions carry a manifest plus a
// wrapped message file. Read-only: the SDK record store is SQLite-backed and
// resume-side validation is unverified.
package cline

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

const Name = "cline"

// Harness scans one or more Cline roots (each holding tasks/ and/or sessions/).
type Harness struct {
	Roots []string
}

func New(roots ...string) *Harness { return &Harness{Roots: roots} }

func (h *Harness) Name() string { return Name }

func (h *Harness) StorePresent() bool {
	for _, root := range h.Roots {
		for _, sub := range []string{"tasks", "sessions"} {
			if fi, err := os.Stat(filepath.Join(root, sub)); err == nil && fi.IsDir() {
				return true
			}
		}
	}
	return false
}

// historyItem is the taskHistory.json entry shape (gen1/gen2).
type historyItem struct {
	ID    string `json:"id"`
	Ts    int64  `json:"ts"`
	Task  string `json:"task"`
	Cwd   string `json:"cwdOnTaskInitialization"`
	Model string `json:"modelId"`
}

// manifest is the SDK session manifest (gen3), <id>.json.
type manifest struct {
	SessionID string `json:"session_id"`
	StartedAt string `json:"started_at"`
	EndedAt   string `json:"ended_at"`
	Cwd       string `json:"cwd"`
	Provider  string `json:"provider"`
	Model     string `json:"model"`
	Prompt    string `json:"prompt"`
	Metadata  struct {
		Title string `json:"title"`
	} `json:"metadata"`
}

func (h *Harness) Scan() ([]model.Session, error) {
	var out []model.Session
	for _, root := range h.Roots {
		hist := readTaskHistory(filepath.Join(root, "state", "taskHistory.json"))
		if dirs, err := os.ReadDir(filepath.Join(root, "tasks")); err == nil {
			for _, d := range dirs {
				if !d.IsDir() {
					continue
				}
				s, err := parseTaskDir(filepath.Join(root, "tasks", d.Name()), hist[d.Name()], false)
				if err != nil || s == nil {
					continue
				}
				out = append(out, s.Session)
			}
		}
		if dirs, err := os.ReadDir(filepath.Join(root, "sessions")); err == nil {
			for _, d := range dirs {
				if !d.IsDir() {
					continue
				}
				s, err := parseSDKDir(filepath.Join(root, "sessions", d.Name()), false)
				if err != nil || s == nil {
					continue
				}
				out = append(out, s.Session)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].UpdatedAt.After(out[j].UpdatedAt) })
	return out, nil
}

func readTaskHistory(path string) map[string]historyItem {
	out := map[string]historyItem{}
	b, err := os.ReadFile(path)
	if err != nil {
		return out
	}
	var items []historyItem
	if json.Unmarshal(bytes.TrimPrefix(b, []byte{0xEF, 0xBB, 0xBF}), &items) != nil {
		return out
	}
	for _, it := range items {
		out[it.ID] = it
	}
	return out
}

func (h *Harness) Load(s *model.Session) ([]model.Message, error) {
	if _, err := os.Stat(filepath.Join(s.Path, "api_conversation_history.json")); err == nil {
		p, err := parseTaskDir(s.Path, historyItem{Task: s.Title, Cwd: s.Cwd, Model: s.Model}, true)
		if err != nil {
			return nil, err
		}
		return p.Msgs, nil
	}
	p, err := parseSDKDir(s.Path, true)
	if err != nil {
		return nil, err
	}
	if p == nil {
		return nil, fmt.Errorf("cline: %s has no readable transcript", s.Path)
	}
	return p.Msgs, nil
}

type parsed struct {
	Session model.Session
	Msgs    []model.Message
}

func parseTaskDir(dir string, hist historyItem, withMsgs bool) (*parsed, error) {
	b, err := os.ReadFile(filepath.Join(dir, "api_conversation_history.json"))
	if err != nil {
		return nil, nil // not a task dir
	}
	r, err := taskdir.ParseMessages(b, withMsgs)
	if err != nil {
		return nil, fmt.Errorf("cline: parsing %s: %w", dir, err)
	}
	p := &parsed{Session: model.Session{
		Harness: Name, ID: filepath.Base(dir), Path: dir,
		Cwd: hist.Cwd, Title: hist.Task, Model: hist.Model, NumMsgs: r.NumMsgs,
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

func parseSDKDir(dir string, withMsgs bool) (*parsed, error) {
	base := filepath.Base(dir)
	mb, err := os.ReadFile(filepath.Join(dir, base+".json"))
	if err != nil {
		return nil, nil // not an SDK session dir
	}
	var m manifest
	if err := json.Unmarshal(bytes.TrimPrefix(mb, []byte{0xEF, 0xBB, 0xBF}), &m); err != nil {
		return nil, fmt.Errorf("cline: parsing manifest %s: %w", dir, err)
	}
	id := m.SessionID
	if id == "" {
		id = base
	}
	p := &parsed{Session: model.Session{
		Harness: Name, ID: id, Path: dir, Cwd: filepath.FromSlash(m.Cwd),
		Title: m.Metadata.Title, Model: m.Model,
	}}
	p.Session.CreatedAt, _ = time.Parse(time.RFC3339, m.StartedAt)
	p.Session.UpdatedAt, _ = time.Parse(time.RFC3339, m.EndedAt)
	if p.Session.UpdatedAt.IsZero() {
		if fi, err := os.Stat(dir); err == nil {
			p.Session.UpdatedAt = fi.ModTime()
		}
	}
	if b, err := os.ReadFile(filepath.Join(dir, base+".messages.json")); err == nil {
		if raw := messagesArray(b); raw != nil {
			r, err := taskdir.ParseMessages(raw, withMsgs)
			if err != nil {
				return nil, fmt.Errorf("cline: parsing messages %s: %w", dir, err)
			}
			p.Session.NumMsgs = r.NumMsgs
			p.Msgs = r.Msgs
			if p.Session.Title == "" {
				p.Session.Title = scanutil.Truncate(r.FirstUser, 80)
			}
		}
	}
	if p.Session.Title == "" {
		p.Session.Title = scanutil.Truncate(strings.TrimSpace(m.Prompt), 80)
	}
	return p, nil
}

// messagesArray unwraps a <id>.messages.json payload: either
// {"messages":[...]} or a bare array (both shapes are accepted by Cline).
func messagesArray(b []byte) json.RawMessage {
	b = bytes.TrimPrefix(b, []byte{0xEF, 0xBB, 0xBF})
	var wrapped struct {
		Messages json.RawMessage `json:"messages"`
	}
	if json.Unmarshal(b, &wrapped) == nil && len(wrapped.Messages) > 0 {
		return wrapped.Messages
	}
	if bytes.HasPrefix(bytes.TrimSpace(b), []byte("[")) {
		return b
	}
	return nil
}

// ResumeCmd opens the Cline CLI, which shares this store; sessions are then
// in its history picker. There is no verified resume-by-id flag.
func (h *Harness) ResumeCmd(s *model.Session) (string, []string) {
	return s.Cwd, []string{"cline"}
}
