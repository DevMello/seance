package kilo

import (
	"path/filepath"
	"testing"
)

func fixture() *Harness { return New(filepath.Join("..", "..", "..", "testdata", "stores", "kilo")) }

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
	if s.Title != "profile the API" {
		t.Errorf("title must come from the first user message with <task> stripped, got %q", s.Title)
	}
	if s.NumMsgs != 2 {
		t.Errorf("NumMsgs = %d, want 2", s.NumMsgs)
	}
	msgs, err := h.Load(&s)
	if err != nil {
		t.Fatal(err)
	}
	if len(msgs) != 2 {
		t.Errorf("messages = %+v", msgs)
	}
}
