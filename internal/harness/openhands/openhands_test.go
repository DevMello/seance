package openhands

import (
	"path/filepath"
	"testing"

	"github.com/DevMello/seance-tui/internal/model"
)

func fixture() *Harness {
	return New(filepath.Join("..", "..", "..", "testdata", "stores", "openhands"))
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
	if s.ID != "0123456789abcdef0123456789abcdef" {
		t.Errorf("id = %q", s.ID)
	}
	if s.Title != "summarize this repo" {
		t.Errorf("title = %q", s.Title)
	}
	if s.NumMsgs != 2 {
		t.Errorf("NumMsgs = %d, want 2 (ActionEvent must not count)", s.NumMsgs)
	}
	msgs, err := h.Load(&s)
	if err != nil {
		t.Fatal(err)
	}
	if len(msgs) != 2 || msgs[0].Role != model.RoleUser || msgs[1].Role != model.RoleAssistant {
		t.Errorf("messages = %+v", msgs)
	}
}
