// Package opencode reads legacy OpenCode JSON stores
// (~/.local/share/opencode/storage/{session,message,part}/...). OpenCode
// v1.2.0 (2026-02) migrated sessions into opencode.db (SQLite), which seance
// deliberately does not read — but the migration left the JSON files in
// place, so pre-1.2 history remains readable here. Sessions created after
// the migration do not appear.
package opencode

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

const Name = "opencode"

// Harness scans an OpenCode data dir rooted at Root (~/.local/share/opencode).
type Harness struct {
	Root string
}

func New(root string) *Harness { return &Harness{Root: root} }

func (h *Harness) Name() string { return Name }

func (h *Harness) storageDir() string { return filepath.Join(h.Root, "storage") }

func (h *Harness) StorePresent() bool {
	fi, err := os.Stat(filepath.Join(h.storageDir(), "session"))
	return err == nil && fi.IsDir()
}

// info is a storage/session/<projectID>/ses_*.json document.
type info struct {
	ID        string `json:"id"`
	Directory string `json:"directory"`
	Title     string `json:"title"`
	Time      struct {
		Created int64 `json:"created"`
		Updated int64 `json:"updated"`
	} `json:"time"`
}

// msg is a storage/message/<sessionID>/msg_*.json document.
type msg struct {
	ID      string `json:"id"`
	Role    string `json:"role"`
	ModelID string `json:"modelID"`
	Time    struct {
		Created int64 `json:"created"`
	} `json:"time"`
}

// prt is a storage/part/<messageID>/prt_*.json document.
type prt struct {
	Type  string          `json:"type"`
	Text  string          `json:"text"`
	Tool  string          `json:"tool"`
	State json.RawMessage `json:"state"`
}

func (h *Harness) Scan() ([]model.Session, error) {
	sessRoot := filepath.Join(h.storageDir(), "session")
	projDirs, err := os.ReadDir(sessRoot)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("opencode: reading %s: %w", sessRoot, err)
	}
	var out []model.Session
	for _, proj := range projDirs {
		if !proj.IsDir() {
			continue
		}
		files, err := os.ReadDir(filepath.Join(sessRoot, proj.Name()))
		if err != nil {
			continue
		}
		for _, f := range files {
			if f.IsDir() || !strings.HasPrefix(f.Name(), "ses_") || !strings.HasSuffix(f.Name(), ".json") {
				continue
			}
			path := filepath.Join(sessRoot, proj.Name(), f.Name())
			s, err := h.parseSession(path)
			if err != nil || s == nil {
				continue
			}
			out = append(out, *s)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].UpdatedAt.After(out[j].UpdatedAt) })
	return out, nil
}

func (h *Harness) parseSession(path string) (*model.Session, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var in info
	if err := json.Unmarshal(bytes.TrimPrefix(b, []byte{0xEF, 0xBB, 0xBF}), &in); err != nil {
		return nil, fmt.Errorf("opencode: parsing %s: %w", path, err)
	}
	if in.ID == "" {
		return nil, nil
	}
	s := &model.Session{
		Harness: Name, ID: in.ID, Path: path,
		Cwd: filepath.FromSlash(in.Directory), Title: in.Title,
	}
	if in.Time.Created > 0 {
		s.CreatedAt = time.UnixMilli(in.Time.Created)
	}
	if in.Time.Updated > 0 {
		s.UpdatedAt = time.UnixMilli(in.Time.Updated)
	} else if fi, err := os.Stat(path); err == nil {
		s.UpdatedAt = fi.ModTime()
	}
	// Counting messages is a cheap dir listing; roles need the files, so the
	// count includes every message record (user and assistant only exist).
	if entries, err := os.ReadDir(filepath.Join(h.storageDir(), "message", in.ID)); err == nil {
		for _, e := range entries {
			if !e.IsDir() && strings.HasPrefix(e.Name(), "msg_") {
				s.NumMsgs++
			}
		}
	}
	return s, nil
}

func (h *Harness) Load(s *model.Session) ([]model.Message, error) {
	msgDir := filepath.Join(h.storageDir(), "message", s.ID)
	entries, err := os.ReadDir(msgDir)
	if err != nil {
		return nil, fmt.Errorf("opencode: session %s has no message dir: %w", s.ID, err)
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasPrefix(e.Name(), "msg_") && strings.HasSuffix(e.Name(), ".json") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names) // msg_ ids are ascending
	var out []model.Message
	for _, name := range names {
		b, err := os.ReadFile(filepath.Join(msgDir, name))
		if err != nil {
			continue
		}
		var m msg
		if json.Unmarshal(bytes.TrimPrefix(b, []byte{0xEF, 0xBB, 0xBF}), &m) != nil {
			continue
		}
		role := model.RoleUser
		if m.Role == "assistant" {
			role = model.RoleAssistant
		}
		var t time.Time
		if m.Time.Created > 0 {
			t = time.UnixMilli(m.Time.Created)
		}
		out = append(out, h.partMessages(m.ID, role, t)...)
	}
	return out, nil
}

// partMessages reads storage/part/<messageID>/prt_*.json for one message.
func (h *Harness) partMessages(msgID string, role model.Role, t time.Time) []model.Message {
	partDir := filepath.Join(h.storageDir(), "part", msgID)
	entries, err := os.ReadDir(partDir)
	if err != nil {
		return nil
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasPrefix(e.Name(), "prt_") && strings.HasSuffix(e.Name(), ".json") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	var out []model.Message
	for _, name := range names {
		b, err := os.ReadFile(filepath.Join(partDir, name))
		if err != nil {
			continue
		}
		var p prt
		if json.Unmarshal(bytes.TrimPrefix(b, []byte{0xEF, 0xBB, 0xBF}), &p) != nil {
			continue
		}
		switch p.Type {
		case "text":
			if txt := strings.TrimSpace(p.Text); txt != "" {
				out = append(out, model.Message{Role: role, Text: txt, Time: t})
			}
		case "tool":
			out = append(out, model.Message{Role: model.RoleTool, Tool: p.Tool, Text: scanutil.CompactJSON(p.State, 400), Time: t})
		}
		// reasoning / file / step-start / ... are omitted.
	}
	return out
}

func (h *Harness) ResumeCmd(s *model.Session) (string, []string) {
	return s.Cwd, []string{"opencode", "--session", s.ID}
}
