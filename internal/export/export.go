// Package export renders a session transcript as markdown.
package export

import (
	"fmt"
	"strings"

	"github.com/DevMello/seance-tui/internal/model"
)

// Markdown renders the session and transcript as a readable document.
func Markdown(s *model.Session, msgs []model.Message) string {
	var b strings.Builder
	title := s.Title
	if title == "" {
		title = s.ID
	}
	fmt.Fprintf(&b, "# %s\n\n", title)
	fmt.Fprintf(&b, "- Source: %s session `%s`\n", s.Harness, s.ID)
	if s.Cwd != "" {
		fmt.Fprintf(&b, "- Project: `%s`\n", s.Cwd)
	}
	if s.Model != "" {
		fmt.Fprintf(&b, "- Model: %s\n", s.Model)
	}
	if !s.CreatedAt.IsZero() {
		fmt.Fprintf(&b, "- Started: %s\n", s.CreatedAt.Format("2006-01-02 15:04 MST"))
	}
	if !s.UpdatedAt.IsZero() {
		fmt.Fprintf(&b, "- Last activity: %s\n", s.UpdatedAt.Format("2006-01-02 15:04 MST"))
	}
	b.WriteString("\n---\n")
	for _, m := range msgs {
		switch m.Role {
		case model.RoleUser:
			b.WriteString("\n## User\n\n")
			b.WriteString(m.Text)
		case model.RoleAssistant:
			b.WriteString("\n## Assistant\n\n")
			b.WriteString(m.Text)
		case model.RoleTool:
			name := m.Tool
			if name == "" {
				name = "output"
			}
			fmt.Fprintf(&b, "\n> **tool: %s**\n\n", name)
			if strings.TrimSpace(m.Text) != "" {
				fmt.Fprintf(&b, "```\n%s\n```\n", strings.TrimRight(m.Text, "\n"))
			}
		case model.RoleSystem:
			fmt.Fprintf(&b, "\n> _%s_\n", strings.ReplaceAll(m.Text, "\n", " "))
		}
		b.WriteString("\n")
	}
	return b.String()
}
