package kimi

import (
	"path/filepath"
	"testing"

	"github.com/DevMello/seance-tui/internal/model"
)

func fixture() *Harness { return New(filepath.Join("..", "..", "..", "testdata", "stores", "kimi")) }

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
	if s.ID != "session_20260810_xyz" {
		t.Errorf("id = %q", s.ID)
	}
	if s.Title != "port the scraper" {
		t.Errorf("title from state.json = %q", s.Title)
	}
	if s.Cwd != `D:\Projects\demo` || s.Model != "kimi-k2" {
		t.Errorf("cwd/model = %q %q", s.Cwd, s.Model)
	}
	if s.NumMsgs != 2 {
		t.Errorf("NumMsgs = %d, want 2 (turn.prompt must not double-count)", s.NumMsgs)
	}
	msgs, err := h.Load(&s)
	if err != nil {
		t.Fatal(err)
	}
	if len(msgs) != 2 || msgs[0].Role != model.RoleUser || msgs[1].Role != model.RoleAssistant {
		t.Errorf("messages = %+v", msgs)
	}
}
