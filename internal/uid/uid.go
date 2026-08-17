// Package uid generates the UUID formats the harness stores expect without
// pulling in a dependency: v4 for Claude Code filenames, v7 for Codex and pi
// (Codex relies on the embedded millisecond timestamp for sort order).
package uid

import (
	"crypto/rand"
	"encoding/binary"
	"fmt"
	"time"
)

func format(b [16]byte) string {
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// V4 returns a random RFC 4122 version 4 UUID in lowercase.
func V4() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(fmt.Sprintf("crypto/rand unavailable: %v", err))
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return format(b)
}

// V7 returns a version 7 UUID whose first 48 bits encode t in Unix
// milliseconds, matching what Codex and pi generate for session ids.
func V7(t time.Time) string {
	var b [16]byte
	if _, err := rand.Read(b[6:]); err != nil {
		panic(fmt.Sprintf("crypto/rand unavailable: %v", err))
	}
	ms := uint64(t.UnixMilli())
	var msb [8]byte
	binary.BigEndian.PutUint64(msb[:], ms<<16)
	copy(b[0:6], msb[0:6])
	b[6] = (b[6] & 0x0f) | 0x70
	b[8] = (b[8] & 0x3f) | 0x80
	return format(b)
}
