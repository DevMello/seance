package claude

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/DevMello/seance-tui/internal/model"
)

const fixtureRoot = "../../../testdata/stores/claude"

func TestMungeCwd(t *testing.T) {
	// mappings verified against real ~/.claude/projects dir names
	cases := map[string]string{
		`C:\Users\pranav\Projects\ac`:    "C--Users-pranav-Projects-ac",
		`D:\Projects\calai`:              "D--Projects-calai",
		`D:\Projects\oss\repos\a__b`:     "D--Projects-oss-repos-a--b",
		`/home/user/proj.name`:           "-home-user-proj-name",
		`D:\Projects\keep-hyphen`:        "D--Projects-keep-hyphen",
	}
	for in, want := range cases {
		if got := MungeCwd(in); got != want {
			t.Errorf("MungeCwd(%q) = %q, want %q", in, got, want)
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
	// the metadata-only file (queue-operations only) must be skipped
	if len(sessions) != 1 {
		t.Fatalf("got %d sessions, want 1 (metadata-only file must be skipped)", len(sessions))
	}
	s := sessions[0]
	if s.ID != "6f9a1b2c-3d4e-4f50-a1b2-c3d4e5f6a7b8" {
		t.Errorf("ID = %q", s.ID)
	}
	if s.Title != "Demo test fixing" {
		t.Errorf("Title = %q, want custom-title", s.Title)
	}
	if s.Cwd != `D:\Projects\demo` {
		t.Errorf("Cwd = %q", s.Cwd)
	}
	if s.NumMsgs != 3 {
		t.Errorf("NumMsgs = %d, want 3", s.NumMsgs)
	}
	if s.Model != "claude-sonnet-5" {
		t.Errorf("Model = %q", s.Model)
	}
	if want := time.Date(2026, 8, 10, 8, 0, 0, 290e6, time.UTC); !s.CreatedAt.Equal(want) {
		t.Errorf("CreatedAt = %v, want %v", s.CreatedAt, want)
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
		model.RoleUser, model.RoleAssistant, model.RoleTool, model.RoleTool,
		model.RoleAssistant, model.RoleSystem, model.RoleSystem,
	}
	if len(msgs) != len(wantRoles) {
		t.Fatalf("got %d messages, want %d: %+v", len(msgs), len(wantRoles), msgs)
	}
	for i, r := range wantRoles {
		if msgs[i].Role != r {
			t.Errorf("msg[%d].Role = %s, want %s", i, msgs[i].Role, r)
		}
	}
	if msgs[2].Tool != "Bash" {
		t.Errorf("tool_use name = %q", msgs[2].Tool)
	}
	if !strings.Contains(msgs[3].Text, "ok") {
		t.Errorf("tool_result text = %q", msgs[3].Text)
	}
	for _, m := range msgs {
		if strings.Contains(m.Text, "reasoning text") {
			t.Error("thinking block leaked into transcript")
		}
	}
}

func TestWriteRoundTrip(t *testing.T) {
	root := t.TempDir()
	h := New(root)
	in := []model.Message{
		{Role: model.RoleUser, Text: "hello from codex", Time: time.Date(2026, 8, 1, 10, 0, 0, 0, time.UTC)},
		{Role: model.RoleAssistant, Text: "hi there", Time: time.Date(2026, 8, 1, 10, 0, 5, 0, time.UTC)},
		{Role: model.RoleTool, Tool: "shell", Text: "file listing output"},
		{Role: model.RoleSystem, Text: "conversation compacted"},
	}
	res, err := h.Write("Port me", `D:\Projects\demo`, "codex", in)
	if err != nil {
		t.Fatal(err)
	}
	wantDir := filepath.Join(root, "projects", "D--Projects-demo")
	if filepath.Dir(res.Path) != wantDir {
		t.Errorf("path dir = %q, want %q", filepath.Dir(res.Path), wantDir)
	}
	if filepath.Base(res.Path) != res.SessionID+".jsonl" {
		t.Errorf("filename %q must be <sessionID>.jsonl", filepath.Base(res.Path))
	}
	if res.ResumeCmd[0] != "claude" || res.ResumeCmd[1] != "--resume" || res.ResumeCmd[2] != res.SessionID {
		t.Errorf("resume cmd = %v", res.ResumeCmd)
	}

	// every transcript record must carry a timestamp (load-bearing for
	// claude's session discovery) and valid JSON lines throughout
	raw, err := os.ReadFile(res.Path)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimRight(string(raw), "\n"), "\n")
	for i, ln := range lines {
		var rec map[string]any
		if err := json.Unmarshal([]byte(ln), &rec); err != nil {
			t.Fatalf("line %d is not valid JSON: %v", i+1, err)
		}
		typ := rec["type"].(string)
		if typ == "user" || typ == "assistant" {
			if ts, _ := rec["timestamp"].(string); ts == "" {
				t.Errorf("line %d (%s) missing timestamp", i+1, typ)
			}
		}
	}

	sessions, err := h.Scan()
	if err != nil {
		t.Fatal(err)
	}
	if len(sessions) != 1 {
		t.Fatalf("round-trip scan found %d sessions", len(sessions))
	}
	s := sessions[0]
	if s.ID != res.SessionID {
		t.Errorf("scanned ID %q != written %q", s.ID, res.SessionID)
	}
	if s.Title != "[seance] Port me" {
		t.Errorf("Title = %q", s.Title)
	}
	msgs, err := h.Load(&s)
	if err != nil {
		t.Fatal(err)
	}
	// preamble + user + assistant + folded tool + folded system context
	if len(msgs) != 5 {
		t.Fatalf("round-trip got %d messages: %+v", len(msgs), msgs)
	}
	if !strings.Contains(msgs[0].Text, "Imported from a codex session") {
		t.Errorf("missing provenance preamble: %q", msgs[0].Text)
	}
	if msgs[1].Text != "hello from codex" || msgs[1].Role != model.RoleUser {
		t.Errorf("msg[1] = %+v", msgs[1])
	}
	if msgs[2].Text != "hi there" || msgs[2].Role != model.RoleAssistant {
		t.Errorf("msg[2] = %+v", msgs[2])
	}
	if !strings.Contains(msgs[3].Text, "[shell]") || !strings.Contains(msgs[3].Text, "file listing output") {
		t.Errorf("tool fold = %q", msgs[3].Text)
	}
	if !strings.HasPrefix(msgs[4].Text, "[context]") {
		t.Errorf("system fold = %q", msgs[4].Text)
	}
}

func TestWriteRefusesEmptyCwd(t *testing.T) {
	h := New(t.TempDir())
	_, err := h.Write("x", "", "codex", nil)
	if err == nil {
		t.Fatal("expected an error for empty cwd")
	}
}
