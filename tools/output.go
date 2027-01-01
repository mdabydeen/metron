package tools

import (
	"os/exec"
	"strings"
)

const truncatedOutput = "\n[output truncated]\n"

// maxCaptureBytes bounds the memory one child process can make metron hold. It
// is a safety limit, far above what any tool returns to the model.
const maxCaptureBytes = 1 << 20

// BoundOutput keeps the start and end of s within limit bytes, marker included,
// without splitting a character. A limit of zero or less leaves s alone.
func BoundOutput(s string, limit int) string {
	if limit <= 0 || len(s) <= limit {
		return s
	}
	if limit <= len(truncatedOutput) {
		return truncatedOutput[:limit]
	}
	room := limit - len(truncatedOutput)
	head := backToBoundary(s[:room/2])
	tail := forwardToBoundary(s[len(s)-(room-room/2):])
	return head + truncatedOutput + tail
}

// boundedCapture keeps the first and last halves of a process's output, which
// is where diagnostics and summaries are, and discards the middle.
type boundedCapture struct {
	limit      int
	head, tail []byte
	total      int
}

func (b *boundedCapture) Write(p []byte) (int, error) {
	n := len(p)
	b.total += n
	half := b.limit / 2
	take := min(half-len(b.head), len(p))
	b.head = append(b.head, p[:take]...)
	p = p[take:]
	if excess := len(b.tail) + len(p) - half; excess > 0 {
		if excess >= len(b.tail) {
			p = p[excess-len(b.tail):]
			b.tail = b.tail[:0]
		} else {
			b.tail = append(b.tail[:0], b.tail[excess:]...)
		}
	}
	b.tail = append(b.tail, p...)
	return n, nil
}

func (b *boundedCapture) String() string {
	if b.total <= len(b.head)+len(b.tail) {
		return string(b.head) + string(b.tail)
	}
	return strings.ToValidUTF8(string(b.head)+truncatedOutput+string(b.tail), "")
}

// capture runs cmd and returns its combined output, bounded in memory.
func capture(cmd *exec.Cmd) ([]byte, error) {
	out := &boundedCapture{limit: maxCaptureBytes}
	cmd.Stdout = out
	cmd.Stderr = out
	err := cmd.Run()
	return []byte(out.String()), err
}
