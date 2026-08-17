package scanutil

import (
	"strings"
	"testing"
)

func TestNewScannerStripsBOM(t *testing.T) {
	in := "\xEF\xBB\xBF" + `{"type":"session"}` + "\nsecond"
	sc := NewScanner(strings.NewReader(in))
	if !sc.Scan() {
		t.Fatal("no first line")
	}
	if got := sc.Text(); got != `{"type":"session"}` {
		t.Errorf("BOM not stripped: %q", got)
	}
}

func TestScannerErrOnOversizedLine(t *testing.T) {
	// one line larger than the 32MiB token cap must surface via sc.Err(),
	// which every parser is required to check
	huge := strings.Repeat("x", 33*1024*1024)
	sc := NewScanner(strings.NewReader("ok\n" + huge + "\nafter"))
	n := 0
	for sc.Scan() {
		n++
	}
	if sc.Err() == nil {
		t.Fatal("expected an error for an oversized line")
	}
	if n != 1 {
		t.Errorf("scanned %d lines before failing, want 1", n)
	}
}

func TestTruncate(t *testing.T) {
	if got := Truncate("a  b\nc", 100); got != "a b c" {
		t.Errorf("Truncate collapse: %q", got)
	}
	if got := Truncate("abcdef", 4); got != "abc…" {
		t.Errorf("Truncate cut: %q", got)
	}
}
