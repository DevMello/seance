// Package pi reads and writes pi coding agent session stores
// (~/.pi/agent/sessions/--<encoded-cwd>--/<ts>_<id>.jsonl).
//
// Format notes (verified against earendil-works/pi coding-agent source,
// session version 3):
//   - line 1 must be {"type":"session","id":...} or the file is rejected
//   - entries form a tree via id/parentId; the resume leaf is the last line
//   - discovery is a readdir of the encoded-cwd directory; `pi -c` picks the
//     newest mtime
//   - files missing "version":3 are treated as v1 and rewritten by migration,
//     so the writer always stamps version 3
package pi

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

const Name = "pi"

// Harness scans and writes a pi store rooted at Root (the directory that
// contains sessions/, i.e. ~/.pi/agent or $PI_CODING_AGENT_DIR).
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

// EncodeCwd maps an absolute path to pi's session directory name: strip one
// leading slash or backslash, replace every /, \ and : with '-', wrap in --.
func EncodeCwd(cwd string) string {
	s := strings.TrimPrefix(strings.TrimPrefix(cwd, "/"), "\\")
	s = strings.NewReplacer("/", "-", "\\", "-", ":", "-").Replace(s)
	return "--" + s + "--"
}

type header struct {
	Type      string `json:"type"`
	Version   int    `json:"version"`
	ID        string `json:"id"`
	Timestamp string `json:"timestamp"`
	Cwd       string `json:"cwd"`
}

type entry struct {
	Type      string          `json:"type"`
	ID        string          `json:"id"`
	Timestamp string          `json:"timestamp"`
	Message   json.RawMessage `json:"message"`
	Name      string          `json:"name"`    // session_info
	Summary   string          `json:"summary"` // compaction / branch_summary
	Content   string          `json:"content"` // custom_message
}

type agentMessage struct {
	Role     string          `json:"role"`
	Content  json.RawMessage `json:"content"`
	Model    string          `json:"model"`
	ToolName string          `json:"toolName"`
	IsError  bool            `json:"isError"`
}

type contentBlock struct {
	Type      string          `json:"type"`
	Text      string          `json:"text"`
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
}

