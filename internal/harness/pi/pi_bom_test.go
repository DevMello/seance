package pi

import (
	"os"
	"path/filepath"
	"testing"
)

// A UTF-8 BOM before the header must not hide the session (pi itself requires
// the header to be the first parseable line; seance strips the BOM first).
func TestBOMDoesNotHideSession(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "sessions", "--D--Projects-x--")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	content := "\xEF\xBB\xBF" +
		`{"type":"session","version":3,"id":"bomtest1","timestamp":"2026-08-10T09:00:00.000Z","cwd":"D:\\Projects\\x"}` + "\n" +
		`{"type":"message","id":"a1","parentId":null,"timestamp":"2026-08-10T09:00:01.000Z","message":{"role":"user","content":"hi"}}` + "\n"
	if err := os.WriteFile(filepath.Join(dir, "s.jsonl"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	h := New(root)
	sessions, err := h.Scan()
	if err != nil {
		t.Fatal(err)
	}
	if len(sessions) != 1 || sessions[0].ID != "bomtest1" {
		t.Fatalf("BOM hid the session: %+v", sessions)
	}
}
