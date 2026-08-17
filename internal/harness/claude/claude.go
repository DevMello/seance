// Package claude reads and writes Claude Code session stores
// (~/.claude/projects/<munged-cwd>/<sessionId>.jsonl).
//
// Format notes (verified against Claude Code 2.1.161-2.1.227 stores):
//   - the filename UUID is the resume lookup key; the sessionId field inside
//     records is not consulted by `claude --resume`
//   - discovery is cwd-scoped through the munged project dir name
//   - a record must carry a timestamp or the session is not found
//
// type=user/assistant records carry the transcript; sidecar records
// (last-prompt, ai-title, custom-title, queue-operation, ...) carry metadata.
package claude

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/DevMello/seance-tui/internal/model"
	"github.com/DevMello/seance-tui/internal/scanutil"
	"github.com/DevMello/seance-tui/internal/uid"
)

const Name = "claude"

// Harness scans and writes a Claude Code store rooted at Root (the directory
// that contains projects/, i.e. ~/.claude).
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

// MungeCwd maps an absolute path to Claude Code's project directory name:
// every character that is not ASCII alphanumeric or '-' becomes '-'.
func MungeCwd(cwd string) string {
	var b strings.Builder
	for _, r := range cwd {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' {
			b.WriteRune(r)
		} else {
			b.WriteByte('-')
		}
	}
	return b.String()
}

type line struct {
	Type             string          `json:"type"`
	UUID             string          `json:"uuid"`
	Timestamp        string          `json:"timestamp"`
	Cwd              string          `json:"cwd"`
	IsMeta           bool            `json:"isMeta"`
	IsCompactSummary bool            `json:"isCompactSummary"`
	Subtype          string          `json:"subtype"`
	Message          json.RawMessage `json:"message"`
	CustomTitle      string          `json:"customTitle"`
	AITitle          string          `json:"aiTitle"`
}

type msgBody struct {
	Role    string          `json:"role"`
	Model   string          `json:"model"`
	Content json.RawMessage `json:"content"`
}

type block struct {
	Type     string          `json:"type"`
	Text     string          `json:"text"`
	Thinking string          `json:"thinking"`
	Name     string          `json:"name"`
	Input    json.RawMessage `json:"input"`
	Content  json.RawMessage `json:"content"`
}

func (h *Harness) Scan() ([]model.Session, error) {
	dirs, err := os.ReadDir(h.projectsDir())
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("claude: reading %s: %w", h.projectsDir(), err)
	}
	var out []model.Session
	for _, d := range dirs {
		if !d.IsDir() {
			continue
		}
		files, err := filepath.Glob(filepath.Join(h.projectsDir(), d.Name(), "*.jsonl"))
		if err != nil {
			continue
		}
		for _, f := range files {
			s, err := h.parseFile(f, false)
			if err != nil || s == nil {
				continue // unreadable or empty file: not a listable session
			}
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
		return nil, fmt.Errorf("claude: %s holds no transcript records", s.Path)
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
		return nil, fmt.Errorf("claude: opening %s: %w", path, err)
	}
	defer f.Close()

	p := parsed{Session: model.Session{
		Harness: Name,
		ID:      strings.TrimSuffix(filepath.Base(path), ".jsonl"),
		Path:    path,
	}}
	var customTitle, aiTitle, firstUserText string

	sc := scanutil.NewScanner(f)
	for sc.Scan() {
		var l line
		if err := json.Unmarshal(sc.Bytes(), &l); err != nil {
			continue // corrupt line: skip, per the harness's own reader behavior
		}
		if p.Session.Cwd == "" && l.Cwd != "" {
			p.Session.Cwd = l.Cwd
		}
		if t, err := time.Parse(time.RFC3339, l.Timestamp); err == nil {
			if p.Session.CreatedAt.IsZero() || t.Before(p.Session.CreatedAt) {
				p.Session.CreatedAt = t
			}
			if t.After(p.Session.UpdatedAt) {
				p.Session.UpdatedAt = t
			}
		}
		switch l.Type {
		case "custom-title":
			customTitle = l.CustomTitle
		case "ai-title":
			aiTitle = l.AITitle
		case "system":
			if l.Subtype == "compact_boundary" {
				p.add(withMsgs, model.Message{Role: model.RoleSystem, Text: "conversation compacted", Time: parseTime(l.Timestamp)})
			}
		case "user", "assistant":
			var m msgBody
			if err := json.Unmarshal(l.Message, &m); err != nil {
				continue
			}
			h.extract(&p, withMsgs, &l, &m, &firstUserText)
			if l.Type == "assistant" && m.Model != "" && m.Model != "<synthetic>" {
				p.Session.Model = m.Model
			}
		}
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("claude: reading %s (transcript would be truncated): %w", path, err)
	}
	if p.Session.NumMsgs == 0 && customTitle == "" {
		return nil, nil // metadata-only file (e.g. lone queue-operation): skip
	}
	switch {
	case customTitle != "":
		p.Session.Title = customTitle
	case aiTitle != "":
		p.Session.Title = aiTitle
	default:
		p.Session.Title = scanutil.Truncate(firstUserText, 80)
	}
	if fi, err := os.Stat(path); err == nil && p.Session.UpdatedAt.IsZero() {
		p.Session.UpdatedAt = fi.ModTime()
	}
	return &p, nil
}

