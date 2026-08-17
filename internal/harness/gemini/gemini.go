// Package gemini reads Google Gemini CLI session stores
// (~/.gemini/tmp/<project-id>/chats/session-*.json[l]). Read-only: writing
// into Gemini's store requires an untested slug-registry ownership dance and
// is out of scope.
//
// Two on-disk generations are handled (both observed locally):
//   - legacy (2025): one JSON object per chat file, sha256-named project dirs
//   - current (v0.40.x): JSONL with a header line, slug-named project dirs
//     registered in ~/.gemini/projects.json, plus {"$set":{...}} patch records
package gemini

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

const Name = "gemini"

// Harness scans a Gemini store rooted at Root (~/.gemini).
type Harness struct {
	Root string
}

func New(root string) *Harness { return &Harness{Root: root} }

func (h *Harness) Name() string { return Name }

func (h *Harness) tmpDir() string { return filepath.Join(h.Root, "tmp") }

func (h *Harness) StorePresent() bool {
	fi, err := os.Stat(h.tmpDir())
	return err == nil && fi.IsDir()
}

// projectPaths returns dir-name -> real project path, from projects.json
// (current generation) with .project_root markers as fallback.
func (h *Harness) projectPaths() map[string]string {
	out := map[string]string{}
	var reg struct {
		Projects map[string]string `json:"projects"`
	}
	if b, err := os.ReadFile(filepath.Join(h.Root, "projects.json")); err == nil {
		if json.Unmarshal(b, &reg) == nil {
			for path, slug := range reg.Projects {
				out[slug] = path
			}
		}
	}
	dirs, _ := os.ReadDir(h.tmpDir())
	for _, d := range dirs {
		if !d.IsDir() || out[d.Name()] != "" {
			continue
		}
		if b, err := os.ReadFile(filepath.Join(h.tmpDir(), d.Name(), ".project_root")); err == nil {
			out[d.Name()] = strings.TrimSpace(string(b))
		}
	}
	return out
}

// legacy chat file: one JSON object
type legacyChat struct {
	SessionID   string       `json:"sessionId"`
	StartTime   string       `json:"startTime"`
	LastUpdated string       `json:"lastUpdated"`
	Messages    []chatRecord `json:"messages"`
}

// chatRecord is one message in either generation. content is a string for
// legacy+model records and a Part array for current user records.
type chatRecord struct {
	ID        string          `json:"id"`
	Timestamp string          `json:"timestamp"`
	Type      string          `json:"type"`
	Content   json.RawMessage `json:"content"`
	Model     string          `json:"model"`
	ToolCalls []struct {
		Name string          `json:"name"`
		Args json.RawMessage `json:"args"`
	} `json:"toolCalls"`
}

// current chat file header line
type chatHeader struct {
	SessionID   string `json:"sessionId"`
	StartTime   string `json:"startTime"`
	LastUpdated string `json:"lastUpdated"`
}

func (h *Harness) Scan() ([]model.Session, error) {
	dirs, err := os.ReadDir(h.tmpDir())
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("gemini: reading %s: %w", h.tmpDir(), err)
	}
	paths := h.projectPaths()
	var out []model.Session
	for _, d := range dirs {
		if !d.IsDir() {
			continue
		}
		chats, _ := filepath.Glob(filepath.Join(h.tmpDir(), d.Name(), "chats", "session-*.json*"))
		for _, f := range chats {
			s, err := h.parseFile(f, false)
			if err != nil || s == nil {
				continue
			}
			s.Session.Cwd = paths[d.Name()]
			out = append(out, s.Session)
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
		return nil, fmt.Errorf("gemini: %s is not a recognized chat file", s.Path)
	}
	return p.Msgs, nil
}

type parsed struct {
	Session model.Session
	Msgs    []model.Message
}

func (h *Harness) parseFile(path string, withMsgs bool) (*parsed, error) {
	if strings.HasSuffix(path, ".jsonl") {
		return h.parseCurrent(path, withMsgs)
	}
	return h.parseLegacy(path, withMsgs)
}

func (h *Harness) parseLegacy(path string, withMsgs bool) (*parsed, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("gemini: opening %s: %w", path, err)
	}
	var c legacyChat
	if err := json.Unmarshal(b, &c); err != nil || c.SessionID == "" {
		return nil, nil
	}
	p := &parsed{Session: model.Session{Harness: Name, ID: c.SessionID, Path: path}}
	p.Session.CreatedAt, _ = time.Parse(time.RFC3339, c.StartTime)
	p.Session.UpdatedAt, _ = time.Parse(time.RFC3339, c.LastUpdated)
	h.finish(p, c.Messages, withMsgs)
	return p, nil
}

