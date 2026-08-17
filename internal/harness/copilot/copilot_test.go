package copilot

import (
	"testing"

	"github.com/DevMello/seance-tui/internal/model"
)

const fixtureRoot = "../../../testdata/stores/copilot"

func TestScanFixture(t *testing.T) {
	h := New(fixtureRoot)
	if !h.StorePresent() {
		t.Fatal("fixture store not found")
	}
	sessions, err := h.Scan()
	if err != nil {
		t.Fatal(err)
	}
	if len(sessions) != 2 {
		t.Fatalf("got %d sessions, want 2", len(sessions))
	}
	var full, meta *model.Session
	for i := range sessions {
		switch sessions[i].ID {
		case "1111aaaa-3333-4444-5555-666677778888":
			full = &sessions[i]
		case "1111bbbb-3333-4444-5555-666677778888":
			meta = &sessions[i]
		}
	}
	if full == nil || meta == nil {
		t.Fatalf("missing fixture sessions: %+v", sessions)
	}
	if full.Title != "Fix Login Bug" {
		t.Errorf("Title = %q (want workspace.yaml name)", full.Title)
	}
	if full.Cwd != `D:\Projects\demo` {
		t.Errorf("Cwd = %q", full.Cwd)
	}
	if full.NumMsgs != 2 {
		t.Errorf("NumMsgs = %d, want 2", full.NumMsgs)
	}
	if full.Model != "gpt-5.4-mini" {
		t.Errorf("Model = %q", full.Model)
	}
	// a session dir without events.jsonl is still listed from metadata
	if meta.NumMsgs != 0 || meta.Title != "Metadata Only Session" {
		t.Errorf("metadata-only session: %+v", meta)
	}
}

func TestLoadFixture(t *testing.T) {
	h := New(fixtureRoot)
	sessions, _ := h.Scan()
	var full *model.Session
	for i := range sessions {
		if sessions[i].ID == "1111aaaa-3333-4444-5555-666677778888" {
			full = &sessions[i]
		}
	}
	msgs, err := h.Load(full)
	if err != nil {
		t.Fatal(err)
	}
	wantRoles := []model.Role{model.RoleUser, model.RoleTool, model.RoleAssistant}
	if len(msgs) != len(wantRoles) {
		t.Fatalf("got %d messages, want %d: %+v", len(msgs), len(wantRoles), msgs)
	}
	for i, r := range wantRoles {
		if msgs[i].Role != r {
			t.Errorf("msg[%d].Role = %s, want %s", i, msgs[i].Role, r)
		}
	}
	if msgs[1].Tool != "powershell" {
		t.Errorf("tool name = %q", msgs[1].Tool)
	}
	// raw transformedContent (system reminder wrapper) must not leak
	if msgs[0].Text != "The login form throws a 500, fix it" {
		t.Errorf("user text = %q", msgs[0].Text)
	}
}

func TestParseWorkspaceYAML(t *testing.T) {
	got := parseWorkspaceYAML([]byte("id: abc\ncwd: D:\\x\\y\nname: \"Quoted Name\"\ncreated_at: 2026-01-01T00:00:00.000Z\n"))
	if got.ID != "abc" || got.Cwd != `D:\x\y` || got.Name != "Quoted Name" {
		t.Errorf("parsed: %+v", got)
	}
}
