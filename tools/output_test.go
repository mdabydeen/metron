package tools

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestBoundOutputNeverExceedsItsLimit(t *testing.T) {
	input := "HEAD" + strings.Repeat("日", 10000) + "TAIL"
	for _, limit := range []int{1, 8, 20, 21, 101, 8000} {
		got := BoundOutput(input, limit)
		if len(got) > limit || !utf8.ValidString(got) {
			t.Errorf("limit %d: got %d bytes, valid = %v", limit, len(got), utf8.ValidString(got))
		}
	}
}

func TestBoundOutputKeepsBothEnds(t *testing.T) {
	got := BoundOutput("HEAD"+strings.Repeat("x", 500)+"TAIL", 100)
	if !strings.HasPrefix(got, "HEAD") || !strings.HasSuffix(got, "TAIL") || !strings.Contains(got, "truncated") {
		t.Fatalf("BoundOutput() = %q, want both ends and a marker", got)
	}
}

func TestBoundOutputLeavesShortAndUnlimitedTextAlone(t *testing.T) {
	for _, limit := range []int{0, 5, 100} {
		if got := BoundOutput("short", limit); got != "short" {
			t.Errorf("BoundOutput(limit %d) = %q, want it unchanged", limit, got)
		}
	}
}

func TestBoundedCaptureKeepsTheEndsHoweverItIsWritten(t *testing.T) {
	input := "0123456789abcdefghijKLMNOPQRST"
	for _, size := range []int{1, 3, 7, len(input)} {
		b := &boundedCapture{limit: 20}
		for rest := input; rest != ""; {
			n := min(size, len(rest))
			if wrote, err := b.Write([]byte(rest[:n])); wrote != n || err != nil {
				t.Fatalf("Write() = %d, %v", wrote, err)
			}
			rest = rest[n:]
		}
		if want := "0123456789" + truncatedOutput + "KLMNOPQRST"; b.String() != want {
			t.Errorf("writes of %d: String() = %q, want %q", size, b.String(), want)
		}
	}
}

func TestBoundedCaptureReturnsSmallOutputWhole(t *testing.T) {
	b := &boundedCapture{limit: 20}
	for _, s := range []string{"12345678", "9012345", "67890"} {
		_, _ = b.Write([]byte(s))
	}
	if got := b.String(); got != "12345678901234567890" {
		t.Fatalf("String() = %q, want the output unchanged at the limit", got)
	}
}