func (p *parsed) add(withMsgs bool, m model.Message) {
	if m.Role == model.RoleUser || m.Role == model.RoleAssistant {
		p.Session.NumMsgs++
	}
	if withMsgs {
		p.Msgs = append(p.Msgs, m)
	}
}

func (h *Harness) extract(p *parsed, withMsgs bool, l *line, m *msgBody, firstUserText *string) {
	t := parseTime(l.Timestamp)
	// user content may be a bare string
	var s string
	if err := json.Unmarshal(m.Content, &s); err == nil {
		if l.Type == "user" {
			role := model.RoleUser
			if l.IsCompactSummary {
				role = model.RoleSystem
			}
			p.add(withMsgs, model.Message{Role: role, Text: s, Time: t})
			noteFirstUser(firstUserText, l, s)
		}
		return
	}
	var blocks []block
	if err := json.Unmarshal(m.Content, &blocks); err != nil {
		return
	}
	for _, b := range blocks {
		switch b.Type {
		case "text":
			role := model.RoleAssistant
			if l.Type == "user" {
				role = model.RoleUser
				noteFirstUser(firstUserText, l, b.Text)
			}
			if l.IsCompactSummary {
				role = model.RoleSystem
			}
			p.add(withMsgs, model.Message{Role: role, Text: b.Text, Time: t})
		case "tool_use":
			p.add(withMsgs, model.Message{Role: model.RoleTool, Tool: b.Name, Text: scanutil.CompactJSON(b.Input, 400), Time: t})
		case "tool_result":
			p.add(withMsgs, model.Message{Role: model.RoleTool, Text: flattenToolResult(b.Content), Time: t})
		case "thinking":
			// omitted from transcripts: reasoning is not conversation content
		}
	}
}

func noteFirstUser(dst *string, l *line, text string) {
	if *dst != "" || l.IsMeta || l.IsCompactSummary {
		return
	}
	tt := strings.TrimSpace(text)
	if tt == "" || strings.HasPrefix(tt, "<command-") || strings.HasPrefix(tt, "[Request interrupted") {
		return
	}
	*dst = tt
}

func flattenToolResult(raw json.RawMessage) string {
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return s
	}
	var blocks []block
	if err := json.Unmarshal(raw, &blocks); err == nil {
		var parts []string
		for _, b := range blocks {
			if b.Type == "text" && b.Text != "" {
				parts = append(parts, b.Text)
			}
		}
		return strings.Join(parts, "\n")
	}
	return scanutil.CompactJSON(raw, 400)
}

