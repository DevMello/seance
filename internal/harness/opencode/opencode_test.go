package opencode

import (
	"path/filepath"
	"testing"

	"github.com/DevMello/seance-tui/internal/model"
)

func fixture() *Harness {
	return New(filepath.Join("..", "..", "..", "testdata", "stores", "opencode"))
}

func TestScanAndLoad(t *testing.T) {
	h := fixture()
	sessions, err := h.Scan()
	if err != nil {
		t.Fatal(err)
	}
	if len(sessions) != 1 {
		t.Fatalf("got %d sessions, want 1", len(sessions))
	}
	s := sessions[0]
	if s.ID != "ses_zzz001" {
		t.Errorf("id = %q", s.ID)
	}
	if s.Title != "Wire up config loader" {
		t.Errorf("title = %q", s.Title)
	}
	if want := filepath.FromSlash("D:/Projects/demo"); s.Cwd != want {
		t.Errorf("cwd = %q, want %q", s.Cwd, want)
	}
	if s.NumMsgs != 2 {
		t.Errorf("NumMsgs = %d, want 2", s.NumMsgs)
	}
	msgs, err := h.Load(&s)
	if err != nil {
		t.Fatal(err)
	}
	wantRoles := []model.Role{model.RoleUser, model.RoleAssistant, model.RoleTool}
	if len(msgs) != len(wantRoles) {
		t.Fatalf("got %d messages, want %d: %+v", len(msgs), len(wantRoles), msgs)
	}
	if msgs[2].Tool != "bash" {
		t.Errorf("tool part name = %q", msgs[2].Tool)
	}
}
