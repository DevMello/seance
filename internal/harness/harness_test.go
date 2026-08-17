package harness

import (
	"strings"
	"testing"
)

func fixtureSet(t *testing.T) *Set {
	t.Helper()
	set, err := DefaultSet(map[string]string{
		"claude":    "../../testdata/stores/claude",
		"codex":     "../../testdata/stores/codex",
		"pi":        "../../testdata/stores/pi",
		"gemini":    "../../testdata/stores/gemini",
		"copilot":   "../../testdata/stores/copilot",
		"vscode":    "../../testdata/stores/vscode",
		"cline":     "../../testdata/stores/cline",
		"roo":       "../../testdata/stores/roo",
		"kilo":      "../../testdata/stores/kilo",
		"continue":  "../../testdata/stores/continue",
		"opencode":  "../../testdata/stores/opencode",
		"goose":     "../../testdata/stores/goose",
		"qwen":      "../../testdata/stores/qwen",
		"factory":   "../../testdata/stores/factory",
		"openhands": "../../testdata/stores/openhands",
		"kimi":      "../../testdata/stores/kimi",
		"gptme":     "../../testdata/stores/gptme",
		"aider":     "../../testdata/stores/aider",
	})
	if err != nil {
		t.Fatal(err)
	}
	return set
}

func TestScanAllFixtures(t *testing.T) {
	set := fixtureSet(t)
	sessions, errs := set.ScanAll()
	if len(errs) != 0 {
		t.Fatalf("scan errors: %v", errs)
	}
	counts := map[string]int{}
	for _, s := range sessions {
		counts[s.Harness]++
	}
	want := map[string]int{
		"claude": 1, "codex": 1, "pi": 1, "gemini": 2, "copilot": 2, "vscode": 2,
		"cline": 2, "roo": 1, "kilo": 1, "continue": 2, "opencode": 1, "goose": 1,
		"qwen": 2, "factory": 1, "openhands": 1, "kimi": 1, "gptme": 1, "aider": 2,
	}
	for h, n := range want {
		if counts[h] != n {
			t.Errorf("%s: got %d sessions, want %d", h, counts[h], n)
		}
	}
}

func TestFindByPrefix(t *testing.T) {
	set := fixtureSet(t)
	s, err := set.Find("codex:0198a7e2")
	if err != nil {
		t.Fatal(err)
	}
	if s.ID != "0198a7e2-3f60-7aaa-8001-abcdef012345" {
		t.Errorf("resolved %q", s.ID)
	}
}

func TestFindAmbiguousPrefix(t *testing.T) {
	set := fixtureSet(t)
	_, err := set.Find("copilot:1111")
	if err == nil || !strings.Contains(err.Error(), "matches 2") {
		t.Fatalf("expected ambiguity error, got %v", err)
	}
}

func TestFindNoMatch(t *testing.T) {
	set := fixtureSet(t)
	_, err := set.Find("claude:ffffffff")
	if err == nil || !strings.Contains(err.Error(), "no claude session") {
		t.Fatalf("expected no-match error, got %v", err)
	}
}

func TestFindBadRef(t *testing.T) {
	set := fixtureSet(t)
	if _, err := set.Find("nocolon"); err == nil {
		t.Fatal("expected error for missing colon")
	}
	if _, err := set.Find("mystery:abc"); err == nil || !strings.Contains(err.Error(), "unknown harness") {
		t.Fatal("expected unknown harness error")
	}
}

func TestDefaultSetRejectsUnknownOverride(t *testing.T) {
	_, err := DefaultSet(map[string]string{"cursor": "/tmp/x"})
	if err == nil || !strings.Contains(err.Error(), "unknown harness") {
		t.Fatalf("expected unknown harness error, got %v", err)
	}
}
