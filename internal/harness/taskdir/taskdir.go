// Package taskdir parses Anthropic-style message content shared by several
// harnesses (Cline, Roo Code, Kilo Code, Factory): content is either a plain
// string or an array of text / tool_use / tool_result / thinking blocks.
package taskdir

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/DevMello/seance-tui/internal/model"
	"github.com/DevMello/seance-tui/internal/scanutil"
)

type apiMessage struct {
	Role    string          `json:"role"`
	Content json.RawMessage `json:"content"`
	Ts      int64           `json:"ts"`
}

type block struct {
	Type    string          `json:"type"`
	Text    string          `json:"text"`
	Name    string          `json:"name"`
	Input   json.RawMessage `json:"input"`
	Content json.RawMessage `json:"content"` // tool_result payload
}

// ContentMessages parses one message's content field into model messages.
// Thinking and image blocks are omitted: reasoning is not conversation
// content, and images have no text form.
func ContentMessages(role model.Role, raw json.RawMessage) []model.Message {
	var out []model.Message
	var s string
	if json.Unmarshal(raw, &s) == nil {
		if txt := strings.TrimSpace(s); txt != "" {
			out = append(out, model.Message{Role: role, Text: txt})
		}
		return out
	}
	var blocks []block
	if json.Unmarshal(raw, &blocks) != nil {
		return nil
	}
	for _, b := range blocks {
		switch b.Type {
		case "text":
			if txt := strings.TrimSpace(b.Text); txt != "" {
				out = append(out, model.Message{Role: role, Text: txt})
			}
		case "tool_use":
			out = append(out, model.Message{Role: model.RoleTool, Tool: b.Name, Text: scanutil.CompactJSON(b.Input, 400)})
		case "tool_result":
			if txt := toolResultText(b.Content); txt != "" {
				out = append(out, model.Message{Role: model.RoleTool, Text: txt})
			}
		}
	}
	return out
}

// Result of parsing one conversation array.
type Result struct {
	Msgs      []model.Message
	NumMsgs   int // user + assistant messages
	FirstUser string
	FirstTs   time.Time
	LastTs    time.Time
}

// ParseMessages parses an Anthropic-style message array
// (api_conversation_history.json and equivalents). withMsgs=false fills only
// the counters and title/time fields.
func ParseMessages(raw []byte, withMsgs bool) (*Result, error) {
	var api []apiMessage
	if err := json.Unmarshal(raw, &api); err != nil {
		return nil, err
	}
	r := &Result{}
	for _, m := range api {
		var t time.Time
		if m.Ts > 0 {
			t = time.UnixMilli(m.Ts)
			if r.FirstTs.IsZero() {
				r.FirstTs = t
			}
			r.LastTs = t
		}
		role := model.RoleUser
		if m.Role == "assistant" {
			role = model.RoleAssistant
		}
		for _, msg := range ContentMessages(role, m.Content) {
			msg.Time = t
			if msg.Role == model.RoleUser && r.FirstUser == "" {
				r.FirstUser = CleanTaskText(msg.Text)
			}
			if msg.Role == model.RoleUser || msg.Role == model.RoleAssistant {
				r.NumMsgs++
			}
			if withMsgs {
				r.Msgs = append(r.Msgs, msg)
			}
		}
	}
	return r, nil
}

// CleanTaskText strips the <task> wrapper Cline-family harnesses put around
// the first user prompt so titles read naturally.
func CleanTaskText(s string) string {
	if i := strings.Index(s, "<task>"); i >= 0 {
		s = s[i+len("<task>"):]
		if j := strings.Index(s, "</task>"); j >= 0 {
			s = s[:j]
		}
	}
	return strings.TrimSpace(s)
}

func toolResultText(raw json.RawMessage) string {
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
