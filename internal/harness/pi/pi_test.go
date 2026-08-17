package pi

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/DevMello/seance-tui/internal/model"
)

const fixtureRoot = "../../../testdata/stores/pi"

func TestEncodeCwd(t *testing.T) {
	// encoding rule from pi's session-manager.ts getDefaultSessionDirPath
	cases := map[string]string{
		`D:\Projects\oss`:  "--D--Projects-oss--",
		`D:\Projects\demo`: "--D--Projects-demo--",
		"/home/user/proj":  "--home-user-proj--",
	}
	for in, want := range cases {
		if got := EncodeCwd(in); got != want {
			t.Errorf("EncodeCwd(%q) = %q, want %q", in, got, want)
		}
	}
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
	if len(sessions) != 1 {
		t.Fatalf("got %d sessions, want 1", len(sessions))
	}
	s := sessions[0]
	if s.ID != "0198a7e0-1111-7bbb-8001-123456789abc" {
		t.Errorf("ID = %q", s.ID)
	}
	if s.Title != "Config flag rename" {
		t.Errorf("Title = %q (want session_info name)", s.Title)
	}
	if s.Cwd != `D:\Projects\demo` {
		t.Errorf("Cwd = %q", s.Cwd)
	}
	if s.NumMsgs != 3 {
		t.Errorf("NumMsgs = %d, want 3", s.NumMsgs)
	}
	if s.Model != "claude-sonnet-4-5" {
		t.Errorf("Model = %q", s.Model)
	}
}

func TestLoadFixture(t *testing.T) {
	h := New(fixtureRoot)
	sessions, _ := h.Scan()
	msgs, err := h.Load(&sessions[0])
	if err != nil {
		t.Fatal(err)
	}
	wantRoles := []model.Role{
		model.RoleUser, model.RoleAssistant, model.RoleTool, model.RoleTool, model.RoleAssistant,
	}
	if len(msgs) != len(wantRoles) {
		t.Fatalf("got %d messages, want %d: %+v", len(msgs), len(wantRoles), msgs)
	}
	for i, r := range wantRoles {
		if msgs[i].Role != r {
			t.Errorf("msg[%d].Role = %s, want %s", i, msgs[i].Role, r)
		}
	}
	if msgs[2].Tool != "bash" || msgs[3].Tool != "bash" {
		t.Errorf("tool names: %q %q", msgs[2].Tool, msgs[3].Tool)
	}
}

func TestHeaderMustBeFirst(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "sessions", "--D--Projects-x--")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	// first parseable line is not a session header -> file rejected
	bad := `{"type":"message","id":"a","parentId":null,"timestamp":"2026-08-10T09:00:01.000Z","message":{"role":"user","content":"hi"}}` + "\n"
	if err := os.WriteFile(filepath.Join(dir, "bad.jsonl"), []byte(bad), 0o644); err != nil {
		t.Fatal(err)
	}
	h := New(root)
	sessions, err := h.Scan()
	if err != nil {
		t.Fatal(err)
	}
	if len(sessions) != 0 {
		t.Fatalf("headerless file must be rejected, got %+v", sessions)
	}
}

func TestWriteRoundTrip(t *testing.T) {
	root := t.TempDir()
	h := New(root)
	in := []model.Message{
		{Role: model.RoleUser, Text: "hello from claude", Time: time.Date(2026, 8, 1, 10, 0, 0, 0, time.UTC)},
		{Role: model.RoleAssistant, Text: "hi there"},
		{Role: model.RoleTool, Tool: "Read", Text: "file contents"},
	}
	res, err := h.Write("Port me", `D:\Projects\demo`, "claude", in)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(res.Path) != filepath.Join(root, "sessions", "--D--Projects-demo--") {
		t.Errorf("wrong dir: %q", res.Path)
	}

	raw, err := os.ReadFile(res.Path)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimRight(string(raw), "\n"), "\n")

	// line 1: v3 header whose id matches the returned session id
	var hd struct {
		Type    string `json:"type"`
		Version int    `json:"version"`
		ID      string `json:"id"`
		Cwd     string `json:"cwd"`
	}
	if err := json.Unmarshal([]byte(lines[0]), &hd); err != nil {
		t.Fatal(err)
	}
	if hd.Type != "session" || hd.Version != 3 || hd.ID != res.SessionID || hd.Cwd != `D:\Projects\demo` {
		t.Errorf("header wrong: %+v", hd)
	}

	// entries chain: first parentId null, then each parentId = previous id
	type entry struct {
		ID       string  `json:"id"`
		ParentID *string `json:"parentId"`
	}
	var prev string
	for i, ln := range lines[1:] {
		var e entry
		if err := json.Unmarshal([]byte(ln), &e); err != nil {
			t.Fatalf("entry line %d invalid: %v", i+1, err)
		}
		if i == 0 {
			if e.ParentID != nil {
				t.Errorf("first entry parentId = %v, want null", *e.ParentID)
			}
		} else if e.ParentID == nil || *e.ParentID != prev {
			t.Errorf("entry %d parent chain broken", i)
		}
		prev = e.ID
	}

	sessions, err := h.Scan()
	if err != nil {
		t.Fatal(err)
	}
	if len(sessions) != 1 || sessions[0].ID != res.SessionID {
		t.Fatalf("round-trip scan: %+v", sessions)
	}
	if sessions[0].Title != "[seance] Port me" {
		t.Errorf("Title = %q", sessions[0].Title)
	}
	msgs, err := h.Load(&sessions[0])
	if err != nil {
		t.Fatal(err)
	}
	// preamble + user + assistant + folded tool
	if len(msgs) != 4 {
		t.Fatalf("round-trip got %d messages: %+v", len(msgs), msgs)
	}
	if !strings.Contains(msgs[3].Text, "[Read]") {
		t.Errorf("tool fold = %q", msgs[3].Text)
	}
}

func TestWriteRefusesEmptyCwd(t *testing.T) {
	h := New(t.TempDir())
	if _, err := h.Write("x", "", "claude", nil); err == nil {
		t.Fatal("expected an error for empty cwd")
	}
}
