package vscode

import (
	"path/filepath"
	"testing"

	"github.com/DevMello/seance-tui/internal/model"
	"github.com/DevMello/seance-tui/internal/scanutil"
)

func fixture() *Harness { return New(filepath.Join("..", "..", "..", "testdata", "stores", "vscode")) }

func TestScan(t *testing.T) {
	h := fixture()
	if !h.StorePresent() {
		t.Fatal("fixture store not found")
	}
	sessions, err := h.Scan()
	if err != nil {
		t.Fatal(err)
	}
	if len(sessions) != 2 {
		t.Fatalf("got %d sessions, want 2 (corrupt.json must be skipped)", len(sessions))
	}
	s := sessions[0] // newest first
	if s.ID != "7d3f2a10-9c4e-4b8a-a1d2-3e5f6a7b8c9d" {
		t.Errorf("newest session = %q", s.ID)
	}
	if s.Title != "Add college search feature" {
		t.Errorf("customTitle not used: %q", s.Title)
	}
	if want := filepath.FromSlash("d:/Projects/demo"); s.Cwd != want {
		t.Errorf("cwd = %q, want %q", s.Cwd, want)
	}
	if s.Model != "copilot/gpt-5" {
		t.Errorf("model = %q", s.Model)
	}
	if s.NumMsgs != 4 {
		t.Errorf("NumMsgs = %d, want 4", s.NumMsgs)
	}
	if sessions[1].Title != "explain this regex" {
		t.Errorf("first-user-message title fallback: %q", sessions[1].Title)
	}
}

func TestLoad(t *testing.T) {
	h := fixture()
	sessions, err := h.Scan()
	if err != nil {
		t.Fatal(err)
	}
	var s *model.Session
	for i := range sessions {
		if sessions[i].ID == "7d3f2a10-9c4e-4b8a-a1d2-3e5f6a7b8c9d" {
			s = &sessions[i]
		}
	}
	if s == nil {
		t.Fatal("session not scanned")
	}
	msgs, err := h.Load(s)
	if err != nil {
		t.Fatal(err)
	}
	wantRoles := []model.Role{model.RoleUser, model.RoleAssistant, model.RoleTool, model.RoleUser, model.RoleAssistant}
	if len(msgs) != len(wantRoles) {
		t.Fatalf("got %d messages, want %d: %+v", len(msgs), len(wantRoles), msgs)
	}
	for i, r := range wantRoles {
		if msgs[i].Role != r {
			t.Errorf("msg %d role = %q, want %q", i, msgs[i].Role, r)
		}
	}
	// Text chunks concatenate with inline references rendered as `basename`;
	// thinking parts are dropped.
	if want := "I'll add a search box to the header in `search.py` and wire it up."; msgs[1].Text != want {
		t.Errorf("assistant text = %q, want %q", msgs[1].Text, want)
	}
	if msgs[2].Tool != "copilot_applyPatch" || msgs[2].Text != `Using "Apply Patch"` {
		t.Errorf("tool msg = %q %q", msgs[2].Tool, msgs[2].Text)
	}
}

func TestResumeCmd(t *testing.T) {
	h := fixture()
	cwd, argv := h.ResumeCmd(&model.Session{Cwd: filepath.FromSlash("d:/Projects/demo")})
	if cwd != filepath.FromSlash("d:/Projects/demo") || argv[0] != "code" {
		t.Errorf("resume = %q %v", cwd, argv)
	}
}

func TestWorkspaceCwdDecoding(t *testing.T) {
	cases := map[string]string{
		"file:///d%3A/Projects/demo":    filepath.FromSlash("d:/Projects/demo"),
		"file:///home/pranav/proj":      filepath.FromSlash("/home/pranav/proj"),
		"file:///C%3A/Users/x/My%20Dir": filepath.FromSlash("C:/Users/x/My Dir"),
	}
	for uri, want := range cases {
		got := scanutil.PathFromFileURI(uri)
		if got != want {
			t.Errorf("PathFromFileURI(%q) = %q, want %q", uri, got, want)
		}
	}
}
