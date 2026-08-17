// Package scanutil holds small helpers shared by the harness parsers.
package scanutil

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/DevMello/seance-tui/internal/model"
)

// NewScanner returns a line scanner sized for session files, whose single
// JSON lines can run to several megabytes of tool output. A UTF-8 BOM is
// stripped so a BOM never hides a file whose first line must be a header.
// Callers must check sc.Err() after the loop: an oversized line or a read
// error otherwise truncates a transcript silently.
func NewScanner(r io.Reader) *bufio.Scanner {
	br := bufio.NewReader(r)
	if b, err := br.Peek(3); err == nil && b[0] == 0xEF && b[1] == 0xBB && b[2] == 0xBF {
		br.Discard(3)
	}
	sc := bufio.NewScanner(br)
	sc.Buffer(make([]byte, 64*1024), 32*1024*1024)
	return sc
}

// Truncate shortens s to at most n runes, appending an ellipsis when cut, and
// collapses newlines so the result is safe for one-line display.
func Truncate(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	runes := []rune(s)
	return string(runes[:n-1]) + "…"
}

// TruncateRaw shortens s to at most n runes preserving layout.
func TruncateRaw(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	runes := []rune(s)
	return string(runes[:n]) + "\n[truncated by seance]"
}

// CompactJSON renders raw JSON one-line, truncated to n runes.
func CompactJSON(raw json.RawMessage, n int) string {
	if len(raw) == 0 {
		return ""
	}
	var buf bytes.Buffer
	if err := json.Compact(&buf, raw); err != nil {
		return Truncate(string(raw), n)
	}
	return Truncate(buf.String(), n)
}

// PathFromFileURI converts a file:// URI (as VS Code-family tools store
// workspace folders) to a native path. Non-file URIs return "".
func PathFromFileURI(uri string) string {
	u, err := url.Parse(uri)
	if err != nil || u.Scheme != "file" {
		return ""
	}
	p := u.Path
	// file:///d%3A/x parses to /d:/x; drop the leading slash before a drive.
	if len(p) >= 3 && p[0] == '/' && p[2] == ':' {
		p = p[1:]
	}
	return filepath.FromSlash(p)
}

// FoldTool renders a tool message as text for targets that have no native
// tool representation. Tool output is capped so transplants stay small.
func FoldTool(m model.Message) string {
	name := m.Tool
	if name == "" {
		name = "tool output"
	}
	return fmt.Sprintf("[%s] %s", name, TruncateRaw(m.Text, 2000))
}
