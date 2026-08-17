// Package vscode reads VS Code Copilot Chat session stores
// (<config>/Code/User/workspaceStorage/<hash>/chatSessions/<uuid>.json,
// one self-contained JSON document per session; the sibling workspace.json
// maps the storage hash back to the workspace folder). Read-only: VS Code has
// no CLI resume for chat sessions, so ResumeCmd opens the workspace and the
// session appears in the chat history panel.
package vscode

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

const Name = "vscode"

// Harness scans a VS Code user dir rooted at Root (e.g. %APPDATA%\Code\User).
type Harness struct {
	Root string
}

func New(root string) *Harness { return &Harness{Root: root} }

func (h *Harness) Name() string { return Name }

func (h *Harness) storageDir() string { return filepath.Join(h.Root, "workspaceStorage") }

func (h *Harness) StorePresent() bool {
	fi, err := os.Stat(h.storageDir())
	return err == nil && fi.IsDir()
}

// sessionFile is the subset of a chatSessions/<uuid>.json document seance
// needs (observed format version 3).
type sessionFile struct {
	SessionID       string    `json:"sessionId"`
	CustomTitle     string    `json:"customTitle"`
	CreationDate    int64     `json:"creationDate"`
	LastMessageDate int64     `json:"lastMessageDate"`
	Requests        []request `json:"requests"`
}

type request struct {
	Message struct {
		Text string `json:"text"`
	} `json:"message"`
	Response  []responsePart `json:"response"`
	Timestamp int64          `json:"timestamp"`
	ModelID   string         `json:"modelId"`
}

// responsePart is one streamed part of an assistant response. Text chunks
// have no "kind" and a string value; other kinds carry structured payloads.
type responsePart struct {
	Kind              string          `json:"kind"`
	Value             json.RawMessage `json:"value"`
	ToolID            string          `json:"toolId"`
	InvocationMessage json.RawMessage `json:"invocationMessage"`
	InlineReference   json.RawMessage `json:"inlineReference"`
}

