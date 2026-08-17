// Package aider reads aider's per-repo chat log (.aider.chat.history.md in
// the repo root — there is no central store, so the default root is the
// current directory; point --store aider=<repo> at other repos). The rolling
// markdown file is split into sessions at "# aider chat started at" headers;
// "#### " lines are user input, "> " lines are tool output, everything else
// is assistant text. Read-only: aider --restore-chat-history reloads the
// whole file, not one session, so ResumeCmd is repo-level.
package aider

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/DevMello/seance-tui/internal/model"
	"github.com/DevMello/seance-tui/internal/scanutil"
)

const Name = "aider"

// HistoryFile is aider's default chat history file name.
const HistoryFile = ".aider.chat.history.md"

// Harness reads the aider history of one repo rooted at Root.
type Harness struct {
	Root string
}

func New(root string) *Harness { return &Harness{Root: root} }

func (h *Harness) Name() string { return Name }

func (h *Harness) historyPath() string { return filepath.Join(h.Root, HistoryFile) }

func (h *Harness) StorePresent() bool {
	fi, err := os.Stat(h.historyPath())
	return err == nil && !fi.IsDir()
}

const headerPrefix = "# aider chat started at "

func (h *Harness) Scan() ([]model.Session, error) {
	sessions, err := h.parse(false)
	if err != nil {
		return nil, err
	}
	var out []model.Session
	for _, p := range sessions {
		out = append(out, p.Session)
	}
	// Newest last in file order; present newest first.
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out, nil
}

func (h *Harness) Load(s *model.Session) ([]model.Message, error) {
	sessions, err := h.parse(true)
	if err != nil {
		return nil, err
	}
	for _, p := range sessions {
		if p.Session.ID == s.ID {
			return p.Msgs, nil
		}
	}
	return nil, fmt.Errorf("aider: session %s not found in %s", s.ID, h.historyPath())
}

type parsed struct {
	Session model.Session
	Msgs    []model.Message
}

func (h *Harness) parse(withMsgs bool) ([]*parsed, error) {
	path := h.historyPath()
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("aider: opening %s: %w", path, err)
	}
	defer f.Close()

	abs, err := filepath.Abs(h.Root)
	if err != nil {
		abs = h.Root
	}
	var mtime time.Time
	if fi, err := os.Stat(path); err == nil {
		mtime = fi.ModTime()
	}

	var sessions []*parsed
	var cur *parsed
	var role model.Role
	var buf []string
	flush := func() {
		if cur == nil || len(buf) == 0 {
			buf = nil
			return
		}
		text := strings.TrimSpace(strings.Join(buf, "\n"))
		buf = nil
		if text == "" {
			return
		}
		m := model.Message{Role: role, Text: text, Time: cur.Session.CreatedAt}
		if role == model.RoleUser || role == model.RoleAssistant {
			cur.Session.NumMsgs++
			if role == model.RoleUser && cur.Session.Title == "" {
				cur.Session.Title = scanutil.Truncate(text, 80)
			}
		}
		if withMsgs {
			cur.Msgs = append(cur.Msgs, m)
		}
	}

	sc := scanutil.NewScanner(f)
	idx := 0
	for sc.Scan() {
		line := strings.TrimRight(sc.Text(), "\r")
		switch {
		case strings.HasPrefix(line, headerPrefix):
			flush()
			if cur != nil {
				sessions = append(sessions, cur)
			}
			idx++
			ts, _ := time.ParseInLocation("2006-01-02 15:04:05", strings.TrimSpace(line[len(headerPrefix):]), time.Local)
			id := fmt.Sprintf("s%03d", idx)
			if !ts.IsZero() {
				id = ts.Format("20060102-150405")
			}
			cur = &parsed{Session: model.Session{
				Harness: Name, ID: id, Path: path, Cwd: abs,
				CreatedAt: ts, UpdatedAt: ts,
			}}
			role = ""
		case cur == nil:
			continue // preamble before any header is not part of a session
		case strings.HasPrefix(line, "#### "):
			if role != model.RoleUser {
				flush()
				role = model.RoleUser
			}
			buf = append(buf, strings.TrimSuffix(line[5:], "  "))
		case strings.HasPrefix(line, "> "):
			if role != model.RoleTool {
				flush()
				role = model.RoleTool
			}
			buf = append(buf, line[2:])
		case strings.HasPrefix(line, "#"):
			continue // other markdown headers are ignored, matching aider's parser
		default:
			if role != model.RoleAssistant {
				flush()
				role = model.RoleAssistant
			}
			buf = append(buf, line)
		}
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("aider: reading %s (transcript would be truncated): %w", path, err)
	}
	flush()
	if cur != nil {
		sessions = append(sessions, cur)
	}
	// The rolling file's mtime is the only update signal; give it to the
	// last session and let earlier ones end where the next begins.
	for i, p := range sessions {
		if i+1 < len(sessions) {
			p.Session.UpdatedAt = sessions[i+1].Session.CreatedAt
		} else {
			p.Session.UpdatedAt = mtime
		}
		if p.Session.UpdatedAt.IsZero() {
			p.Session.UpdatedAt = p.Session.CreatedAt
		}
	}
	return sessions, nil
}

// ResumeCmd restores the whole rolling history file, not one session: aider
// has no per-session resume.
func (h *Harness) ResumeCmd(s *model.Session) (string, []string) {
	return s.Cwd, []string{"aider", "--restore-chat-history"}
}
