package cline

import (
	"path/filepath"
	"testing"

	"github.com/DevMello/seance-tui/internal/model"
)

func fixture() *Harness { return New(filepath.Join("..", "..", "..", "testdata", "stores", "cline")) }

func TestScanBothGenerations(t *testing.T) {
	h := fixture()
	if !h.StorePresent() {
		t.Fatal("fixture store not found")
	}
	sessions, err := h.Scan()
	if err != nil {
		t.Fatal(err)
	}
	if len(sessions) != 2 {
		t.Fatalf("got %d sessions, want 2 (one task, one SDK session)", len(sessions))
	}
	byID := map[string]model.Session{}
	for _, s := range sessions {
		byID[s.ID] = s
	}
	task := byID["1755300000000"]
	if task.Title != "add dark mode" {
		t.Errorf("task title from taskHistory.json = %q", task.Title)
	}
	if task.Cwd != `D:\Projects\demo` || task.Model != "claude-sonnet-4-6" {
		t.Errorf("task cwd/model = %q %q", task.Cwd, task.Model)
	}
	if task.NumMsgs != 2 {
		t.Errorf("task NumMsgs = %d, want 2", task.NumMsgs)
	}
	sdk := byID["1755400000000_ab3xk"]
	if sdk.Title != "Fix login bug" {
		t.Errorf("SDK title from manifest metadata = %q", sdk.Title)
	}
	if sdk.NumMsgs != 2 || sdk.Model != "claude-sonnet-4-6" {
		t.Errorf("SDK NumMsgs/model = %d %q", sdk.NumMsgs, sdk.Model)
	}
}

func TestLoadTask(t *testing.T) {
	h := fixture()
	sessions, _ := h.Scan()
	for _, s := range sessions {
		if s.ID != "1755300000000" {
			continue
		}
		msgs, err := h.Load(&s)
		if err != nil {
			t.Fatal(err)
		}
		wantRoles := []model.Role{model.RoleUser, model.RoleAssistant, model.RoleTool, model.RoleTool}
		if len(msgs) != len(wantRoles) {
			t.Fatalf("got %d messages, want %d: %+v", len(msgs), len(wantRoles), msgs)
		}
		for i, r := range wantRoles {
			if msgs[i].Role != r {
				t.Errorf("msg %d role = %q, want %q", i, msgs[i].Role, r)
			}
		}
		if msgs[2].Tool != "write_to_file" {
			t.Errorf("tool name = %q", msgs[2].Tool)
		}
		return
	}
	t.Fatal("task session not scanned")
}
