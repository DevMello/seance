// Package gptme reads gptme conversation logs
// (<logs-dir>/<name>/conversation.jsonl, one flat {role, content, timestamp}
// record per line). The conversation directory name is the id gptme resumes
// by; the workspace comes from the sibling config.toml. Read-only.
package gptme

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

const Name = "gptme"

// Harness scans a gptme logs dir rooted at Root
// (e.g. ~/.local/share/gptme/logs).
type Harness struct {
	Root string
}

func New(root string) *Harness { return &Harness{Root: root} }

func (h *Harness) Name() string { return Name }

func (h *Harness) StorePresent() bool {
	fi, err := os.Stat(h.Root)
	return err == nil && fi.IsDir()
}

type record struct {
	Role      string `json:"role"`
	Content   string `json:"content"`
	Timestamp string `json:"timestamp"`
}

func (h *Harness) Scan() ([]model.Session, error) {
	dirs, err := os.ReadDir(h.Root)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("gptme: reading %s: %w", h.Root, err)
	}
	var out []model.Session
	for _, d := range dirs {
		if !d.IsDir() {
			continue
		}
		name := d.Name()
		// gptme's own listing hides test conversations; mirror that.
		if strings.HasPrefix(name, "tmp") || strings.HasPrefix(name, "test-") || strings.HasPrefix(name, "gptme-evals-") {
			continue
		}
		p, err := h.parseDir(filepath.Join(h.Root, name), false)
		if err != nil || p == nil {
			continue
		}
		out = append(out, p.Session)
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
		return nil, fmt.Errorf("gptme: %s has no conversation.jsonl", s.Path)
	}
	return p.Msgs, nil
}

type parsed struct {
	Session model.Session
	Msgs    []model.Message
}

func (h *Harness) parseDir(dir string, withMsgs bool) (*parsed, error) {
	f, err := os.Open(filepath.Join(dir, "conversation.jsonl"))
	if err != nil {
		return nil, nil // not a conversation dir
	}
	defer f.Close()

	name := filepath.Base(dir)
	p := &parsed{Session: model.Session{
		Harness: Name, ID: name, Path: dir, Title: name,
		Cwd: workspaceFromConfig(filepath.Join(dir, "config.toml")),
	}}
	sc := scanutil.NewScanner(f)
	for sc.Scan() {
		var rec record
		if json.Unmarshal(sc.Bytes(), &rec) != nil {
			continue
		}
		text := strings.TrimSpace(rec.Content)
		if text == "" {
			continue
		}
		t := parseTimestamp(rec.Timestamp)
		if !t.IsZero() {
			if p.Session.CreatedAt.IsZero() {
				p.Session.CreatedAt = t
			}
			p.Session.UpdatedAt = t
		}
		var role model.Role
		switch rec.Role {
		case "user":
			role = model.RoleUser
		case "assistant":
			role = model.RoleAssistant
		case "system":
			role = model.RoleSystem
		default:
			continue
		}
		if role != model.RoleSystem {
			p.Session.NumMsgs++
		}
		if withMsgs {
			p.Msgs = append(p.Msgs, model.Message{Role: role, Text: text, Time: t})
		}
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("gptme: reading %s (transcript would be truncated): %w", dir, err)
	}
	if p.Session.UpdatedAt.IsZero() {
		if fi, err := os.Stat(dir); err == nil {
			p.Session.UpdatedAt = fi.ModTime()
		}
	}
	return p, nil
}

// parseTimestamp handles gptme's ISO timestamps, which usually carry no zone.
func parseTimestamp(s string) time.Time {
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04:05.999999", "2006-01-02T15:04:05"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t
		}
	}
	return time.Time{}
}

// workspaceFromConfig pulls `workspace = "..."` out of the chat config.toml.
// The file is tiny and flat; a TOML parser is not worth the dependency.
func workspaceFromConfig(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	for _, ln := range strings.Split(string(b), "\n") {
		key, val, ok := strings.Cut(ln, "=")
		if !ok || strings.TrimSpace(key) != "workspace" {
			continue
		}
		return strings.Trim(strings.TrimSpace(val), `"'`)
	}
	return ""
}

func (h *Harness) ResumeCmd(s *model.Session) (string, []string) {
	return s.Cwd, []string{"gptme", "--name", s.ID}
}
