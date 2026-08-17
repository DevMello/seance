package gptme

import (
	"path/filepath"
	"testing"

	"github.com/DevMello/seance-tui/internal/model"
)

func fixture() *Harness { return New(filepath.Join("..", "..", "..", "testdata", "stores", "gptme")) }

func TestScanAndLoad(t *testing.T) {
	h := fixture()
	sessions, err := h.Scan()
	if err != nil {
		t.Fatal(err)
	}
	if len(sessions) != 1 {
		t.Fatalf("got %d sessions, want 1 (test- prefixed dirs must be hidden)", len(sessions))
	}
	s := sessions[0]
	if s.ID != "2026-03-05-dancing-happy-walrus" || s.Title != s.ID {
		t.Errorf("id/title = %q %q", s.ID, s.Title)
	}
	if s.Cwd != "/home/pranav/data" {
		t.Errorf("workspace from config.toml = %q", s.Cwd)
	}
	if s.NumMsgs != 2 {
		t.Errorf("NumMsgs = %d, want 2 (system not counted)", s.NumMsgs)
	}
	msgs, err := h.Load(&s)
	if err != nil {
		t.Fatal(err)
	}
	wantRoles := []model.Role{model.RoleSystem, model.RoleUser, model.RoleAssistant}
	if len(msgs) != len(wantRoles) {
		t.Fatalf("got %d messages: %+v", len(msgs), msgs)
	}
	for i, r := range wantRoles {
		if msgs[i].Role != r {
			t.Errorf("msg %d role = %q, want %q", i, msgs[i].Role, r)
		}
	}
}
