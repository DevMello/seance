package aider

import (
	"path/filepath"
	"testing"

	"github.com/DevMello/seance-tui/internal/model"
)

func fixture() *Harness { return New(filepath.Join("..", "..", "..", "testdata", "stores", "aider")) }

func TestScan(t *testing.T) {
	h := fixture()
	if !h.StorePresent() {
		t.Fatal("fixture history file not found")
	}
	sessions, err := h.Scan()
	if err != nil {
		t.Fatal(err)
	}
	if len(sessions) != 2 {
		t.Fatalf("got %d sessions, want 2 (one per chat-started header)", len(sessions))
	}
	// Newest first.
	if sessions[0].ID != "20260502-113000" || sessions[1].ID != "20260501-100000" {
		t.Errorf("order/ids = %q, %q", sessions[0].ID, sessions[1].ID)
	}
	if sessions[0].Title != "bump the timeout and log failures" {
		t.Errorf("multi-line user prompt title = %q", sessions[0].Title)
	}
	if sessions[1].Title != "add a retry to fetch" {
		t.Errorf("title = %q", sessions[1].Title)
	}
	if sessions[0].NumMsgs != 2 || sessions[1].NumMsgs != 2 {
		t.Errorf("NumMsgs = %d, %d, want 2, 2", sessions[0].NumMsgs, sessions[1].NumMsgs)
	}
}

func TestLoad(t *testing.T) {
	h := fixture()
	sessions, _ := h.Scan()
	var s *model.Session
	for i := range sessions {
		if sessions[i].ID == "20260501-100000" {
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
	wantRoles := []model.Role{model.RoleUser, model.RoleAssistant, model.RoleTool}
	if len(msgs) != len(wantRoles) {
		t.Fatalf("got %d messages: %+v", len(msgs), msgs)
	}
	for i, r := range wantRoles {
		if msgs[i].Role != r {
			t.Errorf("msg %d role = %q, want %q", i, msgs[i].Role, r)
		}
	}
	if msgs[2].Text != "Applied edit to net.py" {
		t.Errorf("tool text = %q", msgs[2].Text)
	}
}
