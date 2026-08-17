package codex

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/DevMello/seance-tui/internal/model"
)

const fixtureRoot = "../../../testdata/stores/codex"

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
	if s.ID != "0198a7e2-3f60-7aaa-8001-abcdef012345" {
		t.Errorf("ID = %q", s.ID)
	}
	if s.Cwd != `D:\Projects\demo` {
		t.Errorf("Cwd = %q", s.Cwd)
	}
	if s.NumMsgs != 2 {
		t.Errorf("NumMsgs = %d, want 2", s.NumMsgs)
	}
	if s.Model != "gpt-5" {
		t.Errorf("Model = %q (want turn_context model)", s.Model)
	}
	if !strings.HasPrefix(s.Title, "Add a healthcheck") {
		t.Errorf("Title = %q", s.Title)
	}
}

func TestLoadFixture(t *testing.T) {
	h := New(fixtureRoot)
	sessions, _ := h.Scan()
	msgs, err := h.Load(&sessions[0])
	if err != nil {
		t.Fatal(err)
	}
	wantRoles := []model.Role{model.RoleUser, model.RoleTool, model.RoleTool, model.RoleAssistant}
	if len(msgs) != len(wantRoles) {
		t.Fatalf("got %d messages, want %d: %+v", len(msgs), len(wantRoles), msgs)
	}
	for i, r := range wantRoles {
		if msgs[i].Role != r {
			t.Errorf("msg[%d].Role = %s, want %s", i, msgs[i].Role, r)
		}
	}
	if msgs[1].Tool != "shell" {
		t.Errorf("function_call name = %q", msgs[1].Tool)
	}
	if msgs[2].Text != "server.js\npackage.json" {
		t.Errorf("function_call_output = %q", msgs[2].Text)
	}
}

var rolloutName = regexp.MustCompile(`^rollout-\d{4}-\d{2}-\d{2}T\d{2}-\d{2}-\d{2}-([0-9a-f-]{36})\.jsonl$`)

func TestWriteRoundTrip(t *testing.T) {
	root := t.TempDir()
	h := New(root)
	in := []model.Message{
		{Role: model.RoleUser, Text: "hello from claude", Time: time.Date(2026, 8, 1, 10, 0, 0, 0, time.UTC)},
		{Role: model.RoleAssistant, Text: "hi there"},
		{Role: model.RoleTool, Tool: "Bash", Text: "listing"},
	}
	res, err := h.Write("Port me", `D:\Projects\demo`, "claude", in)
	if err != nil {
		t.Fatal(err)
	}

	// filename: dated tree + rollout-<19-char ts>-<uuid>.jsonl, uuid == meta id
	rel, err := filepath.Rel(filepath.Join(root, "sessions"), res.Path)
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(rel, string(filepath.Separator))
	if len(parts) != 4 {
		t.Fatalf("expected sessions/YYYY/MM/DD/file, got %q", rel)
	}
	m := rolloutName.FindStringSubmatch(parts[3])
	if m == nil {
		t.Fatalf("filename %q does not match rollout grammar", parts[3])
	}
	if m[1] != res.SessionID {
		t.Errorf("filename uuid %q != session id %q", m[1], res.SessionID)
	}

	raw, err := os.ReadFile(res.Path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(string(raw), "\n") {
		t.Error("rollout file must be newline-terminated")
	}
	lines := strings.Split(strings.TrimRight(string(raw), "\n"), "\n")

	// line 1: session_meta with the picker's required fields
	var l1 struct {
		Timestamp string `json:"timestamp"`
		Type      string `json:"type"`
		Payload   struct {
			ID     string `json:"id"`
			Cwd    string `json:"cwd"`
			Source string `json:"source"`
		} `json:"payload"`
	}
	if err := json.Unmarshal([]byte(lines[0]), &l1); err != nil {
		t.Fatal(err)
	}
	if l1.Type != "session_meta" || l1.Payload.ID != res.SessionID || l1.Payload.Source != "cli" || l1.Payload.Cwd != `D:\Projects\demo` {
		t.Errorf("session_meta line wrong: %+v", l1)
	}

	// line 2: preview-bearing user_message event (required for picker listing)
	var l2 struct {
		Type    string `json:"type"`
		Payload struct {
			Type    string `json:"type"`
			Message string `json:"message"`
		} `json:"payload"`
	}
	if err := json.Unmarshal([]byte(lines[1]), &l2); err != nil {
		t.Fatal(err)
	}
	if l2.Type != "event_msg" || l2.Payload.Type != "user_message" || l2.Payload.Message == "" {
		t.Errorf("preview event wrong: %+v", l2)
	}

	// every line must have a timestamp
	for i, ln := range lines {
		var rec struct {
			Timestamp string `json:"timestamp"`
		}
		if err := json.Unmarshal([]byte(ln), &rec); err != nil {
			t.Fatalf("line %d invalid JSON: %v", i+1, err)
		}
		if rec.Timestamp == "" {
			t.Errorf("line %d missing timestamp", i+1)
		}
	}

	sessions, err := h.Scan()
	if err != nil {
		t.Fatal(err)
	}
	if len(sessions) != 1 || sessions[0].ID != res.SessionID {
		t.Fatalf("round-trip scan: %+v", sessions)
	}
	msgs, err := h.Load(&sessions[0])
	if err != nil {
		t.Fatal(err)
	}
	// preamble + user + assistant + folded tool
	if len(msgs) != 4 {
		t.Fatalf("round-trip got %d messages: %+v", len(msgs), msgs)
	}
	if msgs[1].Text != "hello from claude" {
		t.Errorf("msg[1] = %+v", msgs[1])
	}
	if !strings.Contains(msgs[3].Text, "[Bash]") {
		t.Errorf("tool fold = %q", msgs[3].Text)
	}
}

func TestWriteRefusesEmptyCwd(t *testing.T) {
	h := New(t.TempDir())
	if _, err := h.Write("x", "", "claude", nil); err == nil {
		t.Fatal("expected an error for empty cwd")
	}
}
