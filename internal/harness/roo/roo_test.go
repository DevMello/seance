package roo

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/DevMello/seance-tui/internal/model"
)

func fixture() *Harness { return New(filepath.Join("..", "..", "..", "testdata", "stores", "roo")) }

func TestScan(t *testing.T) {
	h := fixture()
	sessions, err := h.Scan()
	if err != nil {
		t.Fatal(err)
	}
	if len(sessions) != 1 {
		t.Fatalf("got %d sessions, want 1 (_index.json must not be a session)", len(sessions))
	}
	s := sessions[0]
	if s.ID != "019134f2-aaaa-7bbb-8ccc-1234567890ab" {
		t.Errorf("id = %q", s.ID)
	}
	if s.Title != "write unit tests for utils" {
		t.Errorf("title from history_item.json = %q", s.Title)
	}
	if s.Cwd != `D:\Projects\demo` {
		t.Errorf("cwd = %q", s.Cwd)
	}
	if want := time.UnixMilli(1755310000000); !s.CreatedAt.Equal(want) {
		t.Errorf("createdAt = %v, want %v", s.CreatedAt, want)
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