func parseTime(s string) time.Time {
	t, _ := time.Parse(time.RFC3339, s)
	return t
}

func (h *Harness) ResumeCmd(s *model.Session) (string, []string) {
	return s.Cwd, []string{"claude", "--resume", s.ID}
}

// Write transplants a transcript into the store so `claude --resume <id>` run
// from cwd finds it. Verified load-bearing minimum: munged dir name, filename
// UUID, type/message/timestamp per record.
func (h *Harness) Write(title, cwd, srcHarness string, msgs []model.Message) (model.WriteResult, error) {
	if cwd == "" {
		return model.WriteResult{}, fmt.Errorf("claude: session has no project directory; cannot choose a store dir")
	}
	id := uid.V4()
	dir := filepath.Join(h.projectsDir(), MungeCwd(cwd))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return model.WriteResult{}, fmt.Errorf("claude: creating %s: %w", dir, err)
	}
	path := filepath.Join(dir, id+".jsonl")
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return model.WriteResult{}, fmt.Errorf("claude: creating %s: %w", path, err)
	}
	defer f.Close()
	w := bufio.NewWriter(f)

	now := time.Now().UTC()
	var parent *string
	lastUser := ""
	emit := func(rec map[string]any) error {
		b, err := json.Marshal(rec)
		if err != nil {
			return err
		}
		if _, err := w.Write(append(b, '\n')); err != nil {
			return fmt.Errorf("claude: writing %s: %w", path, err)
		}
		return nil
	}
	envelope := func(typ string, t time.Time, message any) map[string]any {
		u := uid.V4()
		rec := map[string]any{
			"type": typ, "uuid": u, "parentUuid": parent,
			"timestamp": t.UTC().Format("2006-01-02T15:04:05.000Z"),
			"sessionId": id, "cwd": cwd, "userType": "external", "isSidechain": false,
			"message": message,
		}
		parent = &u
		return rec
	}
	userRec := func(t time.Time, text string) map[string]any {
		return envelope("user", t, map[string]any{"role": "user", "content": text})
	}
	asstRec := func(t time.Time, text string) map[string]any {
		return envelope("assistant", t, map[string]any{
			"role": "assistant", "type": "message", "model": "<synthetic>",
			"content": []map[string]string{{"type": "text", "text": text}},
		})
	}

	preamble := fmt.Sprintf("[Imported from a %s session via seance on %s. The conversation below happened there; continue it here.]",
		srcHarness, now.Format("2006-01-02"))
	if err := emit(userRec(now, preamble)); err != nil {
		return model.WriteResult{}, err
	}
	for _, m := range msgs {
		t := m.Time
		if t.IsZero() {
			t = now
		}
		var rec map[string]any
		switch m.Role {
		case model.RoleUser:
			rec = userRec(t, m.Text)
			lastUser = m.Text
		case model.RoleAssistant:
			rec = asstRec(t, m.Text)
		case model.RoleTool:
			rec = asstRec(t, scanutil.FoldTool(m))
		case model.RoleSystem:
			rec = userRec(t, "[context] "+m.Text)
		default:
			continue
		}
		if err := emit(rec); err != nil {
			return model.WriteResult{}, err
		}
	}
	leaf := *parent
	if err := emit(map[string]any{"type": "last-prompt", "lastPrompt": scanutil.Truncate(lastUser, 200), "leafUuid": leaf, "sessionId": id}); err != nil {
		return model.WriteResult{}, err
	}
	if err := emit(map[string]any{"type": "custom-title", "customTitle": scanutil.Truncate("[seance] "+title, 100), "sessionId": id}); err != nil {
		return model.WriteResult{}, err
	}
	if err := w.Flush(); err != nil {
		return model.WriteResult{}, fmt.Errorf("claude: writing %s: %w", path, err)
	}
	return model.WriteResult{Path: path, SessionID: id, Cwd: cwd, ResumeCmd: []string{"claude", "--resume", id}}, nil
}
