package export

import (
	"strings"
	"testing"
	"time"

	"github.com/DevMello/seance-tui/internal/model"
)

func TestMarkdown(t *testing.T) {
	s := &model.Session{
		Harness: "codex", ID: "abc-123", Title: "Fix the thing",
		Cwd: `D:\Projects\demo`, Model: "gpt-5",
		CreatedAt: time.Date(2026, 8, 1, 9, 0, 0, 0, time.UTC),
	}
	msgs := []model.Message{
		{Role: model.RoleUser, Text: "please fix"},
		{Role: model.RoleAssistant, Text: "fixed it"},
		{Role: model.RoleTool, Tool: "shell", Text: "ls output"},
		{Role: model.RoleSystem, Text: "conversation compacted"},
	}
	md := Markdown(s, msgs)
	for _, want := range []string{
		"# Fix the thing",
		"codex session `abc-123`",
		"## User",
		"please fix",
		"## Assistant",
		"fixed it",
		"**tool: shell**",
		"```\nls output\n```",
		"_conversation compacted_",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("markdown missing %q\n---\n%s", want, md)
		}
	}
}
