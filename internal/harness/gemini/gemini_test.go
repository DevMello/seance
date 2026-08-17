package gemini

import (
	"testing"
	"time"

	"github.com/DevMello/seance-tui/internal/model"
)

const fixtureRoot = "../../../testdata/stores/gemini"

func findByID(t *testing.T, sessions []model.Session, id string) *model.Session {
	t.Helper()
	for i := range sessions {
		if sessions[i].ID == id {
			return &sessions[i]
		}
	}
	t.Fatalf("session %s not found in %+v", id, sessions)
	return nil
}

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
		t.Fatalf("got %d sessions, want 2 (current + legacy)", len(sessions))
	}

	cur := findByID(t, sessions, "aaaa1111-2222-4333-8444-555566667777")
	if cur.Cwd != `d:\projects\demo` {
		t.Errorf("current Cwd = %q (want projects.json mapping)", cur.Cwd)
	}
	if cur.NumMsgs != 2 {
		t.Errorf("current NumMsgs = %d, want 2 (re-emitted record deduplicated)", cur.NumMsgs)
	}
	if cur.Model != "gemini-3-flash-preview" {
		t.Errorf("current Model = %q", cur.Model)
	}
	if want := time.Date(2026, 8, 10, 9, 0, 5, 0, time.UTC); !cur.UpdatedAt.Equal(want) {
		t.Errorf("current UpdatedAt = %v, want %v ($set patch)", cur.UpdatedAt, want)
	}

	leg := findByID(t, sessions, "ee23862f-087a-4a5b-8fbd-95d0fac4f413")
	if leg.NumMsgs != 2 {
		t.Errorf("legacy NumMsgs = %d, want 2", leg.NumMsgs)
	}
	if leg.Model != "gemini-2.5-pro" {
		t.Errorf("legacy Model = %q", leg.Model)
	}
	if leg.Cwd != "" {
		t.Errorf("legacy Cwd = %q, want unknown", leg.Cwd)
	}
}

func TestLoadCurrentDedups(t *testing.T) {
	h := New(fixtureRoot)
	sessions, _ := h.Scan()
	cur := findByID(t, sessions, "aaaa1111-2222-4333-8444-555566667777")
	msgs, err := h.Load(cur)
	if err != nil {
		t.Fatal(err)
	}
	// user + assistant (last emission wins) + its tool call
	wantRoles := []model.Role{model.RoleUser, model.RoleAssistant, model.RoleTool}
	if len(msgs) != len(wantRoles) {
		t.Fatalf("got %d messages, want %d: %+v", len(msgs), len(wantRoles), msgs)
	}
	for i, r := range wantRoles {
		if msgs[i].Role != r {
			t.Errorf("msg[%d].Role = %s, want %s", i, msgs[i].Role, r)
		}
	}
	if msgs[2].Tool != "read_file" {
		t.Errorf("toolCall name = %q", msgs[2].Tool)
	}
}

func TestLoadLegacy(t *testing.T) {
	h := New(fixtureRoot)
	sessions, _ := h.Scan()
	leg := findByID(t, sessions, "ee23862f-087a-4a5b-8fbd-95d0fac4f413")
	msgs, err := h.Load(leg)
	if err != nil {
		t.Fatal(err)
	}
	if len(msgs) != 2 || msgs[0].Role != model.RoleUser || msgs[1].Role != model.RoleAssistant {
		t.Fatalf("legacy messages: %+v", msgs)
	}
	if msgs[0].Text != "What does the deploy script do?" {
		t.Errorf("legacy user text = %q", msgs[0].Text)
	}
}
