package sandbox

import (
	"strings"
	"testing"
)

func TestCappedBufferKeepsLimit(t *testing.T) {
	buf := NewCappedBuffer(5)
	n, err := buf.Write([]byte("abcdefgh"))
	if err != nil {
		t.Fatalf("write: %v", err)
	}
	if n != 8 {
		t.Fatalf("Write returned %d, want 8", n)
	}
	if string(buf.Bytes()) != "abcde" {
		t.Fatalf("bytes = %q", buf.Bytes())
	}
	if !buf.Truncated() {
		t.Fatal("expected truncation")
	}
	if buf.Len() != 5 {
		t.Fatalf("len = %d", buf.Len())
	}
}

func TestCappedBufferExactLimitIsNotTruncated(t *testing.T) {
	buf := NewCappedBuffer(5)
	_, _ = buf.Write([]byte("abcde"))
	if buf.Truncated() {
		t.Fatal("exact limit reported as truncated")
	}
}

func TestCappedBufferDiscardsAfterFull(t *testing.T) {
	buf := NewCappedBuffer(2)
	_, _ = buf.Write([]byte("ab"))
	_, _ = buf.Write([]byte("cd"))
	if string(buf.Bytes()) != "ab" || !buf.Truncated() {
		t.Fatalf("bytes = %q truncated = %v", buf.Bytes(), buf.Truncated())
	}
}

func TestPreviewCutsOnRuneBoundary(t *testing.T) {
	// "a" + two-byte U+00E9 + "b"
	raw := []byte("a\xc3\xa9b")
	if got := Preview(raw, 2); got != "a" {
		t.Fatalf("Preview = %q", got)
	}
	if got := Preview(raw, 3); got != "a\xc3\xa9" {
		t.Fatalf("Preview = %q", got)
	}
	if got := Preview(raw, 99); got != string(raw) {
		t.Fatalf("Preview = %q", got)
	}
}

func TestPreviewNoPartialRuneAtStart(t *testing.T) {
	raw := []byte("\xc3\xa9")
	if got := Preview(raw, 1); got != "" {
		t.Fatalf("Preview = %q", got)
	}
	if !strings.HasPrefix(string(raw), "\xc3") {
		t.Fatal("test fixture is not UTF-8")
	}
}
