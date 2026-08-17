// Package codex reads and writes OpenAI Codex CLI session stores
// ($CODEX_HOME/sessions/YYYY/MM/DD/rollout-<ts>-<uuid>.jsonl).
//
// Format notes (verified against openai/codex source, rust-v0.147.0):
//   - every line is {"timestamp","type","payload"}; line 1 is session_meta
//   - the picker lists a file only if it finds a parseable session_meta AND a
//     preview-bearing user_message event; resume-by-id requires payload id to
//     equal the filename UUID
//   - source:"cli" keeps the session visible without --include-non-interactive
//   - unknown history_mode values make a file unreadable, so none is written
//
// Legacy pre-rust-v0.33 files (bare SessionMeta first line) and .jsonl.zst
// compressed rollouts are out of scope and skipped.
package codex

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/DevMello/seance-tui/internal/model"
	"github.com/DevMello/seance-tui/internal/scanutil"
	"github.com/DevMello/seance-tui/internal/uid"
)

const Name = "codex"

const tsFormat = "2006-01-02T15:04:05.000Z"

// Harness scans and writes a Codex store rooted at Root (the directory that
// contains sessions/, i.e. $CODEX_HOME or ~/.codex).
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

type rolloutLine struct {
	Timestamp string          `json:"timestamp"`
	Type      string          `json:"type"`
	Payload   json.RawMessage `json:"payload"`
}

type sessionMeta struct {
	ID        string `json:"id"`
	SessionID string `json:"session_id"`
	Timestamp string `json:"timestamp"`
	Cwd       string `json:"cwd"`
}

type responseItem struct {
	Type      string          `json:"type"`
	Role      string          `json:"role"`
	Content   []contentPart   `json:"content"`
	Name      string          `json:"name"`
	Arguments string          `json:"arguments"`
	Output    json.RawMessage `json:"output"`
}

type contentPart struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type eventMsg struct {
	Type    string `json:"type"`
	Message string `json:"message"`
}

type turnContext struct {
	Model string `json:"model"`
}

func (h *Harness) Scan() ([]model.Session, error) {
	var out []model.Session
	err := filepath.WalkDir(h.sessionsDir(), func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil // unreadable subtree: skip
		}
		if d.IsDir() || !strings.HasPrefix(d.Name(), "rollout-") || !strings.HasSuffix(d.Name(), ".jsonl") {
			return nil
		}
		s, perr := h.parseFile(path, false)
		if perr == nil && s != nil {
			out = append(out, s.Session)
		}
		return nil
	})
	if err != nil && !os.IsNotExist(err) {
		return nil, fmt.Errorf("codex: scanning %s: %w", h.sessionsDir(), err)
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
		return nil, fmt.Errorf("codex: %s has no session_meta line", s.Path)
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
		return nil, fmt.Errorf("codex: opening %s: %w", path, err)
	}
	defer f.Close()

	p := parsed{Session: model.Session{Harness: Name, Path: path}}
	var sawMeta bool
	var eventTitle string
	var firstUserItem string

	sc := scanutil.NewScanner(f)
	for sc.Scan() {
		var l rolloutLine
		if err := json.Unmarshal(sc.Bytes(), &l); err != nil {
			continue
		}
		t, _ := time.Parse(time.RFC3339, l.Timestamp)
		switch l.Type {
		case "session_meta":
			var m sessionMeta
			if err := json.Unmarshal(l.Payload, &m); err != nil {
				continue
			}
			id := m.ID
			if id == "" {
				id = m.SessionID
			}
			if id == "" {
				continue
			}
			sawMeta = true
			p.Session.ID = id
			p.Session.Cwd = m.Cwd
			if ct, err := time.Parse(time.RFC3339, m.Timestamp); err == nil {
				p.Session.CreatedAt = ct
			}
		case "response_item":
			var ri responseItem
			if err := json.Unmarshal(l.Payload, &ri); err != nil {
				continue
			}
			h.extractItem(&p, withMsgs, &ri, t, &firstUserItem)
		case "event_msg":
			var e eventMsg
			if err := json.Unmarshal(l.Payload, &e); err != nil {
				continue
			}
			if e.Type == "user_message" && eventTitle == "" && strings.TrimSpace(e.Message) != "" {
				eventTitle = e.Message
			}
		case "turn_context":
			var tc turnContext
			if err := json.Unmarshal(l.Payload, &tc); err == nil && tc.Model != "" {
				p.Session.Model = tc.Model
			}
		}
		if !t.IsZero() && t.After(p.Session.UpdatedAt) {
			p.Session.UpdatedAt = t
		}
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("codex: reading %s (transcript would be truncated): %w", path, err)
	}
	if !sawMeta {
		return nil, nil // legacy or foreign file: skip
	}
	title := eventTitle
	if title == "" {
		title = firstUserItem
	}
	p.Session.Title = scanutil.Truncate(title, 80)
	if fi, err := os.Stat(path); err == nil {
		// codex sorts by mtime as "updated"; mirror that
		p.Session.UpdatedAt = fi.ModTime()
	}
	return &p, nil
}

