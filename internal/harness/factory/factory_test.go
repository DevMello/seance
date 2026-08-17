package factory

import (
	"path/filepath"
	"testing"

	"github.com/DevMello/seance-tui/internal/model"
)

func fixture() *Harness { return New(filepath.Join("..", "..", "..", "testdata", "stores", "factory")) }

func TestScan(t *testing.T) {
	h := fixture()
	sessions, err := h.Scan()
	if err != nil {
		t.Fatal(err)
	}
	if len(sessions) != 1 {
		t.Fatalf("got %d sessions, want 1", len(sessions))
	}
	s := sessions[0]
	if s.ID != "f1e2d3c4-5678-4abc-9def-0123456789ab" {
		t.Errorf("id = %q", s.ID)
	}
	if s.Title != "Speed up CI" {
		t.Errorf("title from session_start = %q", s.Title)
	}
	if s.Cwd != `D:\Projects\demo` || s.Model != "claude-opus-4" {
		t.Errorf("cwd/model = %q %q", s.Cwd, s.Model)
	}
	if s.NumMsgs != 2 {
		t.Errorf("NumMsgs = %d, want 2", s.NumMsgs)
	}
}

func TestLoad(t *testing.T) {
	h := fixture()
	sessions, _ := h.Scan()
	if len(sessions) == 0 {
		t.Fatal("no sessions")
	}
	msgs, err := h.Load(&sessions[0])
	if err != nil {
		t.Fatal(err)
	}
	wantRoles := []model.Role{model.RoleUser, model.RoleAssistant, model.RoleTool}
	if len(msgs) != len(wantRoles) {
		t.Fatalf("got %d messages, want %d: %+v", len(msgs), len(wantRoles), msgs)
	}
	if msgs[1].Text != "The docker layer cache is cold on every run." {
		t.Errorf("thinking block leaked: %q", msgs[1].Text)
	}
	if msgs[2].Tool != "run_command" {
		t.Errorf("tool = %q", msgs[2].Tool)
	}
}
