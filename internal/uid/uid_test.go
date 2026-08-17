package uid

import (
	"regexp"
	"strings"
	"testing"
	"time"
)

var uuidRe = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

func TestV4Format(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 100; i++ {
		u := V4()
		if !uuidRe.MatchString(u) {
			t.Fatalf("V4 produced %q", u)
		}
		if u[14] != '4' {
			t.Fatalf("V4 version nibble wrong: %q", u)
		}
		if seen[u] {
			t.Fatalf("V4 duplicate: %q", u)
		}
		seen[u] = true
	}
}

func TestV7FormatAndOrdering(t *testing.T) {
	t1 := time.Date(2026, 8, 1, 10, 0, 0, 0, time.UTC)
	t2 := t1.Add(5 * time.Second)
	u1, u2 := V7(t1), V7(t2)
	for _, u := range []string{u1, u2} {
		if !uuidRe.MatchString(u) {
			t.Fatalf("V7 produced %q", u)
		}
		if u[14] != '7' {
			t.Fatalf("V7 version nibble wrong: %q", u)
		}
	}
	// v7 ids sort by embedded timestamp
	if !(strings.Compare(u1, u2) < 0) {
		t.Errorf("V7 not time-ordered: %q >= %q", u1, u2)
	}
}
