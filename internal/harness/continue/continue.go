// Package continuedev reads Continue (continue.dev) session stores
// (~/.continue/sessions/<uuid>.json plus the sessions.json index). The IDE
// extension and the cn CLI share this store. Read-only: session files are the
// source of truth for the CLI, but the IDE picker additionally requires an
// index entry, so a foreign write would appear inconsistently. cn --resume
// only reopens the newest session by mtime, so ResumeCmd is best-effort.
package continuedev

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/DevMello/seance-tui/internal/model"
	"github.com/DevMello/seance-tui/internal/scanutil"
)

const Name = "continue"

// Harness scans a Continue store rooted at Root (~/.continue).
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

// indexEntry is one sessions.json record.
type indexEntry struct {
	SessionID   string `json:"sessionId"`
	Title       string `json:"title"`
	DateCreated string `json:"dateCreated"` // stringified epoch ms
}

type sessionFile struct {
	SessionID          string        `json:"sessionId"`
	Title              string        `json:"title"`
	WorkspaceDirectory string        `json:"workspaceDirectory"`
	ChatModelTitle     string        `json:"chatModelTitle"`
	History            []historyItem `json:"history"`
}

type historyItem struct {
	Message chatMessage `json:"message"`
}

type chatMessage struct {
	Role      string          `json:"role"`
	Content   json.RawMessage `json:"content"` // string or part array
	ToolCalls []struct {
		Function struct {
			Name      string `json:"name"`
			Arguments string `json:"arguments"`
		} `json:"function"`
	} `json:"toolCalls"`
}

func (h *Harness) Scan() ([]model.Session, error) {
	files, err := os.ReadDir(h.sessionsDir())
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("continue: reading %s: %w", h.sessionsDir(), err)
	}
	created := h.readIndex()
	var out []model.Session
	for _, f := range files {
		if f.IsDir() || f.Name() == "sessions.json" || !strings.HasSuffix(f.Name(), ".json") {
			continue
		}
		p, err := h.parseFile(filepath.Join(h.sessionsDir(), f.Name()), false)
		if err != nil || p == nil {
			continue
		}
		if t, ok := created[p.Session.ID]; ok {
			p.Session.CreatedAt = t
		}
		out = append(out, p.Session)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].UpdatedAt.After(out[j].UpdatedAt) })
	return out, nil
}

// readIndex maps sessionId to creation time. The index is advisory: session
// files carry no timestamps of their own, so this is the only created-at
// source, but a missing or corrupt index must not hide sessions.
func (h *Harness) readIndex() map[string]time.Time {
	out := map[string]time.Time{}
	b, err := os.ReadFile(filepath.Join(h.sessionsDir(), "sessions.json"))
	if err != nil {
		return out
	}
	var entries []indexEntry
	if json.Unmarshal(bytes.TrimPrefix(b, []byte{0xEF, 0xBB, 0xBF}), &entries) != nil {
		return out
	}
	for _, e := range entries {
		if ms, err := strconv.ParseInt(e.DateCreated, 10, 64); err == nil {
			out[e.SessionID] = time.UnixMilli(ms)
		}
	}
	return out
}

func (h *Harness) Load(s *model.Session) ([]model.Message, error) {
	p, err := h.parseFile(s.Path, true)
	if err != nil {
		return nil, err
	}
	if p == nil {
		return nil, fmt.Errorf("continue: %s is not a session file", s.Path)
	}
	return p.Msgs, nil
}

type parsed struct {
	Session model.Session
	Msgs    []model.Message
}

func (h *Harness) parseFile(path string, withMsgs bool) (*parsed, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("continue: reading %s: %w", path, err)
	}
	var sf sessionFile
	if err := json.Unmarshal(bytes.TrimPrefix(b, []byte{0xEF, 0xBB, 0xBF}), &sf); err != nil {
		return nil, fmt.Errorf("continue: parsing %s: %w", path, err)
	}
	if sf.SessionID == "" {
		return nil, nil // not a session document
	}
	p := &parsed{Session: model.Session{
		Harness: Name, ID: sf.SessionID, Path: path,
		Cwd:   workspacePath(sf.WorkspaceDirectory),
		Title: sf.Title, Model: sf.ChatModelTitle,
	}}
	if fi, err := os.Stat(path); err == nil {
		p.Session.UpdatedAt = fi.ModTime() // session files carry no timestamps
	}
	var firstUser string
	for _, item := range sf.History {
		m := item.Message
		text := contentText(m.Content)
		switch m.Role {
		case "user", "assistant", "system":
			if text != "" {
				if m.Role == "user" && firstUser == "" {
					firstUser = text
				}
				p.Session.NumMsgs++
				if withMsgs {
					role := model.Role(m.Role)
					p.Msgs = append(p.Msgs, model.Message{Role: role, Text: text})
				}
			}
			if m.Role == "assistant" && withMsgs {
				for _, tc := range m.ToolCalls {
					p.Msgs = append(p.Msgs, model.Message{
						Role: model.RoleTool, Tool: tc.Function.Name,
						Text: scanutil.Truncate(tc.Function.Arguments, 400),
					})
				}
			}
		case "tool":
			if withMsgs && text != "" {
				p.Msgs = append(p.Msgs, model.Message{Role: model.RoleTool, Text: text})
			}
		}
		// "thinking" is omitted: reasoning is not conversation content.
	}
	if p.Session.Title == "" {
		p.Session.Title = scanutil.Truncate(firstUser, 80)
	}
	return p, nil
}

// contentText renders a ChatMessage content field, which is either a plain
// string or an array of {type:"text",text}|{type:"imageUrl",...} parts.
func contentText(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return strings.TrimSpace(s)
	}
	var parts []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if json.Unmarshal(raw, &parts) != nil {
		return ""
	}
	var texts []string
	for _, p := range parts {
		if p.Type == "text" && strings.TrimSpace(p.Text) != "" {
			texts = append(texts, p.Text)
		}
	}
	return strings.TrimSpace(strings.Join(texts, "\n"))
}

// workspacePath accepts both forms Continue writes: a file:// URI (from the
// IDE) or a plain path (from the CLI).
func workspacePath(dir string) string {
	if strings.HasPrefix(dir, "file://") {
		return scanutil.PathFromFileURI(dir)
	}
	return dir
}

// ResumeCmd is best-effort: cn --resume reopens the NEWEST session in the
// store, not this specific one. There is no resume-by-id.
func (h *Harness) ResumeCmd(s *model.Session) (string, []string) {
	return s.Cwd, []string{"cn", "--resume"}
}