func (h *Harness) parseCurrent(path string, withMsgs bool) (*parsed, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("gemini: opening %s: %w", path, err)
	}
	defer f.Close()

	var p *parsed
	var records []chatRecord
	// current-generation model records are re-emitted with the same id once
	// tool calls resolve; the last emission of an id wins, in place
	seen := map[string]int{}

	sc := scanutil.NewScanner(f)
	for sc.Scan() {
		raw := sc.Bytes()
		if p == nil {
			var hd chatHeader
			if err := json.Unmarshal(raw, &hd); err != nil || hd.SessionID == "" {
				return nil, nil // first line must be the header
			}
			p = &parsed{Session: model.Session{Harness: Name, ID: hd.SessionID, Path: path}}
			p.Session.CreatedAt, _ = time.Parse(time.RFC3339, hd.StartTime)
			p.Session.UpdatedAt, _ = time.Parse(time.RFC3339, hd.LastUpdated)
			continue
		}
		var patch struct {
			Set *struct {
				LastUpdated string `json:"lastUpdated"`
			} `json:"$set"`
		}
		if err := json.Unmarshal(raw, &patch); err == nil && patch.Set != nil {
			if t, err := time.Parse(time.RFC3339, patch.Set.LastUpdated); err == nil {
				p.Session.UpdatedAt = t
			}
			continue
		}
		var r chatRecord
		if err := json.Unmarshal(raw, &r); err != nil || r.Type == "" {
			continue
		}
		if r.ID != "" {
			if idx, dup := seen[r.ID]; dup {
				records[idx] = r
				continue
			}
			seen[r.ID] = len(records)
		}
		records = append(records, r)
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("gemini: reading %s (transcript would be truncated): %w", path, err)
	}
	if p == nil {
		return nil, nil
	}
	h.finish(p, records, withMsgs)
	return p, nil
}

// finish extracts messages from deduplicated records and derives counts,
// title, and last-activity time.
func (h *Harness) finish(p *parsed, records []chatRecord, withMsgs bool) {
	var msgs []model.Message
	var firstUser string
	for i := range records {
		h.extract(p, &msgs, &records[i], &firstUser)
	}
	for _, m := range msgs {
		if m.Role == model.RoleUser || m.Role == model.RoleAssistant {
			p.Session.NumMsgs++
		}
	}
	p.Session.Title = scanutil.Truncate(firstUser, 80)
	if withMsgs {
		p.Msgs = msgs
	}
}

func (h *Harness) extract(p *parsed, msgs *[]model.Message, r *chatRecord, firstUser *string) {
	t, _ := time.Parse(time.RFC3339, r.Timestamp)
	if !t.IsZero() && t.After(p.Session.UpdatedAt) {
		p.Session.UpdatedAt = t
	}
	text := flattenContent(r.Content)
	switch r.Type {
	case "user":
		if strings.TrimSpace(text) == "" {
			return
		}
		if *firstUser == "" {
			*firstUser = text
		}
		*msgs = append(*msgs, model.Message{Role: model.RoleUser, Text: text, Time: t})
	case "gemini":
		if r.Model != "" {
			p.Session.Model = r.Model
		}
		if strings.TrimSpace(text) != "" {
			*msgs = append(*msgs, model.Message{Role: model.RoleAssistant, Text: text, Time: t})
		}
		for _, tc := range r.ToolCalls {
			*msgs = append(*msgs, model.Message{Role: model.RoleTool, Tool: tc.Name, Text: scanutil.CompactJSON(tc.Args, 400), Time: t})
		}
	}
}

// flattenContent handles content that is either a string (legacy, model
// records) or a Gemini API Part array (current user records).
func flattenContent(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return s
	}
	var parts []struct {
		Text string `json:"text"`
	}
	if err := json.Unmarshal(raw, &parts); err == nil {
		var texts []string
		for _, pt := range parts {
			if pt.Text != "" {
				texts = append(texts, pt.Text)
			}
		}
		return strings.Join(texts, "\n")
	}
	return ""
}

func (h *Harness) ResumeCmd(s *model.Session) (string, []string) {
	return s.Cwd, []string{"gemini", "--resume", s.ID}
}