func (h *Harness) extractItem(p *parsed, withMsgs bool, ri *responseItem, t time.Time, firstUser *string) {
	add := func(m model.Message) {
		if m.Role == model.RoleUser || m.Role == model.RoleAssistant {
			p.Session.NumMsgs++
		}
		if withMsgs {
			p.Msgs = append(p.Msgs, m)
		}
	}
	switch ri.Type {
	case "message", "agent_message":
		var texts []string
		for _, c := range ri.Content {
			if c.Type == "input_text" || c.Type == "output_text" || c.Type == "text" {
				if strings.TrimSpace(c.Text) != "" {
					texts = append(texts, c.Text)
				}
			}
		}
		if len(texts) == 0 {
			return
		}
		text := strings.Join(texts, "\n")
		role := model.RoleAssistant
		if ri.Role == "user" {
			role = model.RoleUser
			if *firstUser == "" && !strings.HasPrefix(strings.TrimSpace(text), "<") {
				*firstUser = text
			}
		}
		add(model.Message{Role: role, Text: text, Time: t})
	case "function_call", "custom_tool_call", "local_shell_call":
		add(model.Message{Role: model.RoleTool, Tool: ri.Name, Text: scanutil.Truncate(ri.Arguments, 400), Time: t})
	case "function_call_output", "custom_tool_call_output":
		var s string
		if err := json.Unmarshal(ri.Output, &s); err != nil {
			s = scanutil.CompactJSON(ri.Output, 400)
		}
		add(model.Message{Role: model.RoleTool, Text: s, Time: t})
	}
}

func (h *Harness) ResumeCmd(s *model.Session) (string, []string) {
	return s.Cwd, []string{"codex", "resume", s.ID}
}

// Write transplants a transcript into the store so `codex resume <id>` finds
// it and the picker lists it from cwd.
func (h *Harness) Write(title, cwd, srcHarness string, msgs []model.Message) (model.WriteResult, error) {
	if cwd == "" {
		return model.WriteResult{}, fmt.Errorf("codex: session has no project directory; codex requires an absolute cwd in session_meta")
	}
	now := time.Now().UTC()
	id := uid.V7(now)
	dir := filepath.Join(h.sessionsDir(), now.Format("2006"), now.Format("01"), now.Format("02"))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return model.WriteResult{}, fmt.Errorf("codex: creating %s: %w", dir, err)
	}
	path := filepath.Join(dir, fmt.Sprintf("rollout-%s-%s.jsonl", now.Format("2006-01-02T15-04-05"), id))
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return model.WriteResult{}, fmt.Errorf("codex: creating %s: %w", path, err)
	}
	defer f.Close()
	w := bufio.NewWriter(f)

	emit := func(t time.Time, typ string, payload any) error {
		b, err := json.Marshal(map[string]any{"timestamp": t.UTC().Format(tsFormat), "type": typ, "payload": payload})
		if err != nil {
			return err
		}
		if _, err := w.Write(append(b, '\n')); err != nil {
			return fmt.Errorf("codex: writing %s: %w", path, err)
		}
		return nil
	}

	meta := map[string]any{
		"id": id, "timestamp": now.Format(tsFormat), "cwd": cwd,
		"originator": "seance", "cli_version": "seance 0.1.0", "source": "cli",
	}
	if err := emit(now, "session_meta", meta); err != nil {
		return model.WriteResult{}, err
	}

	// The picker requires a preview-bearing user_message event to list a file.
	preview := title
	for _, m := range msgs {
		if m.Role == model.RoleUser && strings.TrimSpace(m.Text) != "" {
			preview = m.Text
			break
		}
	}
	if strings.TrimSpace(preview) == "" {
		preview = "imported session"
	}
	if err := emit(now, "event_msg", map[string]any{"type": "user_message", "message": scanutil.Truncate(preview, 500)}); err != nil {
		return model.WriteResult{}, err
	}

	item := func(t time.Time, role, ctype, text string) error {
		return emit(t, "response_item", map[string]any{
			"type": "message", "role": role,
			"content": []map[string]string{{"type": ctype, "text": text}},
		})
	}
	preamble := fmt.Sprintf("[Imported from a %s session via seance on %s. The conversation below happened there; continue it here.]",
		srcHarness, now.Format("2006-01-02"))
	if err := item(now, "user", "input_text", preamble); err != nil {
		return model.WriteResult{}, err
	}
	for _, m := range msgs {
		t := m.Time
		if t.IsZero() {
			t = now
		}
		var err error
		switch m.Role {
		case model.RoleUser:
			err = item(t, "user", "input_text", m.Text)
		case model.RoleAssistant:
			err = item(t, "assistant", "output_text", m.Text)
		case model.RoleTool:
			err = item(t, "assistant", "output_text", scanutil.FoldTool(m))
		case model.RoleSystem:
			err = item(t, "user", "input_text", "[context] "+m.Text)
		}
		if err != nil {
			return model.WriteResult{}, err
		}
	}
	if err := w.Flush(); err != nil {
		return model.WriteResult{}, fmt.Errorf("codex: writing %s: %w", path, err)
	}
	return model.WriteResult{Path: path, SessionID: id, Cwd: cwd, ResumeCmd: []string{"codex", "resume", id}}, nil
}
