package goose

import (
	"path/filepath"
	"testing"

	"github.com/DevMello/seance-tui/internal/model"
)

func fixture() *Harness { return New(filepath.Join("..", "..", "..", "testdata", "stores", "goose")) }

func TestScanAndLoad(t *testing.T) {
	h := fixture()
	sessions, err := h.Scan()
	if err != nil {
		t.Fatal(err)
	}
	if len(sessions) != 1 {
		t.Fatalf("got %d sessions, want 1 (sessions.db must be ignored)", len(sessions))
	}
	s := sessions[0]
	if s.ID != "20260101_120000" {
		t.Errorf("id = %q", s.ID)
	}
	if s.Title != "tidy the readme" {
		t.Errorf("title from metadata description = %q", s.Title)
	}
	if s.Cwd != "/home/pranav/proj" {
		t.Errorf("cwd = %q", s.Cwd)
	}
	if s.NumMsgs != 2 {
		t.Errorf("NumMsgs = %d, want 2", s.NumMsgs)
	}
	msgs, err := h.Load(&s)
	if err != nil {
		t.Fatal(err)
	}
	if len(msgs) != 2 || msgs[0].Role != model.RoleUser || msgs[1].Role != model.RoleAssistant {
		t.Errorf("messages = %+v", msgs)
	}
}
