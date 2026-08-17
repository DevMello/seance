package qwen

import (
	"path/filepath"
	"testing"

	"github.com/DevMello/seance-tui/internal/model"
)

func fixture() *Harness { return New(filepath.Join("..", "..", "..", "testdata", "stores", "qwen")) }

func TestScan(t *testing.T) {
	h := fixture()
	sessions, err := h.Scan()
	if err != nil {
		t.Fatal(err)
	}
	if len(sessions) != 2 {
		t.Fatalf("got %d sessions, want 2 (chats + archive)", len(sessions))
	}
	byID := map[string]model.Session{}
	for _, s := range sessions {
		byID[s.ID] = s
	}
	s := byID["6c2e4b1a-1234-4abc-9def-567890abcdef"]
	if s.Title != "Rename helper function" {
		t.Errorf("custom_title record must win, got %q", s.Title)
	}
	if s.Cwd != `D:\Projects\demo` || s.Model != "qwen3-coder" {
		t.Errorf("cwd/model = %q %q", s.Cwd, s.Model)
	}
	if s.NumMsgs != 2 {
		t.Errorf("NumMsgs = %d, want 2 (custom_title and tool_result records must not count)", s.NumMsgs)
	}
	if _, ok := byID["9b8c7d6e-4321-4fed-8cba-0987654321fe"]; !ok {
		t.Error("archived session not listed")
	}
}

func TestLoad(t *testing.T) {
	h := fixture()
	sessions, _ := h.Scan()
	for _, s := range sessions {
		if s.ID != "6c2e4b1a-1234-4abc-9def-567890abcdef" {
			continue
		}
		msgs, err := h.Load(&s)
		if err != nil {
			t.Fatal(err)
		}
		wantRoles := []model.Role{model.RoleUser, model.RoleAssistant, model.RoleTool, model.RoleTool}
		if len(msgs) != len(wantRoles) {
			t.Fatalf("got %d messages, want %d: %+v", len(msgs), len(wantRoles), msgs)
		}
		if msgs[1].Text != "Renaming util() to helper() everywhere." {
			t.Errorf("thought part leaked into assistant text: %q", msgs[1].Text)
		}
		if msgs[2].Tool != "edit" {
			t.Errorf("functionCall tool = %q", msgs[2].Tool)
		}
		return
	}
	t.Fatal("session not scanned")
}