func (h *Harness) Scan() ([]model.Session, error) {
	wsDirs, err := os.ReadDir(h.storageDir())
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("vscode: reading %s: %w", h.storageDir(), err)
	}
	var out []model.Session
	for _, ws := range wsDirs {
		if !ws.IsDir() {
			continue
		}
		wsPath := filepath.Join(h.storageDir(), ws.Name())
		chatDir := filepath.Join(wsPath, "chatSessions")
		files, err := os.ReadDir(chatDir)
		if err != nil {
			continue // most workspaces have no chat sessions
		}
		cwd := workspaceCwd(wsPath)
		for _, f := range files {
			if f.IsDir() || !strings.HasSuffix(f.Name(), ".json") {
				continue
			}
			p, err := h.parseFile(filepath.Join(chatDir, f.Name()), cwd, false)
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
	p, err := h.parseFile(s.Path, s.Cwd, true)
	if err != nil {
		return nil, err
	}
	if p == nil {
		return nil, fmt.Errorf("vscode: %s is not a chat session file", s.Path)
	}
	return p.Msgs, nil
}

type parsed struct {
	Session model.Session
	Msgs    []model.Message
}

func (h *Harness) parseFile(path, cwd string, withMsgs bool) (*parsed, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("vscode: reading %s: %w", path, err)
	}
	b = bytes.TrimPrefix(b, []byte{0xEF, 0xBB, 0xBF})
	var sf sessionFile
	if err := json.Unmarshal(b, &sf); err != nil {
		return nil, fmt.Errorf("vscode: parsing %s: %w", path, err)
	}
	id := sf.SessionID
	if id == "" {
		id = strings.TrimSuffix(filepath.Base(path), ".json")
	}
	if len(sf.Requests) == 0 {
		return nil, nil // empty shell, not a listable session
	}
	p := &parsed{Session: model.Session{
		Harness: Name, ID: id, Path: path, Cwd: cwd, Title: sf.CustomTitle,
	}}
	if sf.CreationDate > 0 {
		p.Session.CreatedAt = time.UnixMilli(sf.CreationDate)
	}
	if sf.LastMessageDate > 0 {
		p.Session.UpdatedAt = time.UnixMilli(sf.LastMessageDate)
	} else if fi, err := os.Stat(path); err == nil {
		p.Session.UpdatedAt = fi.ModTime()
	}

	var firstUser string
	for _, r := range sf.Requests {
		t := time.UnixMilli(r.Timestamp)
		if r.ModelID != "" {
			p.Session.Model = r.ModelID
		}
		if txt := strings.TrimSpace(r.Message.Text); txt != "" {
			if firstUser == "" {
				firstUser = txt
			}
			p.Session.NumMsgs++
			if withMsgs {
				p.Msgs = append(p.Msgs, model.Message{Role: model.RoleUser, Text: txt, Time: t})
			}
		}
		// Walk response parts in stream order: text chunks accumulate (with
		// inline file references rendered as `basename`), tool invocations
		// flush the accumulated text so message order matches the stream.
		var text strings.Builder
		flush := func() {
			s := strings.TrimSpace(text.String())
			text.Reset()
			if s == "" {
				return
			}
			p.Session.NumMsgs++
			if withMsgs {
				p.Msgs = append(p.Msgs, model.Message{Role: model.RoleAssistant, Text: s, Time: t})
			}
		}
		for _, part := range r.Response {
			switch part.Kind {
			case "":
				var s string
				if json.Unmarshal(part.Value, &s) == nil {
					text.WriteString(s)
				}
			case "inlineReference":
				if name := referenceName(part.InlineReference); name != "" {
					text.WriteString("`" + name + "`")
				}
			case "toolInvocationSerialized":
				flush()
				if withMsgs {
					p.Msgs = append(p.Msgs, model.Message{
						Role: model.RoleTool, Tool: part.ToolID,
						Text: messageString(part.InvocationMessage), Time: t,
					})
				}
			}
			// thinking, textEditGroup, codeblockUri, undoStop, ... are
			// rendering details with no transcript text of their own.
		}
		flush()
	}
	if p.Session.Title == "" {
		p.Session.Title = scanutil.Truncate(firstUser, 80)
	}
	return p, nil
}

// workspaceCwd resolves the workspace folder for a workspaceStorage dir from
// its workspace.json ("folder" is a file:// URI). Multi-root workspaces and
// empty windows have no single folder; those return "".
func workspaceCwd(wsPath string) string {
	b, err := os.ReadFile(filepath.Join(wsPath, "workspace.json"))
	if err != nil {
		return ""
	}
	var meta struct {
		Folder string `json:"folder"`
	}
	if json.Unmarshal(b, &meta) != nil || meta.Folder == "" {
		return ""
	}
	return scanutil.PathFromFileURI(meta.Folder)
}

// referenceName extracts a display name for an inline file reference
// (a serialized VS Code URI object).
func referenceName(raw json.RawMessage) string {
	var ref struct {
		FsPath string `json:"fsPath"`
		Path   string `json:"path"`
	}
	if json.Unmarshal(raw, &ref) != nil {
		return ""
	}
	p := ref.FsPath
	if p == "" {
		p = ref.Path
	}
	if p == "" {
		return ""
	}
	return filepath.Base(filepath.FromSlash(p))
}

// messageString renders an invocationMessage, which is either a plain string
// or a markdown object with a "value" field.
func messageString(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var md struct {
		Value string `json:"value"`
	}
	if json.Unmarshal(raw, &md) == nil {
		return md.Value
	}
	return ""
}

func (h *Harness) ResumeCmd(s *model.Session) (string, []string) {
	if s.Cwd == "" {
		return "", []string{"code"}
	}
	return s.Cwd, []string{"code", "."}
}
