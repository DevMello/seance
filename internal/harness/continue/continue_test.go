package continuedev

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/DevMello/seance-tui/internal/model"
)

func fixture() *Harness {
	return New(filepath.Join("..", "..", "..", "testdata", "stores", "continue"))
}

func TestScan(t *testing.T) {
	h := fixture()
	if !h.StorePresent() {
		t.Fatal("fixture store not found")
	}
	sessions, err := h.Scan()
	if err != nil {
		t.Fatal(err)
	}
	if len(sessions) != 2 {
		t.Fatalf("got %d sessions, want 2 (corrupt.json and sessions.json must be skipped)", len(sessions))
	}
	byID := map[string]model.Session{}
	for _, s := range sessions {
		byID[s.ID] = s
	}
	s1 := byID["3f8a2b1c-4d5e-4f60-8a9b-0c1d2e3f4a5b"]
	if s1.Title != "Refactor the parser" {
		t.Errorf("title = %q", s1.Title)
	}
	if want := filepath.FromSlash("d:/Projects/demo"); s1.Cwd != want {
		t.Errorf("cwd = %q, want %q (file URI must decode)", s1.Cwd, want)
	}
	if s1.Model != "Claude Sonnet" {
		t.Errorf("model = %q", s1.Model)
	}
	if s1.NumMsgs != 3 {
		t.Errorf("NumMsgs = %d, want 3", s1.NumMsgs)
	}
	if want := time.UnixMilli(1764800000000); !s1.CreatedAt.Equal(want) {
		t.Errorf("createdAt = %v, want %v (from sessions.json index)", s1.CreatedAt, want)
	}
	s2 := byID["9e8d7c6b-5a49-4382-b1a0-f9e8d7c6b5a4"]
	if s2.Title != "hello" {
		t.Errorf("first-user-message title fallback: %q", s2.Title)
	}
	if s2.Cwd != "/home/pranav/proj" {
		t.Errorf("plain-path cwd mangled: %q", s2.Cwd)
	}
}

func TestLoad(t *testing.T) {
	h := fixture()
	sessions, err := h.Scan()
	if err != nil {
		t.Fatal(err)
	}
	var s *model.Session
	for i := range sessions {
		if sessions[i].ID == "3f8a2b1c-4d5e-4f60-8a9b-0c1d2e3f4a5b" {
			s = &sessions[i]
		}
	}
	if s == nil {
		t.Fatal("session not scanned")
	}
	msgs, err := h.Load(s)
	if err != nil {
		t.Fatal(err)
	}
	wantRoles := []model.Role{
		model.RoleUser, model.RoleAssistant, model.RoleTool, // toolCalls on the assistant turn
		model.RoleTool, // the tool-result message
		model.RoleAssistant,
	}
	if len(msgs) != len(wantRoles) {
		t.Fatalf("got %d messages, want %d: %+v", len(msgs), len(wantRoles), msgs)
	}
	for i, r := range wantRoles {
		if msgs[i].Role != r {
			t.Errorf("msg %d role = %q, want %q", i, msgs[i].Role, r)
		}
	}
	if msgs[2].Tool != "edit_file" {
		t.Errorf("tool call name = %q", msgs[2].Tool)
	}
	if msgs[1].Text != "I'll switch it to bufio.Scanner." {
		t.Errorf("assistant part-array content = %q", msgs[1].Text)
	}
}
