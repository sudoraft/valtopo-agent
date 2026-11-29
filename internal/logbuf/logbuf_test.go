package logbuf

import (
	"bytes"
	"strings"
	"sync"
	"testing"
)

// TestRing checks that the newest lines come first, the oldest are dropped and everything reaches the writer.
func TestRing(t *testing.T) {
	var out bytes.Buffer
	buffer := New(3, &out)
	buffer.Write([]byte("one\ntwo\nthr"))
	buffer.Write([]byte("ee\nfour\npartial"))
	if got := strings.Join(buffer.Lines(), ","); got != "four,three,two" {
		t.Fatalf("unexpected lines: %s", got)
	}
	if out.String() != "one\ntwo\nthree\nfour\npartial" {
		t.Fatalf("the underlying writer must get every byte: %q", out.String())
	}
}

// TestLineCap checks that a line without an end cannot grow the buffer without bound.
func TestLineCap(t *testing.T) {
	buffer := New(2, nil)
	chunk := []byte(strings.Repeat("x", 4096))
	for i := 0; i < 100; i++ {
		if n, err := buffer.Write(chunk); n != len(chunk) || err != nil {
			t.Fatalf("write: %d %v", n, err)
		}
	}
	buffer.Write([]byte("\nnext\n"))
	lines := buffer.Lines()
	if len(lines) != 2 || lines[0] != "next" || len(lines[1]) < maxLineBytes || len(lines[1]) > maxLineBytes+4 {
		t.Fatalf("a long line must be cut at the cap: %d lines, %d bytes", len(lines), len(lines[len(lines)-1]))
	}
}

// TestZeroSize checks that a buffer asked to keep no lines does not panic on the first line.
func TestZeroSize(t *testing.T) {
	buffer := New(0, nil)
	buffer.Write([]byte("a\nb\n"))
	if lines := buffer.Lines(); len(lines) != 1 || lines[0] != "b" {
		t.Fatalf("unexpected lines: %v", lines)
	}
}

// TestConcurrentUse runs writers and readers together for the race detector.
func TestConcurrentUse(t *testing.T) {
	buffer := New(16, nil)
	var group sync.WaitGroup
	for i := 0; i < 8; i++ {
		group.Add(1)
		go func() {
			defer group.Done()
			for j := 0; j < 200; j++ {
				buffer.Write([]byte("line\n"))
				buffer.Lines()
			}
		}()
	}
	group.Wait()
}
