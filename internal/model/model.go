// Package model defines the harness-neutral session representation that every
// scanner produces and every transplant writer consumes.
package model

import "time"

// Role classifies a transcript message.
type Role string

const (
	RoleUser      Role = "user"
	RoleAssistant Role = "assistant"
	RoleTool      Role = "tool"
	RoleSystem    Role = "system"
)

// Message is one transcript entry, flattened to text. Tool activity is carried
// as RoleTool with the tool name in Tool; writers that have no native tool
// representation fold these into assistant text.
type Message struct {
	Role Role
	Tool string
	Text string
	Time time.Time
}

// Session is the metadata a scanner returns for one stored conversation.
// Transcripts are loaded on demand via the harness Load method.
type Session struct {
	Harness   string // harness key: claude, codex, pi, gemini, copilot
	ID        string
	Path      string // absolute path of the session file or directory
	Cwd       string // project directory the session belongs to; may be ""
	Title     string
	Model     string // best-effort model name; may be ""
	CreatedAt time.Time
	UpdatedAt time.Time
	NumMsgs   int // user + assistant messages
}

// WriteResult reports what a transplant writer produced.
type WriteResult struct {
	Path      string   // file created in the target store
	SessionID string   // id under which the target harness knows the session
	Cwd       string   // directory the resume command should run from
	ResumeCmd []string // argv of the target harness's native resume command
}
