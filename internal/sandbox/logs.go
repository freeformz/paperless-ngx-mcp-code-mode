package sandbox

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// logReserve is the room kept for the "… N more lines" marker.
const logReserve = 32

// logBuffer keeps the first console lines that fit in max bytes and counts
// the rest.
type logBuffer struct {
	max     int
	b       strings.Builder
	full    bool
	dropped int
}

func (l *logBuffer) add(level, msg string) {
	if level == "warn" || level == "error" {
		msg = "[" + level + "] " + msg
	}
	if l.full {
		l.dropped++
		return
	}
	room := l.max - logReserve - l.b.Len()
	if l.b.Len() > 0 {
		room-- // the newline
	}
	if len(msg) > room {
		l.full = true
		if l.b.Len() > 0 {
			l.dropped++
			return
		}
		// A first line too long for the cap is cut, not dropped.
		msg = cutBytes(msg, room-len("…")) + "…"
	}
	if l.b.Len() > 0 {
		l.b.WriteByte('\n')
	}
	l.b.WriteString(msg)
}

func (l *logBuffer) String() string {
	if l.dropped == 0 {
		return l.b.String()
	}
	return fmt.Sprintf("%s\n… %d more lines", l.b.String(), l.dropped)
}

// cutBytes returns the longest prefix of s of at most n bytes that ends on
// a rune boundary.
func cutBytes(s string, n int) string {
	if n <= 0 {
		return ""
	}
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}