func (h *Harness) Scan() ([]model.Session, error) {
	dirs, err := os.ReadDir(h.sessionsDir())
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("pi: reading %s: %w", h.sessionsDir(), err)
	}
	var out []model.Session
	for _, d := range dirs {
		if !d.IsDir() {
			continue
		}
		files, _ := filepath.Glob(filepath.Join(h.sessionsDir(), d.Name(), "*.jsonl"))
		for _, f := range files {
			s, err := h.parseFile(f, false)
			if err != nil || s == nil {
				continue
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
		return nil, fmt.Errorf("pi: %s has no valid session header", s.Path)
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
		return nil, fmt.Errorf("pi: opening %s: %w", path, err)
	}
	defer f.Close()

	p := parsed{Session: model.Session{Harness: Name, Path: path}}
	var sawHeader bool
	var name, firstUser string

	sc := scanutil.NewScanner(f)
	for sc.Scan() {
		if !sawHeader {
			// pi rejects the file unless the first parseable line is the header
			var hd header
			if err := json.Unmarshal(sc.Bytes(), &hd); err != nil {
				continue
			}
			if hd.Type != "session" || hd.ID == "" {
				return nil, nil
			}
			sawHeader = true
			p.Session.ID = hd.ID
			p.Session.Cwd = hd.Cwd
			if t, err := time.Parse(time.RFC3339, hd.Timestamp); err == nil {
				p.Session.CreatedAt = t
			}
			continue
		}
		var e entry
		if err := json.Unmarshal(sc.Bytes(), &e); err != nil {
			continue
		}
		t, _ := time.Parse(time.RFC3339, e.Timestamp)
		if !t.IsZero() && t.After(p.Session.UpdatedAt) {
			p.Session.UpdatedAt = t
		}
		switch e.Type {
		case "session_info":
			if e.Name != "" {
				name = e.Name
			}
		case "compaction":
			p.add(withMsgs, model.Message{Role: model.RoleSystem, Text: "conversation compacted", Time: t})
		case "custom_message":
			if e.Content != "" {
				p.add(withMsgs, model.Message{Role: model.RoleSystem, Text: e.Content, Time: t})
			}
		case "message":
			var m agentMessage
			if err := json.Unmarshal(e.Message, &m); err != nil {
				continue
			}
			h.extract(&p, withMsgs, &m, t, &firstUser)
		}
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("pi: reading %s (transcript would be truncated): %w", path, err)
	}
	if !sawHeader {
		return nil, nil
	}
	if name != "" {
		p.Session.Title = name
	} else {
		p.Session.Title = scanutil.Truncate(firstUser, 80)
	}
	if fi, err := os.Stat(path); err == nil {
		// pi -c picks by mtime; mirror that as "updated"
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

func (h *Harness) extract(p *parsed, withMsgs bool, m *agentMessage, t time.Time, firstUser *string) {
	switch m.Role {
	case "user":
		text := flattenContent(m.Content)
		if strings.TrimSpace(text) == "" {
			return
		}
		if *firstUser == "" {
			*firstUser = text
		}
		p.add(withMsgs, model.Message{Role: model.RoleUser, Text: text, Time: t})
	case "assistant":
		if m.Model != "" {
			p.Session.Model = m.Model
		}
		var blocks []contentBlock
		if err := json.Unmarshal(m.Content, &blocks); err != nil {
			return
		}
		for _, b := range blocks {
			switch b.Type {
			case "text":
				p.add(withMsgs, model.Message{Role: model.RoleAssistant, Text: b.Text, Time: t})
			case "toolCall":
				p.add(withMsgs, model.Message{Role: model.RoleTool, Tool: b.Name, Text: scanutil.CompactJSON(b.Arguments, 400), Time: t})
			}
		}
	case "toolResult":
		p.add(withMsgs, model.Message{Role: model.RoleTool, Tool: m.ToolName, Text: flattenContent(m.Content), Time: t})
	case "bashExecution":
		p.add(withMsgs, model.Message{Role: model.RoleTool, Tool: "bash", Text: "", Time: t})
	}
}

// flattenContent handles pi content that is either a string or a block array.
func flattenContent(raw json.RawMessage) string {
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return s
	}
	var blocks []contentBlock
	if err := json.Unmarshal(raw, &blocks); err == nil {
		var parts []string
		for _, b := range blocks {
			if b.Type == "text" && b.Text != "" {
				parts = append(parts, b.Text)
			}
		}
		return strings.Join(parts, "\n")
	}
	return ""
}

func (h *Harness) ResumeCmd(s *model.Session) (string, []string) {
	return s.Cwd, []string{"pi", "--session", s.ID}
}

// Write transplants a transcript into the store so pi lists it for the
// session's project and `pi --session <id>` (or `pi -c`) continues it.
func (h *Harness) Write(title, cwd, srcHarness string, msgs []model.Message) (model.WriteResult, error) {
	if cwd == "" {
		return model.WriteResult{}, fmt.Errorf("pi: session has no project directory; pi stores sessions per project cwd")
	}
	now := time.Now().UTC()
	id := uid.V7(now)
	dir := filepath.Join(h.sessionsDir(), EncodeCwd(cwd))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return model.WriteResult{}, fmt.Errorf("pi: creating %s: %w", dir, err)
	}
	fname := strings.NewReplacer(":", "-", ".", "-").Replace(now.Format("2006-01-02T15:04:05.000Z")) + "_" + id + ".jsonl"
	path := filepath.Join(dir, fname)
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return model.WriteResult{}, fmt.Errorf("pi: creating %s: %w", path, err)
	}
	defer f.Close()
	w := bufio.NewWriter(f)

	emit := func(v any) error {
		b, err := json.Marshal(v)
		if err != nil {
			return err
		}
		if _, err := w.Write(append(b, '\n')); err != nil {
			return fmt.Errorf("pi: writing %s: %w", path, err)
		}
		return nil
	}
	iso := func(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05.000Z") }

	if err := emit(map[string]any{"type": "session", "version": 3, "id": id, "timestamp": iso(now), "cwd": cwd}); err != nil {
		return model.WriteResult{}, err
	}

	seq := 0
	var parent any // nil for the first entry
	entryEnv := func(t time.Time, typ string, extra map[string]any) map[string]any {
		seq++
		eid := fmt.Sprintf("se%06x", seq)
		rec := map[string]any{"type": typ, "id": eid, "parentId": parent, "timestamp": iso(t)}
		for k, v := range extra {
			rec[k] = v
		}
		parent = eid
		return rec
	}
	zeroUsage := map[string]any{
		"input": 0, "output": 0, "cacheRead": 0, "cacheWrite": 0, "totalTokens": 0,
		"cost": map[string]any{"input": 0, "output": 0, "cacheRead": 0, "cacheWrite": 0, "total": 0},
	}
	userEntry := func(t time.Time, text string) map[string]any {
		return entryEnv(t, "message", map[string]any{
			"message": map[string]any{"role": "user", "content": text, "timestamp": t.UnixMilli()},
		})
	}
	srcModel := "imported"
	provider := srcHarness
	asstEntry := func(t time.Time, text string) map[string]any {
		return entryEnv(t, "message", map[string]any{
			"message": map[string]any{
				"role": "assistant", "content": []map[string]string{{"type": "text", "text": text}},
				"api": "seance-import", "provider": provider, "model": srcModel,
				"usage": zeroUsage, "stopReason": "stop", "timestamp": t.UnixMilli(),
			},
		})
	}

	preamble := fmt.Sprintf("[Imported from a %s session via seance on %s. The conversation below happened there; continue it here.]",
		srcHarness, now.Format("2006-01-02"))
	if err := emit(userEntry(now, preamble)); err != nil {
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
			rec = userEntry(t, m.Text)
		case model.RoleAssistant:
			rec = asstEntry(t, m.Text)
		case model.RoleTool:
			rec = asstEntry(t, scanutil.FoldTool(m))
		case model.RoleSystem:
			rec = userEntry(t, "[context] "+m.Text)
		default:
			continue
		}
		if err := emit(rec); err != nil {
			return model.WriteResult{}, err
		}
	}
	if err := emit(entryEnv(now, "session_info", map[string]any{"name": scanutil.Truncate("[seance] "+title, 100)})); err != nil {
		return model.WriteResult{}, err
	}
	if err := w.Flush(); err != nil {
		return model.WriteResult{}, fmt.Errorf("pi: writing %s: %w", path, err)
	}
	return model.WriteResult{Path: path, SessionID: id, Cwd: cwd, ResumeCmd: []string{"pi", "--session", id}}, nil
}
